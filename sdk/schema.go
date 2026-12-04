package sdk

import (
	"maps"
	"slices"

	"github.com/hay-kot/scaffold/app/scaffold"
)

// Schema describes a template's questions as plain data that encodes to JSON.
type Schema struct {
	// Pre is the raw pre message, in markdown.
	Pre string `json:"pre,omitempty"`
	// Post is the raw post message. It is a template; [Result] holds the
	// rendered one.
	Post string `json:"post,omitempty"`
	// NeedsName is true for a template with a "{{ .Project }}" root
	// directory. Groups then starts with the "Project" question, as in the CLI.
	NeedsName bool                      `json:"needs_name"`
	Groups    []Group                   `json:"groups"`
	Presets   map[string]map[string]any `json:"presets,omitempty"`
}

// Group is a set of questions that are shown or hidden together.
type Group struct {
	// Name is the question's group, or the question's name when it has no
	// group.
	Name string `json:"name"`
	// Conditional is true when the group has a `when` condition. Resolve
	// reports whether it is visible.
	Conditional bool       `json:"conditional"`
	Questions   []Question `json:"questions"`
}

// Kind is the type of input a question asks for.
type Kind string

const (
	// KindInput is a single-line string.
	KindInput Kind = "input"
	// KindText is a multi-line string.
	KindText Kind = "text"
	// KindConfirm is a bool.
	KindConfirm Kind = "confirm"
	// KindSelect is one string from Options.
	KindSelect Kind = "select"
	// KindMultiSelect is a []string from Options.
	KindMultiSelect Kind = "multiselect"
	// KindList is a []string of free-form entries.
	KindList Kind = "list"
)

// Question is one question of a template.
type Question struct {
	Name        string `json:"name"`
	Kind        Kind   `json:"kind"`
	Message     string `json:"message"`
	Description string `json:"description,omitempty"`
	// Default is the value an unanswered question gets: a string for input,
	// text and select, a bool for confirm, and a []string for multiselect
	// and list.
	Default any      `json:"default"`
	Options []string `json:"options,omitempty"`
	// Required means the answer can't be empty. It comes from
	// validate.required or validate.min. The top-level `required` key of a
	// question is not enforced by the CLI, so it does not count here either.
	Required bool `json:"required"`
	// Min and Max limit the length of a string, or the number of entries of
	// a list. Zero means no limit.
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
	// Pattern is a Go regular expression the answer must match. For a list
	// every entry must match.
	Pattern     string `json:"pattern,omitempty"`
	PatternHint string `json:"pattern_hint,omitempty"`
}

// Schema returns the template's questions, grouped in the order the CLI asks
// them. Every call returns a new value.
func (t *Template) Schema() Schema {
	conf := t.project.Conf

	s := Schema{
		Pre:       conf.Messages.Pre,
		Post:      conf.Messages.Post,
		NeedsName: t.project.ProjectMode(),
		Groups:    make([]Group, 0, len(t.groups)),
	}

	if len(conf.Presets) > 0 {
		s.Presets = make(map[string]map[string]any, len(conf.Presets))
		for name, preset := range conf.Presets {
			s.Presets[name] = deepCopy(preset).(map[string]any)
		}
	}

	for _, group := range t.groups {
		g := Group{
			Name:        groupName(group),
			Conditional: group[0].When != "",
			Questions:   make([]Question, 0, len(group)),
		}
		for _, q := range group {
			g.Questions = append(g.Questions, toSchemaQuestion(q))
		}
		s.Groups = append(s.Groups, g)
	}

	return s
}

func groupName(group []scaffold.Question) string {
	if group[0].Group != "" {
		return group[0].Group
	}
	return group[0].Name
}

func toSchemaQuestion(q scaffold.Question) Question {
	kind, _ := kindOf(q)

	out := Question{
		Name:        q.Name,
		Kind:        kind,
		Message:     q.Title(),
		Description: q.Description(),
		Default:     defaultValue(q, kind),
		Required:    q.Validate.Required || q.Validate.MinLength > 0,
		Min:         q.Validate.MinLength,
		Max:         q.Validate.MaxLength,
		Pattern:     q.Validate.Match.Regex,
		PatternHint: q.Validate.Match.Message,
	}

	if q.Prompt.Options != nil {
		out.Options = slices.Clone(*q.Prompt.Options)
	}

	return out
}

// kindOf checks the prompt shapes in the same order as the CLI's prompt
// builder, so a question gets the same kind in both.
func kindOf(q scaffold.Question) (Kind, bool) {
	switch {
	case q.Prompt.IsMultiSelect():
		return KindMultiSelect, true
	case q.Prompt.IsSelect():
		return KindSelect, true
	case q.Prompt.IsConfirm():
		return KindConfirm, true
	case q.Prompt.IsInputLoop():
		return KindList, true
	case q.Prompt.IsTextInput():
		return KindText, true
	case q.Prompt.IsInput():
		return KindInput, true
	default:
		return "", false
	}
}

// defaultValue is the answer the CLI records for a question the user leaves
// as it is, or that sits in a hidden group. A select falls back to its first
// option, because the CLI's select always has one highlighted. A multiselect
// keeps only the defaults that are options, because the CLI's multiselect
// builds its answer from the options it shows.
func defaultValue(q scaffold.Question, kind Kind) any {
	def := q.Prompt.Default

	switch kind {
	case KindConfirm:
		b, _ := def.(bool)
		return b
	case KindSelect:
		s, _ := def.(string)
		opts := *q.Prompt.Options
		if !slices.Contains(opts, s) && len(opts) > 0 {
			return opts[0]
		}
		return s
	case KindMultiSelect:
		opts := *q.Prompt.Options
		return slices.DeleteFunc(defaultStrings(def), func(s string) bool {
			return !slices.Contains(opts, s)
		})
	case KindList:
		return defaultStrings(def)
	default:
		s, _ := def.(string)
		return s
	}
}

// defaultStrings keeps the string entries of a YAML list. A default of any
// other shape gives an empty list, as in the CLI.
func defaultStrings(def any) []string {
	out := []string{}
	if list, ok := def.([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// deepCopy copies the maps and slices that YAML decoding produces, so a
// caller can't change the template through a returned value.
func deepCopy(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = deepCopy(e)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = deepCopy(e)
		}
		return out
	default:
		return v
	}
}
