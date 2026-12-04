// Package sdk loads, resolves and renders scaffold templates without a
// terminal, a disk or hooks. It is the API for programs that embed scaffold,
// for example a web form that collects answers and shows the rendered files.
//
// A [Template] is safe for concurrent use once [Load] returns it.
package sdk

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/scaffold"
)

// Option configures [Load].
type Option func(*config)

type config struct {
	funcs  template.FuncMap
	unsafe bool
	logger *slog.Logger
	limits Limits
	strict bool
}

// WithFuncs adds template functions on top of the default set. A function
// with the same name as a built-in one replaces it.
func WithFuncs(fm template.FuncMap) Option {
	return func(c *config) {
		maps.Copy(c.funcs, fm)
	}
}

// WithUnsafeFuncs keeps the template functions that read the host: env,
// expandenv, expandEnv and getHostByName. Without it, a template that calls
// one of them fails to parse.
func WithUnsafeFuncs() Option {
	return func(c *config) {
		c.unsafe = true
	}
}

// WithLogger sets the logger for template and render logs. Without it, or
// with nil, logs are discarded.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) {
		c.logger = l
	}
}

// Limits bounds the work of one [Template.Render], and of each preset that
// [Template.CheckPresets] renders. A zero field means no limit. Past a limit,
// Render returns an error that wraps [ErrLimitExceeded].
//
// Limits bound template execution: loops, partials and output. They do not
// bound one call of a function that builds a big value, such as sprig's
// repeat or until; replace those through [WithFuncs] when templates come
// from people you do not trust.
type Limits struct {
	// MaxOutputBytes caps the bytes that templates write in one render:
	// file contents, file paths, `when` conditions, computed values and the
	// post message, summed.
	MaxOutputBytes int64
	// MaxSteps caps the template steps in one render. Every execution of a
	// template, partial or {{template}} call is one step, and so is every
	// range iteration.
	MaxSteps int64
	// Timeout caps the wall time of one render. Render checks it, and its
	// ctx, at every step, so it also stops a loop inside one file.
	Timeout time.Duration
}

// ErrLimitExceeded is wrapped by the error Render returns when a render goes
// past one of its [Limits].
var ErrLimitExceeded = errors.New("render limit exceeded")

// WithLimits sets the limits for each render. Without it, renders have no
// limits.
func WithLimits(l Limits) Option {
	return func(c *config) {
		c.limits = l
	}
}

// WithStrictPresetKeys makes [Template.CheckPresets] report a preset key
// that names no question, as a [PresetError] that wraps an
// [*UnknownPresetKeyError]. Without it, Render ignores such keys for
// questions, and so does the CLI.
func WithStrictPresetKeys() Option {
	return func(c *config) {
		c.strict = true
	}
}

// Template is a loaded scaffold template.
type Template struct {
	fsys    fs.FS
	cfg     config
	project *scaffold.Project
	// questions includes the project name question in project mode, in the
	// position the CLI asks it.
	questions []scaffold.Question
	groups    [][]scaffold.Question
	// eng evaluates `when` and computed values. Render builds its own engine,
	// because rendering registers partials on the engine it uses.
	eng *engine.Engine
}

// Load reads scaffold.yaml (or scaffold.yml) from the root of fsys and checks
// the template's structure: one root template directory, a known prompt type
// for every question, unique question names, valid regular expressions, and
// `when` and computed templates that parse. It returns every problem it finds,
// joined with [errors.Join].
//
// fsys can be [os.DirFS], an [embed.FS] through [fs.Sub], an [fstest.MapFS],
// or any other [fs.FS]. Load and the methods of Template only read from it.
func Load(fsys fs.FS, opts ...Option) (*Template, error) {
	cfg := config{funcs: template.FuncMap{}}
	for _, opt := range opts {
		opt(&cfg)
	}

	// Every render writes to an empty tree, so NoClobber only decides which
	// file wins when two render to the same path: the first, as in the CLI,
	// which turns it on unless --overwrite is given.
	p, err := scaffold.LoadProject(fsys, scaffold.Options{NoClobber: true})
	if err != nil {
		return nil, err
	}

	questions := p.Conf.Questions
	if p.ProjectMode() {
		// The CLI does not enforce the name question's top-level `required`,
		// but an empty name renders the root directory as "", so the library
		// does.
		name := scaffold.ProjectNameQuestion()
		name.Validate.Required = true
		questions = append([]scaffold.Question{name}, questions...)
	}

	t := &Template{
		fsys:      fsys,
		cfg:       cfg,
		project:   p,
		questions: questions,
		groups:    scaffold.QuestionGroupBy(questions),
	}
	t.eng = t.newEngine()

	if err := t.check(); err != nil {
		return nil, err
	}

	return t, nil
}

func (t *Template) newEngine(extra ...engine.Option) *engine.Engine {
	opts := []engine.Option{
		engine.WithLogger(t.cfg.logger),
		engine.WithFuncs(t.cfg.funcs),
	}
	opts = append(opts, extra...)
	if !t.cfg.unsafe {
		opts = append(opts, engine.WithoutHostAccess())
	}
	return engine.New(opts...)
}

func (t *Template) check() error {
	var errs []error

	seen := map[string]bool{}
	for _, q := range t.questions {
		if q.Name == "" {
			errs = append(errs, fmt.Errorf("question with message %q: name is empty", q.Title()))
			continue
		}
		if seen[q.Name] {
			errs = append(errs, fmt.Errorf("question %q: name is used more than once", q.Name))
		}
		seen[q.Name] = true

		if err := checkQuestion(q); err != nil {
			errs = append(errs, fmt.Errorf("question %q: %w", q.Name, err))
		}

		if q.When != "" {
			if err := t.parses(q.When); err != nil {
				errs = append(errs, fmt.Errorf("question %q: when: %w", q.Name, err))
			}
		}
	}

	for _, name := range sortedKeys(t.project.Conf.Computed) {
		if err := t.parses(t.project.Conf.Computed[name]); err != nil {
			errs = append(errs, fmt.Errorf("computed %q: %w", name, err))
		}
	}

	return errors.Join(errs...)
}

func checkQuestion(q scaffold.Question) error {
	kind, ok := kindOf(q)
	if !ok {
		return errors.New("unknown prompt type: set message, confirm, or message with options")
	}

	if (kind == KindSelect || kind == KindMultiSelect) && len(*q.Prompt.Options) == 0 {
		return errors.New("options is empty")
	}

	// validators.Match compiles with regexp.MustCompile, so a bad pattern
	// would panic at answer time instead of failing here.
	if re := q.Validate.Match.Regex; re != "" {
		if _, err := regexp.Compile(re); err != nil {
			return fmt.Errorf("validate.match.regex: %w", err)
		}
	}

	return nil
}

func (t *Template) parses(tmpl string) error {
	_, err := t.eng.Factory(strings.NewReader(tmpl))
	if errors.Is(err, engine.ErrTemplateIsEmpty) {
		return nil
	}
	return err
}
