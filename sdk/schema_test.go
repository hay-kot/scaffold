package sdk_test

import (
	"testing"
	"testing/fstest"

	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchema_Trip(t *testing.T) {
	tmpl, err := sdk.Load(tripFS())
	require.NoError(t, err)

	s := tmpl.Schema()

	assert.False(t, s.NeedsName)
	assert.Contains(t, s.Pre, "# Packing list")
	assert.Contains(t, s.Post, "{{ .Scaffold.trip_name }}")
	assert.Len(t, s.Presets, 4)

	var names []string
	for _, g := range s.Groups {
		names = append(names, g.Name)
	}
	assert.Equal(t, []string{"trip", "plans", "backpacking", "logistics", "custom"}, names)

	backpacking := s.Groups[2]
	assert.True(t, backpacking.Conditional)
	assert.False(t, s.Groups[0].Conditional)

	byName := map[string]sdk.Question{}
	for _, g := range s.Groups {
		for _, q := range g.Questions {
			byName[q.Name] = q
		}
	}

	assert.Equal(t, sdk.Question{
		Name:        "nights",
		Kind:        sdk.KindInput,
		Message:     "How many nights in total?",
		Default:     "3",
		Required:    true,
		Pattern:     "^[0-9]+$",
		PatternHint: "must be a whole number",
	}, byName["nights"])

	assert.Equal(t, sdk.KindMultiSelect, byName["activities"].Kind)
	assert.Equal(t, []string{"Backpacking", "Day hiking", "Swimming", "Remote work"}, byName["activities"].Options)
	assert.Equal(t, []string{}, byName["activities"].Default)

	assert.Equal(t, sdk.KindConfirm, byName["bear_canister"].Kind)
	assert.Equal(t, "Is a bear canister required?", byName["bear_canister"].Message)
	assert.Equal(t, false, byName["bear_canister"].Default)

	assert.Equal(t, sdk.KindList, byName["custom_items"].Kind)
	assert.Equal(t, "", byName["notes"].Default)
	assert.False(t, byName["notes"].Required)
}

func TestSchema_Kinds(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: input
    prompt: {message: Input}
  - name: text
    prompt: {message: Text, multi: true}
  - name: confirm
    prompt: {confirm: "Confirm?", default: true}
  - name: select
    prompt: {message: Select, options: [a, b], default: b}
  - name: select_no_default
    prompt: {message: Select, options: [a, b]}
  - name: select_bad_default
    prompt: {message: Select, options: [a, b], default: z}
  - name: multiselect
    prompt: {message: Multi, multi: true, options: [a, b, c], default: [b, c]}
  - name: list
    prompt: {message: List, loop: true, default: [x]}
    validate: {min: 1, max: 3}
`, "x"))
	require.NoError(t, err)

	type kindDefault struct {
		Kind    sdk.Kind
		Default any
	}
	got := map[string]kindDefault{}
	for _, g := range tmpl.Schema().Groups {
		require.Len(t, g.Questions, 1, "ungrouped questions get a group each")
		q := g.Questions[0]
		assert.Equal(t, q.Name, g.Name)
		got[q.Name] = kindDefault{q.Kind, q.Default}
	}

	assert.Equal(t, map[string]kindDefault{
		"input":              {sdk.KindInput, ""},
		"text":               {sdk.KindText, ""},
		"confirm":            {sdk.KindConfirm, true},
		"select":             {sdk.KindSelect, "b"},
		"select_no_default":  {sdk.KindSelect, "a"},
		"select_bad_default": {sdk.KindSelect, "a"},
		"multiselect":        {sdk.KindMultiSelect, []string{"b", "c"}},
		"list":               {sdk.KindList, []string{"x"}},
	}, got)
}

func TestSchema_ProjectMode(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml": {Data: []byte(`
questions:
  - name: description
    prompt: {message: Description}
`)},
		"{{ .Project }}/README.md": {Data: []byte("# {{ .Project }}")},
	})
	require.NoError(t, err)

	s := tmpl.Schema()
	assert.True(t, s.NeedsName)
	require.Len(t, s.Groups, 2)
	assert.Equal(t, "default", s.Groups[0].Name)
	assert.Equal(t, "Project", s.Groups[0].Questions[0].Name)
	assert.True(t, s.Groups[0].Questions[0].Required)
}

func TestSchema_ReturnsCopies(t *testing.T) {
	tmpl, err := sdk.Load(tripFS())
	require.NoError(t, err)

	s := tmpl.Schema()
	s.Presets["mixed"]["activities"].([]any)[0] = "changed"
	s.Groups[1].Questions[0].Options[0] = "changed"

	again := tmpl.Schema()
	assert.Equal(t, "Backpacking", again.Presets["mixed"]["activities"].([]any)[0])
	assert.Equal(t, "Backpacking", again.Groups[1].Questions[0].Options[0])
}
