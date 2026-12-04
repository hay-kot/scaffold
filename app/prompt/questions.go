package prompt

import (
	"fmt"

	"charm.land/huh/v2"
	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/scaffold"
	"github.com/hay-kot/scaffold/internal/huhext"
	"github.com/hay-kot/scaffold/internal/validators"
)

// ToAskable builds the huh field for q, seeded with def when it holds a value
// of the right type and with the question's own default otherwise.
func ToAskable(q scaffold.Question, def any) (*Askable, error) {
	switch {
	case q.Prompt.IsMultiSelect():
		defValue := parseDefaultStrings(def, q.Prompt.Default)

		prompt := huh.NewMultiSelect[string]().
			Title(q.Title()).
			Description(q.Description()).
			Options(toHuhOptions(q.Prompt.Options)...).
			Value(&defValue)

		vals := validators.GetValidatorFuncs[[]string](q.Validate)
		if len(vals) > 0 {
			prompt.Validate(validators.Combine(vals...))
		}

		return NewAskable(q.Title(), q.Name, prompt, func(vars engine.Vars) error {
			vars[q.Name] = prompt.GetValue().([]string)
			return nil
		}), nil
	case q.Prompt.IsSelect():
		defValue := parseDefaultString(def, q.Prompt.Default)

		prompt := huh.NewSelect[string]().
			Title(q.Title()).
			Description(q.Description()).
			Options(toHuhOptions(q.Prompt.Options)...).
			Value(&defValue)

		vals := validators.GetValidatorFuncs[string](q.Validate)
		if len(vals) > 0 {
			prompt.Validate(validators.Combine(vals...))
		}

		return NewAskable(q.Title(), q.Name, prompt, func(vars engine.Vars) error {
			vars[q.Name] = prompt.GetValue().(string)
			return nil
		}), nil

	case q.Prompt.IsConfirm():
		defValue := parseDefaultBool(def, q.Prompt.Default)
		prompt := huh.NewConfirm().
			Title(q.Title()).
			Description(q.Description()).
			Value(&defValue)

		return NewAskable(q.Title(), q.Name, prompt, func(vars engine.Vars) error {
			vars[q.Name] = prompt.GetValue().(bool)
			return nil
		}), nil
	case q.Prompt.IsInputLoop():
		defValue := parseDefaultStrings(def, q.Prompt.Default)

		prompt := huhext.NewLoopedInput().
			Title(q.Title()).
			Description(q.Description()).
			Value(defValue)

		vals := validators.GetValidatorFuncs[[]string](q.Validate)
		if len(vals) > 0 {
			prompt.Validate(validators.Combine(vals...))
		}

		return NewAskable(q.Title(), q.Name, prompt, func(vars engine.Vars) error {
			vars[q.Name] = prompt.GetValue().([]string)
			return nil
		}), nil

	case q.Prompt.IsTextInput():
		defValue := parseDefaultString(def, q.Prompt.Default)

		prompt := huh.NewText().
			Title(q.Title()).
			Description(q.Description()).
			Value(&defValue)

		vals := validators.GetValidatorFuncs[string](q.Validate)
		if len(vals) > 0 {
			prompt.Validate(validators.Combine(vals...))
		}

		return NewAskable(q.Title(), q.Name, prompt, func(vars engine.Vars) error {
			vars[q.Name] = prompt.GetValue().(string)
			return nil
		}), nil

	case q.Prompt.IsInput():
		defValue := parseDefaultString(def, q.Prompt.Default)

		prompt := huh.NewInput().
			Title(q.Title()).
			Description(q.Description()).
			Value(&defValue)

		vals := validators.GetValidatorFuncs[string](q.Validate)
		if len(vals) > 0 {
			prompt.Validate(validators.Combine(vals...))
		}

		return NewAskable(q.Title(), q.Name, prompt, func(vars engine.Vars) error {
			vars[q.Name] = prompt.GetValue().(string)
			return nil
		}), nil

	default:
		return nil, fmt.Errorf("question %q: unknown prompt type", q.Name)
	}
}

func toHuhOptions(opts *[]string) []huh.Option[string] {
	out := make([]huh.Option[string], len(*opts))
	for i, opt := range *opts {
		out[i] = huh.NewOption(opt, opt)
	}
	return out
}
