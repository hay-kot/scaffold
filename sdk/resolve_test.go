package sdk_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadTrip(t *testing.T, opts ...sdk.Option) *sdk.Template {
	t.Helper()
	tmpl, err := sdk.Load(tripFS(), opts...)
	require.NoError(t, err)
	return tmpl
}

func TestResolve_TripPreset(t *testing.T) {
	tmpl := loadTrip(t)

	res, err := tmpl.Resolve(tmpl.Schema().Presets["mixed"])
	require.NoError(t, err)
	require.True(t, res.Valid(), res.Errors.Fields)

	assert.Equal(t, []string{"trip", "plans", "backpacking", "logistics", "custom"}, res.Visible)
	assert.Equal(t, []string{"Backpacking", "Remote work"}, res.Answers["activities"])
	assert.NotContains(t, res.Answers, "Project")

	assert.Equal(t, "Thu Sep 24 - Mon Sep 28", res.Computed["dates"])
	assert.Equal(t, "2026.09.24-portland", res.Computed["folder"])
	assert.Equal(t, true, res.Computed["backpacking"])
	assert.Equal(t, 1, res.Computed["trail_nights"])
	assert.Equal(t, 4, res.Computed["town_days"])
	assert.Equal(t, 10, res.Computed["dog_meals"])
}

func TestResolve_Visibility(t *testing.T) {
	tmpl := loadTrip(t)

	base := map[string]any{"trip_name": "x", "start_date": "2026-01-02"}

	tests := []struct {
		name        string
		activities  any
		wantVisible bool
	}{
		{"backpacking selected", []any{"Backpacking"}, true},
		{"other activity", []any{"Swimming"}, false},
		{"no answer", nil, false},
		{"single string", "Backpacking", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := map[string]any{"activities": tt.activities}
			for k, v := range base {
				answers[k] = v
			}

			res, err := tmpl.Resolve(answers)
			require.NoError(t, err)
			assert.Equal(t, tt.wantVisible, slices.Contains(res.Visible, "backpacking"))
		})
	}
}

func TestResolve_HiddenGroupKeepsDefaultsAndSkipsValidation(t *testing.T) {
	tmpl := loadTrip(t)

	// An HTML form sends "" for a checkbox in a hidden group; "" can't
	// become a bool, and that must not fail a hidden question.
	res, err := tmpl.Resolve(map[string]any{
		"trip_name":     "x",
		"start_date":    "2026-01-02",
		"trail_nights":  "not a number",
		"bear_canister": "",
	})
	require.NoError(t, err)
	assert.True(t, res.Valid(), res.Errors.Fields)
	assert.NotContains(t, res.Visible, "backpacking")
	assert.Equal(t, false, res.Answers["bear_canister"])

	res, err = tmpl.Resolve(map[string]any{
		"trip_name":     "x",
		"start_date":    "2026-01-02",
		"activities":    []string{"Backpacking"},
		"trail_nights":  "not a number",
		"bear_canister": "",
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"trail_nights":  "must be a whole number",
		"bear_canister": "must be true or false",
	}, res.Errors.Fields)
	assert.Nil(t, res.Computed)
}

func TestResolve_Defaults(t *testing.T) {
	tmpl := loadTrip(t)

	res, err := tmpl.Resolve(nil)
	require.NoError(t, err)

	assert.Equal(t, "3", res.Answers["nights"])
	assert.Equal(t, "1", res.Answers["trail_nights"])
	assert.Equal(t, "", res.Answers["notes"])
	assert.Equal(t, []string{}, res.Answers["activities"])
	assert.Equal(t, false, res.Answers["laundry"])
	assert.Equal(t, map[string]string{
		"trip_name":  "input cannot be empty",
		"start_date": "input cannot be empty",
	}, res.Errors.Fields)
}

func TestResolve_Coercion(t *testing.T) {
	tmpl := loadTrip(t)

	var body map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{
		"trip_name": "x",
		"start_date": "2026-01-02",
		"nights": 2,
		"blank_rows": 0,
		"laundry": "true",
		"dog": true,
		"custom_items": ["a", "b"],
		"extra": {"kept": 1}
	}`), &body))

	res, err := tmpl.Resolve(body)
	require.NoError(t, err)
	require.True(t, res.Valid(), res.Errors.Fields)

	assert.Equal(t, "2", res.Answers["nights"])
	assert.Equal(t, "0", res.Answers["blank_rows"])
	assert.Equal(t, true, res.Answers["laundry"])
	assert.Equal(t, true, res.Answers["dog"])
	assert.Equal(t, []string{"a", "b"}, res.Answers["custom_items"])
	assert.Equal(t, map[string]any{"kept": float64(1)}, res.Answers["extra"])
}

func TestResolve_FieldErrors(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: name
    prompt: {message: Name}
    validate: {required: true, max: 5, match: {regex: "^[a-z]+$", message: "lowercase only"}}
  - name: pick
    prompt: {message: Pick, options: [a, b]}
  - name: picks
    prompt: {message: Picks, multi: true, options: [a, b, c]}
    validate: {min: 2}
  - name: ok
    prompt: {confirm: "Ok?"}
  - name: tags
    prompt: {message: Tags, loop: true}
`, "x"))
	require.NoError(t, err)

	tests := []struct {
		name    string
		answers map[string]any
		want    map[string]string
	}{
		{
			name:    "valid",
			answers: map[string]any{"name": "abc", "pick": "b", "picks": []any{"a", "c"}, "ok": "false"},
			want:    nil,
		},
		{
			name:    "too long",
			answers: map[string]any{"name": "abcdef", "picks": []any{"a", "b"}},
			want:    map[string]string{"name": "input must be at most 5 characters"},
		},
		{
			name:    "pattern",
			answers: map[string]any{"name": "ABC", "picks": []any{"a", "b"}},
			want:    map[string]string{"name": "lowercase only"},
		},
		{
			name:    "select outside options",
			answers: map[string]any{"name": "abc", "pick": "z", "picks": []any{"a", "z"}},
			want: map[string]string{
				"pick":  "must be one of the options",
				"picks": `"z" is not one of the options`,
			},
		},
		{
			name:    "multiselect min",
			answers: map[string]any{"name": "abc", "picks": []any{"a"}},
			want:    map[string]string{"picks": "must select at least 2"},
		},
		{
			name:    "wrong types",
			answers: map[string]any{"name": []any{"x"}, "picks": []any{"a", "b"}, "ok": "maybe", "tags": map[string]any{}},
			want: map[string]string{
				"name": "must be a string",
				"ok":   "must be true or false",
				"tags": "must be a list of strings",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := tmpl.Resolve(tt.answers)
			require.NoError(t, err)
			assert.Equal(t, tt.want, res.Errors.Fields)
			assert.Equal(t, tt.want == nil, res.Valid())
		})
	}
}

func TestResolve_ProjectModeNeedsName(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml":            {Data: []byte("questions: []")},
		"{{ .Project }}/README.md": {Data: []byte("# {{ .Project }}")},
	})
	require.NoError(t, err)

	res, err := tmpl.Resolve(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Project": "input cannot be empty"}, res.Errors.Fields)

	res, err = tmpl.Resolve(map[string]any{"Project": "My App"})
	require.NoError(t, err)
	assert.True(t, res.Valid())
	assert.Equal(t, "My App", res.Answers["Project"])
}

func TestResolve_ComputedError(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: a
    prompt: {message: A}
computed:
  bad: '{{ template "boom" }}'
`, "x"))
	require.NoError(t, err)

	_, err = tmpl.Resolve(nil)
	require.ErrorContains(t, err, "boom")
}

func TestValidationError(t *testing.T) {
	err := &sdk.ValidationError{Fields: map[string]string{"b": "two", "a": "one"}}
	assert.EqualError(t, err, "invalid answers: a: one; b: two")
}

func TestResolve_MultiselectDefaultKeepsOnlyOptions(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: langs
    prompt: {message: Langs, multi: true, options: [go, rust], default: [go, python]}
`, "x"))
	require.NoError(t, err)

	assert.Equal(t, []string{"go"}, tmpl.Schema().Groups[0].Questions[0].Default)

	res, err := tmpl.Resolve(nil)
	require.NoError(t, err)
	assert.True(t, res.Valid(), res.Errors.Fields)
	assert.Equal(t, []string{"go"}, res.Answers["langs"])
}

func TestResolve_ListDropsEmptyEntries(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: tags
    prompt: {message: Tags, loop: true}
    validate: {required: true}
`, "x"))
	require.NoError(t, err)

	tests := []struct {
		name   string
		answer any
		want   []string
		valid  bool
	}{
		{name: "empty string", answer: "", want: []string{}, valid: false},
		{name: "blank row", answer: []any{""}, want: []string{}, valid: false},
		{name: "blank among entries", answer: []any{"a", "", "b"}, want: []string{"a", "b"}, valid: true},
		{name: "string slice", answer: []string{"", "a"}, want: []string{"a"}, valid: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := tmpl.Resolve(map[string]any{"tags": tt.answer})
			require.NoError(t, err)
			assert.Equal(t, tt.want, res.Answers["tags"])
			assert.Equal(t, tt.valid, res.Valid(), res.Errors.Fields)
		})
	}
}

func TestResolve_AnswersHoldOnlyQuestionsAndCallerKeys(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: name
    prompt: {message: Name}
`, "{{ .Project }} {{ .Scaffold.Project }} {{ .Scaffold.name }}"))
	require.NoError(t, err)

	res, err := tmpl.Resolve(map[string]any{"name": "a", "extra": "kept"})
	require.NoError(t, err)
	require.True(t, res.Valid())
	assert.Equal(t, map[string]any{"name": "a", "extra": "kept"}, res.Answers)

	result, err := tmpl.Render(context.Background(), map[string]any{"name": "a"})
	require.NoError(t, err)
	assert.Equal(t, "templates templates a", string(result.Files[0].Data), "renders still see Project, as in the CLI")
}
