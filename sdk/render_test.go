package sdk_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRender_Trip(t *testing.T) {
	tmpl := loadTrip(t)

	result, err := tmpl.Render(context.Background(), tmpl.Schema().Presets["mixed"])
	require.NoError(t, err)

	var paths []string
	for _, f := range result.Files {
		paths = append(paths, f.Path)
	}
	assert.Equal(t, []string{
		"trips/2026.09.24-portland/packing-list.html",
		"trips/2026.09.24-portland/packing-list.md",
	}, paths)

	md := result.Find("**/*.md")
	require.Len(t, md, 1)
	assert.True(t, strings.HasPrefix(string(md[0].Data), "# Portland Packing List\n"))
	assert.Equal(t, fs.FileMode(0o644), md[0].Mode.Perm())
	assert.Contains(t, result.Post, "trips/2026.09.24-portland/packing-list.md")

	data, err := fs.ReadFile(result.FS(), "trips/2026.09.24-portland/packing-list.md")
	require.NoError(t, err)
	assert.Equal(t, md[0].Data, data)
}

func TestRender_InvalidAnswers(t *testing.T) {
	tmpl := loadTrip(t)

	_, err := tmpl.Render(context.Background(), map[string]any{"trip_name": "x"})

	var verr *sdk.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, map[string]string{"start_date": "input cannot be empty"}, verr.Fields)
}

func TestRender_Canceled(t *testing.T) {
	tmpl := loadTrip(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := tmpl.Render(ctx, tmpl.Schema().Presets["mixed"])
	require.ErrorIs(t, err, context.Canceled)
}

func TestRender_SkipsHooksAndInjections(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml": {Data: []byte(`
questions:
  - name: name
    prompt: {message: Name}
inject:
  - name: missing target
    path: does/not/exist.txt
    at: "# marker"
    template: "{{ .Scaffold.name }}"
`)},
		"templates/hello.txt":     {Data: []byte("hello {{ .Scaffold.name }}"), Mode: 0o600},
		"hooks/post_scaffold.sh":  {Data: []byte("#!/bin/sh\ntouch /tmp/should-not-exist\n")},
		"templates/sub/script.sh": {Data: []byte("#!/bin/sh"), Mode: 0o755},
	})
	require.NoError(t, err)

	result, err := tmpl.Render(context.Background(), map[string]any{"name": "world"})
	require.NoError(t, err)

	require.Len(t, result.Files, 2)
	assert.Equal(t, "hello.txt", result.Files[0].Path)
	assert.Equal(t, "hello world", string(result.Files[0].Data))
	assert.Equal(t, fs.FileMode(0o600), result.Files[0].Mode.Perm())
	assert.Equal(t, fs.FileMode(0o755), result.Files[1].Mode.Perm())
}

func TestRender_ProjectMode(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml":                 {Data: []byte("questions: []")},
		"{{ .ProjectKebab }}/README.md": {Data: []byte("# {{ .Project }}")},
	})
	require.NoError(t, err)

	result, err := tmpl.Render(context.Background(), map[string]any{"Project": "My App"})
	require.NoError(t, err)
	require.Len(t, result.Files, 1)
	assert.Equal(t, "my-app/README.md", result.Files[0].Path)
	assert.Equal(t, "# My App", string(result.Files[0].Data))
}

func TestRender_Concurrent(t *testing.T) {
	tmpl := loadTrip(t)
	presets := tmpl.Schema().Presets

	errs := make(chan error, len(presets)*4)
	for range 4 {
		for _, preset := range presets {
			go func() {
				_, err := tmpl.Render(context.Background(), preset)
				errs <- err
			}()
		}
	}
	for range len(presets) * 4 {
		require.NoError(t, <-errs)
	}
}

func TestCheckPresets_Trip(t *testing.T) {
	tmpl := loadTrip(t)
	assert.Empty(t, tmpl.CheckPresets(context.Background()))
}

func TestCheckPresets_Errors(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: name
    prompt: {message: Name}
    validate: {required: true}
presets:
  good:
    name: ok
  invalid:
    name: ""
  typo:
    name: ok
    extra: x
`, "{{ .Scaffold.name }}\n{{ .Scaffold.missing }}{{ if .Scaffold.extra }}{{ .Scaffold.nope }}{{ end }}"))
	require.NoError(t, err)

	errs := tmpl.CheckPresets(context.Background())
	require.Len(t, errs, 3)

	assert.Equal(t, "good", errs[0].Preset)
	assert.EqualError(t, errs[0], `preset "good": <no value> in out.md line 2`)

	assert.Equal(t, "invalid", errs[1].Preset)
	var verr *sdk.ValidationError
	assert.True(t, errors.As(errs[1], &verr))

	assert.Equal(t, "typo", errs[2].Preset)
}

func TestRender_RecursivePartialIsAnError(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml":      {Data: []byte("questions: []\npresets:\n  default: {}\n")},
		"templates/out.md":   {Data: []byte(`{{ partial "loop" . }}`)},
		"partials/loop.tmpl": {Data: []byte(`{{ partial "loop" . }}`)},
	})
	require.NoError(t, err)

	_, err = tmpl.Render(context.Background(), nil)
	require.ErrorContains(t, err, `partial "loop": partials nest more than 64 deep`)

	errs := tmpl.CheckPresets(context.Background())
	require.Len(t, errs, 1)
	assert.ErrorContains(t, errs[0], "nest more than 64 deep")
}

func TestCheckPresets_ProjectModePresetWithoutName(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml": {Data: []byte(`
questions:
  - name: color
    prompt: {message: Color}
presets:
  unnamed: {color: red}
  empty: {Project: "", color: red}
  named: {Project: mine, color: red}
`)},
		"{{ .Project }}/a.txt": {Data: []byte("{{ .Project }} {{ .Scaffold.color }}")},
	})
	require.NoError(t, err)

	assert.Empty(t, tmpl.CheckPresets(context.Background()))

	_, err = tmpl.Render(context.Background(), map[string]any{"color": "red"})
	var verr *sdk.ValidationError
	require.ErrorAs(t, err, &verr, "Render still requires a name")
}

func TestRender_FirstFileWinsOnPathCollision(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml": {Data: []byte(`
questions:
  - name: name
    prompt: {message: Name}
`)},
		"templates/b.txt":                    {Data: []byte("plain")},
		"templates/{{ .Scaffold.name }}.txt": {Data: []byte("templated {{ .Scaffold.name }}")},
	})
	require.NoError(t, err)

	result, err := tmpl.Render(context.Background(), map[string]any{"name": "b"})
	require.NoError(t, err)
	require.Len(t, result.Files, 1)
	assert.Equal(t, "b.txt", result.Files[0].Path)
	assert.Equal(t, "plain", string(result.Files[0].Data))
}

func TestRender_HostAccessFuncsOffByDefault(t *testing.T) {
	t.Setenv("SCAFFOLD_SDK_TEST_SECRET", "leaked")

	tests := []struct {
		fn   string
		body string
	}{
		{fn: "env", body: `{{ env "SCAFFOLD_SDK_TEST_SECRET" }}`},
		{fn: "expandenv", body: `{{ expandenv "$SCAFFOLD_SDK_TEST_SECRET" }}`},
		{fn: "expandEnv", body: `{{ expandEnv "$SCAFFOLD_SDK_TEST_SECRET" }}`},
		{fn: "getHostByName", body: `{{ getHostByName "localhost" }}`},
	}

	for _, tt := range tests {
		t.Run(tt.fn, func(t *testing.T) {
			tmpl, err := sdk.Load(templateFS("questions: []\n", tt.body))
			require.NoError(t, err)

			result, err := tmpl.Render(context.Background(), nil)
			require.ErrorContains(t, err, `function "`+tt.fn+`" not defined`)
			assert.Nil(t, result)
		})
	}
}

func TestRender_WithUnsafeFuncs(t *testing.T) {
	t.Setenv("SCAFFOLD_SDK_TEST_SECRET", "shown")

	tmpl, err := sdk.Load(templateFS("questions: []\n", `{{ env "SCAFFOLD_SDK_TEST_SECRET" }}`), sdk.WithUnsafeFuncs())
	require.NoError(t, err)

	result, err := tmpl.Render(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, "shown", string(result.Files[0].Data))
}
