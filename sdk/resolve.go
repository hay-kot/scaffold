package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/scaffold"
	"github.com/hay-kot/scaffold/internal/validators"
)

// Resolution is the result of [Template.Resolve].
type Resolution struct {
	// Visible lists the names of the visible groups, in order.
	Visible []string `json:"visible"`
	// Answers holds an answer for every question, with defaults filled in
	// and types coerced, plus any extra keys the caller passed.
	Answers map[string]any `json:"answers"`
	// Computed holds the template's computed values. It is nil when Errors
	// is not empty.
	Computed map[string]any `json:"computed,omitempty"`
	// Errors holds a message per visible question whose answer is not valid.
	Errors ValidationError `json:"errors"`
}

// Valid reports whether every visible answer passed validation.
func (r *Resolution) Valid() bool {
	return len(r.Errors.Fields) == 0
}

// ValidationError holds a message per question whose answer is not valid.
type ValidationError struct {
	// Fields maps a question name to a message.
	Fields map[string]string `json:"fields,omitempty"`
}

func (e *ValidationError) Error() string {
	names := sortedKeys(e.Fields)
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = name + ": " + e.Fields[name]
	}
	return "invalid answers: " + strings.Join(parts, "; ")
}

func (e *ValidationError) add(name, msg string) {
	if e.Fields == nil {
		e.Fields = map[string]string{}
	}
	e.Fields[name] = msg
}

// Resolve works out what the CLI would do with answers, without rendering.
//
// Each answer is coerced to its question's type: a string for input, text
// and select; a bool for confirm; a []string for multiselect and list.
// Numbers and bools become strings, "true" and "false" become bools, and a
// single string becomes a one-entry list, so JSON bodies and presets both
// work. A question with no answer, or a nil one, gets its default, also when
// its group is hidden. Groups are shown or hidden by their `when` condition,
// evaluated against the coerced answers. Only visible questions are validated.
//
// Field problems go into Resolution.Errors, and the error is nil. The error
// is set only when the answers are valid and a computed value fails to
// render. With [WithLimits], `when` and computed templates run within the
// limits, and a template past one returns an error that wraps
// [ErrLimitExceeded]. Without it, Resolve has no bound.
func (t *Template) Resolve(answers map[string]any) (*Resolution, error) {
	if t.cfg.limits == (Limits{}) {
		return t.resolve(t.eng, answers)
	}

	var res *Resolution
	err := t.bounded(context.Background(), func(_ context.Context, eng *engine.Engine) error {
		var err error
		res, err = t.resolve(eng, answers)
		return err
	})
	return res, err
}

func (t *Template) resolve(eng *engine.Engine, answers map[string]any) (*Resolution, error) {
	res := &Resolution{
		Answers: maps.Clone(answers),
	}
	if res.Answers == nil {
		res.Answers = map[string]any{}
	}

	coerceErrs := map[string]string{}
	for _, q := range t.questions {
		kind, _ := kindOf(q)

		raw, ok := res.Answers[q.Name]
		if !ok || raw == nil {
			res.Answers[q.Name] = defaultValue(q, kind)
			continue
		}

		v, err := coerce(kind, raw)
		if err != nil {
			coerceErrs[q.Name] = err.Error()
			res.Answers[q.Name] = defaultValue(q, kind)
			continue
		}
		res.Answers[q.Name] = v
	}

	visible := scaffold.VisibleGroups(eng, t.groups, res.Answers)
	for i, group := range t.groups {
		if !visible[i] {
			continue
		}

		res.Visible = append(res.Visible, groupName(group))
		for _, q := range group {
			if msg, ok := coerceErrs[q.Name]; ok {
				res.Errors.add(q.Name, msg)
				continue
			}
			if err := validate(q, res.Answers[q.Name]); err != nil {
				res.Errors.add(q.Name, err.Error())
			}
		}
	}

	if !res.Valid() {
		return res, nil
	}

	_, vars, err := t.buildVars(eng, res.Answers)
	if err != nil {
		return nil, err
	}
	res.Computed = vars["Computed"].(map[string]any)

	return res, nil
}

// buildVars returns a copy of the project named from answers, and the vars
// the renderer uses. Outside project mode the vars' answers get Project set
// to the template directory name, as in the CLI; answers itself is not
// changed, so Resolution.Answers holds only what its doc promises.
func (t *Template) buildVars(eng *engine.Engine, answers map[string]any) (*scaffold.Project, engine.Vars, error) {
	p := *t.project
	if p.ProjectMode() {
		p.Name, _ = answers["Project"].(string)
	} else {
		p.Name = scaffold.TemplateDirName
		answers = maps.Clone(answers)
		answers["Project"] = scaffold.TemplateDirName
	}

	vars, err := scaffold.BuildVars(eng, &p, answers)
	if err != nil {
		return nil, nil, fmt.Errorf("computed values: %w", err)
	}
	return &p, vars, nil
}

func coerce(kind Kind, v any) (any, error) {
	switch kind {
	case KindConfirm:
		return coerceBool(v)
	case KindMultiSelect, KindList:
		return coerceStrings(v)
	default:
		return coerceString(v)
	}
}

func coerceString(v any) (string, error) {
	switch v := v.(type) {
	case string:
		return v, nil
	case bool:
		return strconv.FormatBool(v), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32), nil
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
		return fmt.Sprint(v), nil
	default:
		return "", errors.New("must be a string")
	}
}

func coerceBool(v any) (bool, error) {
	switch v := v.(type) {
	case bool:
		return v, nil
	case string:
		b, err := strconv.ParseBool(v)
		if err != nil {
			return false, errors.New("must be true or false")
		}
		return b, nil
	default:
		return false, errors.New("must be true or false")
	}
}

// coerceStrings drops empty entries, so an empty form field counts as no
// answer for `required` and `min`. The CLI's list prompt never records an
// empty entry either.
func coerceStrings(v any) ([]string, error) {
	var out []string
	switch v := v.(type) {
	case []string:
		out = slices.Clone(v)
	case []any:
		out = make([]string, 0, len(v))
		for _, e := range v {
			s, err := coerceString(e)
			if err != nil {
				return nil, errors.New("must be a list of strings")
			}
			out = append(out, s)
		}
	case string:
		out = []string{v}
	default:
		return nil, errors.New("must be a list of strings")
	}
	return slices.DeleteFunc(out, func(s string) bool { return s == "" }), nil
}

// validate applies the same validators as the CLI's prompts, and also
// rejects a select answer that is not one of the options, which the CLI's
// select can't produce.
func validate(q scaffold.Question, v any) error {
	switch v := v.(type) {
	case string:
		if q.Prompt.IsSelect() && !slices.Contains(*q.Prompt.Options, v) {
			return errors.New("must be one of the options")
		}
		return validators.Combine(validators.GetValidatorFuncs[string](q.Validate)...)(v)
	case []string:
		if q.Prompt.IsMultiSelect() {
			for _, s := range v {
				if !slices.Contains(*q.Prompt.Options, s) {
					return fmt.Errorf("%q is not one of the options", s)
				}
			}
		}
		return validators.Combine(validators.GetValidatorFuncs[[]string](q.Validate)...)(v)
	default:
		return nil
	}
}
