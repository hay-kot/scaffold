package sdk

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/hay-kot/scaffold/app/core/rwfs"
	"github.com/hay-kot/scaffold/app/scaffold"
)

// Result holds the files of a render.
type Result struct {
	// Files is sorted by path.
	Files []File
	// Post is the rendered post message, or "" when the template has none.
	Post string
}

// File is one rendered file.
type File struct {
	// Path is slash-separated and relative to the output root.
	Path string
	Data []byte
	Mode fs.FileMode
}

// FS returns the files as an [fs.FS], for [fs.WalkDir] and friends.
func (r *Result) FS() fs.FS {
	out := make(fstest.MapFS, len(r.Files))
	for _, f := range r.Files {
		out[f.Path] = &fstest.MapFile{Data: f.Data, Mode: f.Mode}
	}
	return out
}

// Find returns the files whose path matches a doublestar pattern such as
// "**/*.md", in path order. An invalid pattern matches nothing.
func (r *Result) Find(pattern string) []File {
	var out []File
	for _, f := range r.Files {
		if ok, _ := doublestar.Match(pattern, f.Path); ok {
			out = append(out, f)
		}
	}
	return out
}

// Render runs [Template.Resolve] and renders every file into memory. It
// never touches the disk and never runs hooks. Injections are skipped,
// because they edit files that already exist in an output directory.
//
// It returns a *[ValidationError] when the answers are not valid. Render
// stops between files when ctx is done and returns ctx.Err(). ctx does not
// bound CPU or memory inside one file: a template that loops or allocates a
// lot runs to the end of that file first.
func (t *Template) Render(ctx context.Context, answers map[string]any) (*Result, error) {
	res, err := t.Resolve(answers)
	if err != nil {
		return nil, err
	}
	if !res.Valid() {
		verr := res.Errors
		return nil, &verr
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	project, vars, err := t.buildVars(res.Answers)
	if err != nil {
		return nil, err
	}

	conf := *project.Conf
	conf.Inject = nil
	project.Conf = &conf

	eng := t.newEngine()
	out := rwfs.NewMemoryWFS()

	err = scaffold.RenderRWFS(eng, &scaffold.RWFSArgs{
		Project: project,
		ReadFS:  t.fsys,
		WriteFS: ctxWriteFS{ctx: ctx, WriteFS: out},
		Logger:  eng.Logger(),
	}, vars)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}

	result := &Result{}
	if conf.Messages.Post != "" {
		result.Post, err = eng.TmplString(conf.Messages.Post, vars)
		if err != nil {
			return nil, fmt.Errorf("post message: %w", err)
		}
	}

	result.Files, err = collectFiles(out)
	if err != nil {
		return nil, err
	}

	return result, nil
}

// ctxWriteFS refuses writes once ctx is done, which stops a render between
// files. A template can still loop for a long time inside one file.
type ctxWriteFS struct {
	ctx context.Context
	rwfs.WriteFS
}

func (c ctxWriteFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	return c.WriteFS.WriteFile(name, data, perm)
}

func collectFiles(fsys fs.FS) ([]File, error) {
	var files []File
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		files = append(files, File{Path: path, Data: data, Mode: info.Mode()})
		return nil
	})
	if err != nil {
		return nil, err
	}

	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// PresetError reports a preset that fails [Template.CheckPresets].
type PresetError struct {
	Preset string
	Err    error
}

func (e PresetError) Error() string {
	return fmt.Sprintf("preset %q: %v", e.Preset, e.Err)
}

func (e PresetError) Unwrap() error {
	return e.Err
}

var noValue = []byte("<no value>")

// CheckProjectName is the project name [Template.CheckPresets] uses for a
// project-mode preset that has none. The CLI makes up a random one; a fixed
// name keeps the check's errors the same from run to run.
const CheckProjectName = "scaffold-check"

// CheckPresets renders every preset, in name order, and returns one error per
// preset that fails to render or whose files contain "<no value>", the text
// Go templates print for a missing key. The error names the first line with
// it in each file. An empty result means every preset is fine.
//
// Presets go through [Template.Render], so a preset that leaves a question
// out gets its default, where the CLI's --no-prompt leaves the key missing.
// In project mode, a preset with no Project gets [CheckProjectName], as the
// CLI makes up a name for one.
func (t *Template) CheckPresets(ctx context.Context) []PresetError {
	var errs []PresetError
	for _, name := range sortedKeys(t.project.Conf.Presets) {
		preset := deepCopy(t.project.Conf.Presets[name]).(map[string]any)
		if project, _ := preset["Project"].(string); t.project.ProjectMode() && project == "" {
			preset["Project"] = CheckProjectName
		}

		result, err := t.Render(ctx, preset)
		if err != nil {
			errs = append(errs, PresetError{Preset: name, Err: err})
			continue
		}

		var bad []string
		for _, f := range result.Files {
			if i := bytes.Index(f.Data, noValue); i >= 0 {
				line := bytes.Count(f.Data[:i], []byte("\n")) + 1
				bad = append(bad, fmt.Sprintf("%s line %d", f.Path, line))
			}
		}
		if len(bad) > 0 {
			errs = append(errs, PresetError{
				Preset: name,
				Err:    fmt.Errorf("%s in %s", noValue, strings.Join(bad, ", ")),
			})
		}
	}
	return errs
}
