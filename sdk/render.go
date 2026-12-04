package sdk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/hay-kot/scaffold/app/core/engine"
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
// It returns a *[ValidationError] when the answers are not valid. When ctx
// is done, Render stops at the next template step (see [Limits]) or between
// files, and returns ctx.Err(). Past one of the [WithLimits] limits it
// returns an error that wraps [ErrLimitExceeded].
func (t *Template) Render(ctx context.Context, answers map[string]any) (*Result, error) {
	var result *Result
	err := t.bounded(ctx, func(ctx context.Context, eng *engine.Engine) error {
		var err error
		result, err = t.render(ctx, eng, answers)
		return err
	})
	return result, err
}

// bounded runs fn with a new engine that enforces the template's limits and
// stops at the next step once ctx is done.
func (t *Template) bounded(ctx context.Context, fn func(context.Context, *engine.Engine) error) error {
	if d := t.cfg.limits.Timeout; d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, d,
			fmt.Errorf("%w: took longer than %s", ErrLimitExceeded, d))
		defer cancel()
	}

	b := &budget{ctx: ctx, maxSteps: t.cfg.limits.MaxSteps}
	maxOutput := t.cfg.limits.MaxOutputBytes
	eng := t.newEngine(
		engine.WithStepCheck(b.step),
		engine.WithOutputLimit(maxOutput),
	)

	err := fn(ctx, eng)
	// A `when` that fails hides its group instead of failing, so a spent
	// budget can come back as a nil error. Report it anyway.
	if err == nil && b.err != nil {
		err = b.err
	}
	if err == nil && maxOutput > 0 && eng.Written() > maxOutput {
		err = fmt.Errorf("%w: more than %d bytes", engine.ErrOutputLimit, maxOutput)
	}

	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case errors.Is(err, engine.ErrOutputLimit) && !errors.Is(err, ErrLimitExceeded):
		return fmt.Errorf("%w: %w", ErrLimitExceeded, err)
	default:
		return err
	}
}

func (t *Template) render(ctx context.Context, eng *engine.Engine, answers map[string]any) (*Result, error) {
	res, err := t.resolve(eng, answers)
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

	project, vars, err := t.buildVars(eng, res.Answers)
	if err != nil {
		return nil, err
	}

	conf := *project.Conf
	conf.Inject = nil
	project.Conf = &conf

	out := rwfs.NewMemoryWFS()

	err = scaffold.RenderRWFS(eng, &scaffold.RWFSArgs{
		Project: project,
		ReadFS:  t.fsys,
		WriteFS: ctxWriteFS{ctx: ctx, WriteFS: out},
		Logger:  eng.Logger(),
	}, vars)
	if err != nil {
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

// budget stops template execution when ctx is done or after maxSteps steps.
// Once spent it stays spent. A render runs on one goroutine, so it needs no
// lock.
type budget struct {
	ctx      context.Context
	maxSteps int64
	steps    int64
	err      error
}

func (b *budget) step() error {
	if b.err != nil {
		return b.err
	}
	if b.ctx.Err() != nil {
		b.err = context.Cause(b.ctx)
		return b.err
	}
	b.steps++
	if b.maxSteps > 0 && b.steps > b.maxSteps {
		b.err = fmt.Errorf("%w: more than %d template steps", ErrLimitExceeded, b.maxSteps)
	}
	return b.err
}

// ctxWriteFS refuses writes once ctx is done, which stops a render between
// files.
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

// UnknownPresetKeyError reports a preset key that names no question. With
// [WithStrictPresetKeys], [Template.CheckPresets] returns one, wrapped in a
// [PresetError], for each such key.
type UnknownPresetKeyError struct {
	Key string
}

func (e *UnknownPresetKeyError) Error() string {
	return fmt.Sprintf("unknown key %q: no question has this name", e.Key)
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
//
// With [WithStrictPresetKeys], each preset key that names no question comes
// first in the preset's errors, in key order, as an [*UnknownPresetKeyError].
// The preset still renders. In project mode, Project is a question.
func (t *Template) CheckPresets(ctx context.Context) []PresetError {
	var errs []PresetError
	for _, name := range sortedKeys(t.project.Conf.Presets) {
		preset := deepCopy(t.project.Conf.Presets[name]).(map[string]any)

		if t.cfg.strict {
			for _, key := range t.unknownKeys(preset) {
				errs = append(errs, PresetError{Preset: name, Err: &UnknownPresetKeyError{Key: key}})
			}
		}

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

func (t *Template) unknownKeys(preset map[string]any) []string {
	var unknown []string
	for _, key := range sortedKeys(preset) {
		if !slices.ContainsFunc(t.questions, func(q scaffold.Question) bool { return q.Name == key }) {
			unknown = append(unknown, key)
		}
	}
	return unknown
}
