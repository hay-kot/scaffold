// Package engine provides a simple templating engine for scaffolding projects.
package engine

import (
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"unicode"

	"github.com/gertd/go-pluralize"
	"github.com/go-sprout/sprout/sprigin"
)

// ErrTemplateIsEmpty is returned when a provided reader is empty.
var ErrTemplateIsEmpty = fmt.Errorf("template is empty")

type Vars map[string]any

type opts struct {
	delimLeft  string
	delimRight string
}

func WithDelims(left string, right string) func(*opts) {
	return func(o *opts) {
		o.delimLeft = left
		o.delimRight = right
	}
}

type Engine struct {
	logger   *slog.Logger
	fm       template.FuncMap
	partials map[string]*template.Template // Store partial templates
}

// Option configures an Engine.
type Option func(*config)

type config struct {
	funcs      template.FuncMap
	hostAccess bool
	logger     *slog.Logger
}

// WithFuncs adds template functions. They are added after the built-in
// functions, so a function with the same name replaces the built-in one.
func WithFuncs(fm template.FuncMap) Option {
	return func(c *config) {
		maps.Copy(c.funcs, fm)
	}
}

// WithoutHostAccess removes the template functions that read from the host:
// env, expandenv, expandEnv and getHostByName. Use it when the people who
// write templates must not see the host's environment or network.
func WithoutHostAccess() Option {
	return func(c *config) {
		c.hostAccess = false
	}
}

// WithLogger sets the logger for the engine and for the sprig function set,
// which logs deprecation notices. Without it, or with nil, the engine
// discards its logs.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) {
		if l == nil {
			l = slog.New(slog.DiscardHandler)
		}
		c.logger = l
	}
}

// hostAccessFuncs is unexported so no importer can shrink the set that
// WithoutHostAccess removes.
var hostAccessFuncs = []string{"env", "expandenv", "expandEnv", "getHostByName"}

// HostAccessFuncs returns the names of the template functions that
// WithoutHostAccess removes.
func HostAccessFuncs() []string {
	return slices.Clone(hostAccessFuncs)
}

// New returns an Engine with the sprig function set, pluralize helpers,
// wraptmpl and partial. With no options it keeps every function, including
// the ones that read the host.
func New(options ...Option) *Engine {
	cfg := config{
		funcs:      template.FuncMap{},
		hostAccess: true,
		logger:     slog.New(slog.DiscardHandler),
	}
	for _, opt := range options {
		opt(&cfg)
	}

	fm := sprigin.FuncMapWith(sprigin.WithLogger(cfg.logger))
	if !cfg.hostAccess {
		for _, name := range hostAccessFuncs {
			delete(fm, name)
		}
	}

	e := &Engine{
		logger:   cfg.logger,
		fm:       fm,
		partials: map[string]*template.Template{},
	}

	// Template Utilities
	fm["wraptmpl"] = wraptmpl

	// Pluralize
	client := pluralize.NewClient()

	fm["isPlural"] = client.IsPlural
	fm["isSingular"] = client.IsSingular
	fm["toSingular"] = client.Singular
	fm["toPlural"] = client.Plural

	// Re-usable Partials
	fm["partial"] = func(name string, data any) (string, error) {
		tmpl, exists := e.partials[name]
		if !exists {
			return "", fmt.Errorf("partial not found: %s", name)
		}

		var buf strings.Builder
		err := tmpl.Execute(&buf, data)
		if err != nil {
			return "", err
		}

		return buf.String(), nil
	}

	maps.Copy(fm, cfg.funcs)

	return e
}

// Logger returns the engine's logger. It is never nil.
func (e *Engine) Logger() *slog.Logger {
	return e.logger
}

func (e *Engine) parse(tmpl string, opt opts) (*template.Template, error) {
	return template.New("scaffold").
		Funcs(e.fm).
		Delims(opt.delimLeft, opt.delimRight).
		Parse(tmpl)
}

func isTemplate(s string) bool {
	return strings.Contains(s, "{{")
}

func (e *Engine) TmplString(str string, vars any) (string, error) {
	if !isTemplate(str) {
		return str, nil
	}

	opt := opts{
		delimLeft:  "{{",
		delimRight: "}}",
	}

	tmpl, err := e.parse(str, opt)
	if err != nil {
		e.logger.Error("failed to parse template", "error", err)
		return "", err
	}

	out := &strings.Builder{}

	err = e.Render(out, tmpl, vars)
	if err != nil {
		e.logger.Error("failed to render template", "error", err)
		return "", err
	}

	return out.String(), nil
}

// Factory returns a new template from the provided reader.
// if the reader is empty, an ErrTemplateIsEmpty is returned.
func (e *Engine) Factory(reader io.Reader, opfns ...func(*opts)) (*template.Template, error) {
	if reader == nil {
		return nil, fmt.Errorf("reader is nil")
	}

	out, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	if len(out) == 0 {
		return nil, ErrTemplateIsEmpty
	}

	opt := opts{
		delimLeft:  "{{",
		delimRight: "}}",
	}

	for _, fn := range opfns {
		fn(&opt)
	}

	return e.parse(string(out), opt)
}

func (e *Engine) Render(w io.Writer, tmpl *template.Template, vars any) error {
	err := tmpl.Execute(w, vars)
	if err != nil {
		return err
	}

	return nil
}

// RegisterPartialsFS walks a [fs.FS] and registers all files as partials for the engine.
// It will use a relative path from the specified directory for each partial within the fs.
// If dirname is provided, that prefix will be removed from partial names.
//
// Example with dirname = "templates":
//
//	├── templates/
//	│   ├── common/
//	│   │    ├── snippet1.tmpl
//	│   │    └── snippet2.tmpl
//	│   ├── header.tmpl
//	│   └── footer.tmpl
//
// This structure will register the following partials
// - common/snippet1
// - common/snippet2
// - header
// - footer
func (e *Engine) RegisterPartialsFS(rfs fs.FS, dirname string) error {
	return fs.WalkDir(rfs, dirname, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("failed to walk partials directory: %w", err)
		}

		if d.IsDir() {
			return nil
		}

		content, err := fs.ReadFile(rfs, path)
		if err != nil {
			return fmt.Errorf("failed to read partial file %s: %w", path, err)
		}

		name := strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(dirname)+"/")

		// Dotfiles like .gitkeep are all extension; trimming would leave an empty name.
		if ext := filepath.Ext(name); ext != "" && ext != filepath.Base(name) {
			name = strings.TrimSuffix(name, ext)
		}

		return e.RegisterPartial(name, string(content))
	})
}

func (e *Engine) RegisterPartial(name string, content string, opfns ...func(*opts)) error {
	if !IsValidPartialName(name) {
		return fmt.Errorf("invalid partial name: %s", name)
	}

	opt := opts{
		delimLeft:  "{{",
		delimRight: "}}",
	}

	for _, fn := range opfns {
		fn(&opt)
	}

	tmpl, err := e.parse(content, opt)
	if err != nil {
		return fmt.Errorf("failed to parse partial template %s: %w", name, err)
	}

	e.logger.Debug("registering partial", "name", name)
	e.partials[name] = tmpl
	return nil
}

func IsValidIdentifier(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

// IsValidPartialName reports whether name can be used as a partial key. Partials are
// looked up by string, not parsed as identifiers, so any file name works and only
// unusable path shapes are rejected.
func IsValidPartialName(name string) bool {
	if name == "" {
		return false
	}

	for _, segment := range strings.Split(name, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}

	return true
}
