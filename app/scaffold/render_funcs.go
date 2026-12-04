package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/hay-kot/scaffold/app/core/apperrors"
	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/core/rwfs"
	"github.com/huandu/xstrings"
)

type RWFSArgs struct {
	ReadFS  rwfs.ReadFS
	WriteFS rwfs.WriteFS
	Project *Project
	// Logger receives the render's logs. Nil discards them. The engine logs
	// its own template errors through the engine's logger.
	Logger *slog.Logger
}

func (a *RWFSArgs) logger() *slog.Logger {
	if a.Logger == nil {
		return discardLogger
	}
	return a.Logger
}

var discardLogger = slog.New(slog.DiscardHandler)

// errSkipRender is used to skip rendering a file when a guard returns it.
// this should only be used in guards.
var (
	errSkipRender = errors.New("skip render")
	errFileExists = errors.New("file exists and no-clobber is set to true")
	errSkipWrite  = errors.New("skip write")
)

// eachPattern matches [varname] in path segments. The varname must be a valid
// identifier (letters, digits, underscores).
var eachPattern = regexp.MustCompile(`\[([a-zA-Z_]\w*)\]`)

// detectEachPattern finds the first [varname] in a path and returns the variable
// name and the bracket-wrapped token (e.g., "[services]"). Returns empty strings
// if no pattern is found.
func detectEachPattern(path string) (varName, token string) {
	m := eachPattern.FindStringSubmatch(path)
	if m == nil {
		return "", ""
	}
	return m[1], m[0]
}

// isEachVar checks whether varName is declared in the each config.
func isEachVar(each []EachConfig, varName string) (EachConfig, bool) {
	for _, ec := range each {
		if ec.Var == varName {
			return ec, true
		}
	}
	return EachConfig{}, false
}

// resolveListVar extracts a []string from vars["Scaffold"][varName].
// If the value is a plain string, it's wrapped into a single-element slice.
func resolveListVar(vars engine.Vars, varName string) ([]string, error) {
	scaffold, ok := vars["Scaffold"]
	if !ok {
		return nil, fmt.Errorf("each: Scaffold vars not found")
	}

	scaffoldMap, ok := scaffold.(engine.Vars)
	if !ok {
		return nil, fmt.Errorf("each: Scaffold vars is not a map")
	}

	val, ok := scaffoldMap[varName]
	if !ok {
		return nil, fmt.Errorf("each: variable %q not found in Scaffold vars", varName)
	}

	switch v := val.(type) {
	case []string:
		return v, nil
	case []any:
		out := make([]string, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("each: variable %q item %d is not a string", varName, i)
			}
			out[i] = s
		}
		return out, nil
	case string:
		return []string{v}, nil
	default:
		return nil, fmt.Errorf("each: variable %q has unsupported type %T", varName, val)
	}
}

// addFileContextToError reads the file content and adds context lines to the template error
func addFileContextToError(terr *apperrors.TemplateError, rfs rwfs.ReadFS, path string) *apperrors.TemplateError {
	if terr.LineNumber <= 0 {
		return terr
	}

	content, err := fs.ReadFile(rfs, path)
	if err != nil {
		return terr
	}

	lines := strings.Split(string(content), "\n")
	if terr.LineNumber > len(lines) {
		return terr
	}

	contextLines := []string{}

	// Line before (if exists)
	if terr.LineNumber > 1 {
		contextLines = append(contextLines, lines[terr.LineNumber-2])
	}

	// Error line
	contextLines = append(contextLines, lines[terr.LineNumber-1])

	// Line after (if exists)
	if terr.LineNumber < len(lines) {
		contextLines = append(contextLines, lines[terr.LineNumber])
	}

	return terr.WithContext(contextLines)
}

type filepathGuard func(outpath string, f fs.DirEntry) (newOutpath string, err error)

func guardNoOp(outpath string, f fs.DirEntry) (string, error) {
	return outpath, nil
}

func guardRewrite(args *RWFSArgs) filepathGuard {
	if len(args.Project.Conf.Rewrites) == 0 {
		return guardNoOp
	}

	return func(path string, f fs.DirEntry) (string, error) {
		for _, rewrite := range args.Project.Conf.Rewrites {
			match, err := doublestar.Match(rewrite.From, path)
			if err != nil {
				args.logger().Debug("rewrite pattern match", "error", err, "path", path, "pattern", rewrite.From)
				return "", err
			}

			if match {
				return rewrite.To, nil
			}
		}

		return path, nil
	}
}

func guardRenderPath(s *engine.Engine, args *RWFSArgs, vars any) filepathGuard {
	return func(outpath string, f fs.DirEntry) (string, error) {
		outpath, err := s.TmplString(outpath, vars)
		if err != nil {
			args.logger().Debug("failed to render project path", "error", err, "path", outpath)
			return "", err
		}

		return outpath, nil
	}
}

// outputPath resolves the path a file is actually written to. Guards run against
// the source path, which for a template scaffold still carries the "templates/"
// prefix that RenderRWFS strips just before writing. Any guard that has to reason
// about the destination rather than the source must go through this.
func outputPath(args *RWFSArgs, path string) string {
	if args.Project.NameTemplate == TemplateDirName {
		return strings.TrimPrefix(path, TemplateDirName+"/")
	}

	return path
}

func guardNoClobber(args *RWFSArgs) filepathGuard {
	if !args.Project.Options.NoClobber {
		return guardNoOp
	}

	return func(outpath string, f fs.DirEntry) (string, error) {
		// Test the destination, not the source. Checking the untrimmed path made
		// this guard a no-op for template scaffolds, which silently overwrote
		// files the user had edited.
		wf, err := args.WriteFS.Open(outputPath(args, outpath))
		if err == nil {
			_ = wf.Close()
			args.logger().Debug("file exists and no-clobber is set to true", "path", outpath)
			return "", errFileExists
		}

		return outpath, nil
	}
}

// isSkip reports whether a guard error means "leave this file alone" rather than
// "stop rendering". no-clobber is a per-file decision, so a collision must not
// abandon the files that come after it.
func isSkip(err error) bool {
	return errors.Is(err, errSkipRender) ||
		errors.Is(err, errSkipWrite) ||
		errors.Is(err, errFileExists)
}

const (
	dirPerm          fs.FileMode = 0o755
	defaultFilePerm  fs.FileMode = 0o644
	ownerWritePerm   fs.FileMode = 0o600
	groupWorldWrites fs.FileMode = 0o022
)

// filePerm derives the mode for a generated file from its template. Scaffold used
// to write everything as 0777, which made generated .env files executable and
// world readable. Carrying the template's own bits keeps an executable
// entrypoint.sh executable while a plain config file stays 0644.
//
// The source is normalized rather than copied: owner write is forced on because
// an embedded FS reports 0444 and a read-only output file is useless, and group
// and world write are cleared because no generated file needs them.
func filePerm(d fs.DirEntry) fs.FileMode {
	if d == nil {
		return defaultFilePerm
	}

	info, err := d.Info()
	if err != nil {
		return defaultFilePerm
	}

	return (info.Mode().Perm() | ownerWritePerm) &^ groupWorldWrites
}

func guardDirectories(args *RWFSArgs) filepathGuard {
	return func(outpath string, f fs.DirEntry) (string, error) {
		if !f.IsDir() {
			return outpath, nil
		}

		// if a directory matches a root level directory in the project
		// it is created, otherwise it is skipped last entry is skipped
		// because it is the "templates" directory
		for _, s := range projectNames {
			if outpath == s {
				err := args.WriteFS.MkdirAll(outpath, dirPerm)
				if err != nil {
					if !os.IsExist(err) {
						args.logger().Debug("failed to create directory", "error", err, "path", outpath)
						return "", err
					}
				}
			}
		}

		return "", errSkipWrite
	}
}

func extractMap(val any) map[string]any {
	if val == nil {
		return nil
	}
	switch m := val.(type) {
	case engine.Vars:
		res := make(map[string]any, len(m))
		for k, v := range m {
			res[k] = v
		}
		return res
	case map[string]any:
		res := make(map[string]any, len(m))
		for k, v := range m {
			res[k] = v
		}
		return res
	case map[string]string:
		res := make(map[string]any, len(m))
		for k, v := range m {
			res[k] = v
		}
		return res
	}

	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Map {
		res := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := iter.Key()
			if k.Kind() == reflect.String {
				res[k.String()] = iter.Value().Interface()
			}
		}
		return res
	}

	return nil
}

// ResolveFeatureVars prepares the template variable context for evaluating feature flag expressions.
// It unwraps variables under the .Scaffold root scope to bare variables and resolves bare variables
// into .Scaffold so both .Scaffold.<var> and bare .<var> references evaluate identically.
func ResolveFeatureVars(vars engine.Vars) engine.Vars {
	if vars == nil {
		return engine.Vars{
			"Scaffold": engine.Vars{},
		}
	}

	featureVars := make(engine.Vars, len(vars))
	scaffoldMap := make(engine.Vars)

	// Copy all existing variables into featureVars
	for k, v := range vars {
		featureVars[k] = v
	}

	// Extract variables from any existing .Scaffold map
	if scaffoldVal, ok := vars["Scaffold"]; ok && scaffoldVal != nil {
		if m := extractMap(scaffoldVal); m != nil {
			for k, v := range m {
				scaffoldMap[k] = v
			}
		}
	}

	// Handle flat dotted keys like "Scaffold.key" if present
	for k, v := range vars {
		if strings.HasPrefix(k, "Scaffold.") {
			subKey := strings.TrimPrefix(k, "Scaffold.")
			if subKey != "" {
				scaffoldMap[subKey] = v
				if _, exists := featureVars[subKey]; !exists {
					featureVars[subKey] = v
				}
			}
		}
	}

	// Copy non-reserved root variables into scaffoldMap
	for k, v := range vars {
		if k == "Scaffold" || k == "Computed" || k == "Each" || strings.HasPrefix(k, "Scaffold.") {
			continue
		}
		if _, exists := scaffoldMap[k]; !exists {
			scaffoldMap[k] = v
		}
	}

	// Unwrap all keys from scaffoldMap to root scope
	for k, v := range scaffoldMap {
		if k == "Computed" || k == "Scaffold" || k == "Each" {
			continue
		}
		featureVars[k] = v
	}

	// Set resolved .Scaffold in featureVars
	featureVars["Scaffold"] = scaffoldMap

	return featureVars
}

func guardFeatureFlag(e *engine.Engine, args *RWFSArgs, vars engine.Vars) filepathGuard {
	if len(args.Project.Conf.Features) == 0 {
		return guardNoOp
	}

	featureVars := ResolveFeatureVars(vars)

	return func(outpath string, f fs.DirEntry) (newOutpath string, err error) {
		for _, feature := range args.Project.Conf.Features {
			render, err := e.TmplString(feature.Value, featureVars)
			if err != nil {
				return "", err
			}

			booly, _ := strconv.ParseBool(render)
			if !booly {
				for _, pattern := range feature.Globs {
					match, err := doublestar.Match(pattern, outpath)
					if err != nil {
						args.logger().Debug("feature pattern match", "error", err, "path", outpath, "pattern", pattern)
						return "", err
					}

					if match {
						return "", errSkipRender
					}
				}
			}
		}

		return outpath, nil
	}
}

// BuildVars builds the vars for the engine by setting the provided vars
// under the "Scaffold" key and adding the project name and computed vars.
func BuildVars(eng *engine.Engine, project *Project, vars engine.Vars) (engine.Vars, error) {
	iVars := engine.Vars{
		"Project":      project.Name,
		"ProjectSnake": xstrings.ToSnakeCase(project.Name),
		"ProjectKebab": xstrings.ToKebabCase(project.Name),
		// Keep ProjectSlug available for backwards compatibility with documented templates.
		"ProjectSlug":   xstrings.ToKebabCase(project.Name),
		"ProjectCamel":  xstrings.ToCamelCase(project.Name),
		"ProjectPascal": xstrings.ToPascalCase(project.Name),
		"Scaffold":      vars,
	}

	computed := make(map[string]any, len(project.Conf.Computed))
	for k, v := range project.Conf.Computed {
		out, err := eng.TmplString(v, iVars)
		if err != nil {
			return nil, err
		}

		// We must parse the integer first to avoid incorrectly parsing a '0'
		// as a boolean.
		if i, err := strconv.Atoi(out); err == nil {
			computed[k] = i
			continue
		}

		if b, err := strconv.ParseBool(out); err == nil {
			computed[k] = b
			continue
		}

		computed[k] = out
	}

	iVars["Computed"] = computed

	return iVars, nil
}

type processFileArgs struct {
	sourcePath string
	outpath    string
	d          fs.DirEntry
	vars       engine.Vars
}

func processFile(eng *engine.Engine, args *RWFSArgs, pf processFileArgs) error {
	f, err := args.ReadFS.Open(pf.sourcePath)
	if err != nil {
		args.logger().Debug("failed to open file", "error", err, "path", pf.sourcePath)
		return err
	}

	delimLeft := "{{"
	delimRight := "}}"

	for _, delimOverride := range args.Project.Conf.Delimiters {
		relativePath := strings.TrimPrefix(pf.sourcePath, args.Project.NameTemplate+"/")
		match, err := doublestar.Match(delimOverride.Glob, relativePath)
		if err != nil {
			_ = f.Close()
			return err
		}

		if !match {
			continue
		}

		args.logger().Debug("matched delimiter override", "outputh", pf.outpath, "glob", delimOverride.Glob)

		if delimOverride.Left == "" || delimOverride.Right == "" {
			args.logger().Error("override delimiters must not be empty", "left", delimOverride.Left, "right", delimOverride.Right)
		}

		delimLeft = delimOverride.Left
		delimRight = delimOverride.Right
	}

	tmpl, err := eng.Factory(f, engine.WithDelims(delimLeft, delimRight))
	if err != nil {
		_ = f.Close()

		if errors.Is(err, engine.ErrTemplateIsEmpty) {
			return nil
		}

		terr := apperrors.WrapTemplateError(err, pf.sourcePath).WithDelimiters(delimLeft, delimRight)
		terr = addFileContextToError(terr, args.ReadFS, pf.sourcePath)
		return terr
	}

	buff := bytes.NewBuffer(nil)

	err = eng.Render(buff, tmpl, pf.vars)
	if err != nil {
		_ = f.Close()
		terr := apperrors.WrapTemplateError(err, pf.sourcePath).WithDelimiters(delimLeft, delimRight)
		terr = addFileContextToError(terr, args.ReadFS, pf.sourcePath)
		return terr
	}

	if buff.Len() == 0 {
		_ = f.Close()
		return nil
	}

	if len(strings.TrimSpace(buff.String())) == 0 {
		_ = f.Close()
		return nil
	}

	err = args.WriteFS.MkdirAll(filepath.Dir(pf.outpath), dirPerm)
	if err != nil {
		if !os.IsExist(err) {
			_ = f.Close()
			return err
		}
	}

	err = args.WriteFS.WriteFile(pf.outpath, buff.Bytes(), filePerm(pf.d))
	if err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

// expandEachDir walks a source directory tree and calls processFile for each
// non-directory entry, replacing [token] in paths with the replacement value.
func expandEachDir(eng *engine.Engine, args *RWFSArgs, guards []filepathGuard, sourceDirPath string, token string, replacement string, vars engine.Vars) error {
	return fs.WalkDir(args.ReadFS, sourceDirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		outpath := strings.ReplaceAll(path, token, replacement)

		for i, guard := range guards {
			outpath, err = guard(outpath, d)
			if err != nil {
				if isSkip(err) {
					return nil
				}
				args.logger().Debug("guard failed", "error", err, "outpath", outpath, "guard", i)
				return err
			}
		}

		outpath = outputPath(args, outpath)

		return processFile(eng, args, processFileArgs{
			sourcePath: path,
			outpath:    outpath,
			d:          d,
			vars:       vars,
		})
	})
}

// makeEachVars creates a copy of vars with .Each set for the current iteration item.
func makeEachVars(vars engine.Vars, item string, index int) engine.Vars {
	v := maps.Clone(vars)
	v["Each"] = map[string]any{
		"Item":  item,
		"Index": index,
	}
	return v
}

// RenderRWFS renders a rwfs.RFS to a rwfs.WriteFS by compiling all files in the rwfs.ReadFS
// and writing the compiled files to the WriteFS.
func RenderRWFS(eng *engine.Engine, args *RWFSArgs, vars engine.Vars) error {
	const PartialsDir = "partials"

	// Path guards apply to all files (skipped and rendered)
	rewriteGuard := guardRewrite(args)
	renderPathGuard := guardRenderPath(eng, args, vars)
	noClobberGuard := guardNoClobber(args)

	pathGuards := []filepathGuard{
		rewriteGuard,
		renderPathGuard,
		noClobberGuard,
	}

	// Full guard chain for rendered files only
	guards := []filepathGuard{
		rewriteGuard,
		renderPathGuard,
		noClobberGuard,
		guardDirectories(args),
		guardFeatureFlag(eng, args, vars),
	}

	_, err := args.ReadFS.Open(PartialsDir)
	if err == nil {
		partialsFS, err := fs.Sub(args.ReadFS, PartialsDir)
		if err != nil {
			return fmt.Errorf("failed to create partials FS: %w", err)
		}

		err = eng.RegisterPartialsFS(partialsFS, ".")
		if err != nil {
			return fmt.Errorf("failed to register partials FS: %w", err)
		}
	}

	// Build a set of each-declared variable names for fast lookup.
	eachConfigs := args.Project.Conf.Each

	// Track directories that are being expanded so we skip their children
	// during the normal walk (they're handled by expandEachDir).
	expandedDirs := map[string]bool{}

	err = fs.WalkDir(args.ReadFS, args.Project.NameTemplate, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// If this path is under an already-expanded directory, skip it.
		for dir := range expandedDirs {
			if strings.HasPrefix(path, dir+"/") || path == dir {
				return nil
			}
		}

		// Detect [var] pattern in the path
		varName, token := detectEachPattern(path)
		if varName != "" {
			if ec, ok := isEachVar(eachConfigs, varName); ok {
				items, err := resolveListVar(vars, varName)
				if err != nil {
					return err
				}

				if len(items) == 0 {
					args.logger().Warn("each variable is empty, no files generated", "var", varName)
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}

				if d.IsDir() {
					expandedDirs[path] = true

					for i, item := range items {
						iterVars := makeEachVars(vars, item, i)

						replacement := item
						if ec.As != "" {
							replacement, err = eng.TmplString(ec.As, iterVars)
							if err != nil {
								return fmt.Errorf("each: rendering 'as' template for %q: %w", varName, err)
							}
							if replacement == "" {
								return fmt.Errorf("each: 'as' template for %q rendered empty string", varName)
							}
							if strings.Contains(replacement, "/") {
								return fmt.Errorf("each: 'as' template for %q rendered value containing path separator: %q", varName, replacement)
							}
						}

						// Need per-iteration guards that use iterVars for path rendering
						iterRenderPathGuard := guardRenderPath(eng, args, iterVars)
						iterGuards := []filepathGuard{
							rewriteGuard,
							iterRenderPathGuard,
							noClobberGuard,
							guardDirectories(args),
							guardFeatureFlag(eng, args, iterVars),
						}

						if err := expandEachDir(eng, args, iterGuards, path, token, replacement, iterVars); err != nil {
							return err
						}
					}

					return fs.SkipDir
				}

				// File-level expansion
				for i, item := range items {
					iterVars := makeEachVars(vars, item, i)

					replacement := item
					if ec.As != "" {
						replacement, err = eng.TmplString(ec.As, iterVars)
						if err != nil {
							return fmt.Errorf("each: rendering 'as' template for %q: %w", varName, err)
						}
						if replacement == "" {
							return fmt.Errorf("each: 'as' template for %q rendered empty string", varName)
						}
						if strings.Contains(replacement, "/") {
							return fmt.Errorf("each: 'as' template for %q rendered value containing path separator: %q", varName, replacement)
						}
					}

					outpath := strings.ReplaceAll(path, token, replacement)

					iterRenderPathGuard := guardRenderPath(eng, args, iterVars)
					iterGuards := []filepathGuard{
						rewriteGuard,
						iterRenderPathGuard,
						noClobberGuard,
						guardDirectories(args),
						guardFeatureFlag(eng, args, iterVars),
					}

					for gi, guard := range iterGuards {
						outpath, err = guard(outpath, d)
						if err != nil {
							if isSkip(err) {
								goto nextFileItem
							}
							args.logger().Debug("guard failed", "error", err, "outpath", outpath, "guard", gi)
							return err
						}
					}

					outpath = outputPath(args, outpath)

					if err := processFile(eng, args, processFileArgs{
						sourcePath: path,
						outpath:    outpath,
						d:          d,
						vars:       iterVars,
					}); err != nil {
						return err
					}

				nextFileItem:
				}

				return nil
			}
		}

		// --- Normal (non-expanded) path ---

		if args.Project.Conf != nil && len(args.Project.Conf.Skip) > 0 {
			relativePath := strings.TrimPrefix(path, args.Project.NameTemplate+"/")

			for _, pattern := range args.Project.Conf.Skip {
				match, err := doublestar.PathMatch(pattern, relativePath)
				if err != nil {
					return err
				}

				args.logger().Debug("skip pattern match", "path", path, "pattern", pattern, "match", match)
				if !match {
					continue
				}

				rf, err := args.ReadFS.Open(path)
				if err != nil {
					return err
				}
				defer rf.Close() //nolint:errcheck

				outpath := path
				for _, guard := range pathGuards {
					outpath, err = guard(outpath, d)
					if err != nil {
						if isSkip(err) {
							return nil
						}
						return err
					}
				}

				outpath = outputPath(args, outpath)

				err = args.WriteFS.MkdirAll(filepath.Dir(outpath), dirPerm)
				if err != nil {
					return err
				}

				bits, err := io.ReadAll(rf)
				if err != nil {
					return err
				}

				err = args.WriteFS.WriteFile(outpath, bits, filePerm(d))
				if err != nil {
					return err
				}

				return nil
			}
		}

		outpath := path

		for i, guard := range guards {
			outpath, err = guard(outpath, d)
			if err != nil {
				if isSkip(err) {
					return nil
				}

				args.logger().Debug("guard failed", "error", err, "outpath", outpath, "guard", i)
				return err
			}

			args.logger().Debug("guard", "outpath", outpath, "guard", i)
		}

		outpath = outputPath(args, outpath)

		return processFile(eng, args, processFileArgs{
			sourcePath: path,
			outpath:    outpath,
			d:          d,
			vars:       vars,
		})
	})
	if err != nil {
		return err
	}

	// Do Injection Jobs

	for _, injection := range args.Project.Conf.Inject {
		path, err := eng.TmplString(injection.Path, vars)
		if err != nil {
			return err
		}

		if err := injectInto(eng, args, injection, path, vars); err != nil {
			return err
		}
	}

	return nil
}

// injectInto applies a single injection to an existing file. It is split out of
// RenderRWFS so the target file handle closes on every path, including the early
// return for an empty template.
func injectInto(eng *engine.Engine, args *RWFSArgs, injection Injectable, path string, vars engine.Vars) error {
	f, err := args.WriteFS.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck

	out, err := eng.TmplString(injection.Template, vars)
	if err != nil {
		return err
	}

	if strings.TrimSpace(out) == "" {
		return nil
	}

	// The target already exists, so keep the mode it has. Injection edits a file
	// in place and has no business changing who can read it.
	perm := defaultFilePerm
	if info, err := f.Stat(); err == nil {
		perm = info.Mode().Perm()
	} else {
		args.logger().Debug("failed to stat injection target, using default permissions", "error", err, "path", path)
	}

	outbytes, err := Inject(f, out, injection.At, injection.Mode)
	if err != nil {
		return err
	}

	return args.WriteFS.WriteFile(path, outbytes, perm)
}
