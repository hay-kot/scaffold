package scaffold

import (
	"github.com/hay-kot/scaffold/internal/validators"
)

func QuestionGroupBy(questions []Question) [][]Question {
	grouped := [][]Question{}

outer:
	for _, q := range questions {
		if q.Group == "" {
			grouped = append(grouped, []Question{q})
			continue
		}

		for i, group := range grouped {
			if group[0].Group == q.Group {
				grouped[i] = append(group, q)
				continue outer
			}
		}

		grouped = append(grouped, []Question{q})
	}

	return grouped
}

type Question struct {
	Name     string              `yaml:"name"`
	Group    string              `yaml:"group"`
	Prompt   AnyPrompt           `yaml:"prompt"`
	When     string              `yaml:"when"`
	Required bool                `yaml:"required"`
	Validate validators.Validate `yaml:"validate"`
}

func (q Question) Title() string {
	if q.Prompt.Confirm != nil {
		return unwrap(q.Prompt.Confirm)
	}

	return unwrap(q.Prompt.Message)
}

func (q Question) Description() string {
	return unwrap(q.Prompt.Description)
}

type AnyPrompt struct {
	Message     *string   `yaml:"message"`
	Description *string   `yaml:"description"`
	Default     any       `yaml:"default"`
	Confirm     *string   `yaml:"confirm"`
	Options     *[]string `yaml:"options"`
	Loop        bool      `yaml:"loop"`
	Multi       bool      `yaml:"multi"`
}

func (p AnyPrompt) IsSelect() bool {
	return p.Message != nil && p.Options != nil
}

func (p AnyPrompt) IsConfirm() bool {
	return p.Confirm != nil
}

func (p AnyPrompt) IsInput() bool {
	return p.Message != nil
}

func (p AnyPrompt) IsInputLoop() bool {
	return p.IsInput() && p.Loop
}

func (p AnyPrompt) IsTextInput() bool {
	return p.IsInput() && !p.Loop && p.Multi
}

func (p AnyPrompt) IsMultiSelect() bool {
	return p.IsSelect() && p.Multi
}

func unwrap[T any](v *T) T {
	if v == nil {
		var zero T
		return zero
	}

	return *v
}
