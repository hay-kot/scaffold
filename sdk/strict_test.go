package sdk_test

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const strictYAML = `
questions:
  - name: name
    prompt: {message: Name}
presets:
  good:
    name: ok
  typo:
    nme: ok
    Project: x
`

func TestCheckPresets_StrictKeysNamePresetAndKey(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(strictYAML, "{{ .Scaffold.name }}"), sdk.WithStrictPresetKeys())
	require.NoError(t, err)

	errs := tmpl.CheckPresets(context.Background())
	require.Len(t, errs, 2)

	for i, key := range []string{"Project", "nme"} {
		assert.Equal(t, "typo", errs[i].Preset)
		var kerr *sdk.UnknownPresetKeyError
		require.True(t, errors.As(errs[i], &kerr))
		assert.Equal(t, key, kerr.Key)
	}
	assert.EqualError(t, errs[1], `preset "typo": unknown key "nme": no question has this name`)
}

func TestCheckPresets_UnknownKeysIgnoredByDefault(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(strictYAML, "{{ .Scaffold.name }}"))
	require.NoError(t, err)

	assert.Empty(t, tmpl.CheckPresets(context.Background()))
}

func TestCheckPresets_StrictKeysStillRenderThePreset(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: name
    prompt: {message: Name}
presets:
  typo: {nme: ok}
`, "{{ .Scaffold.missing }}"), sdk.WithStrictPresetKeys())
	require.NoError(t, err)

	errs := tmpl.CheckPresets(context.Background())
	require.Len(t, errs, 2)
	assert.ErrorContains(t, errs[0], `unknown key "nme"`)
	assert.ErrorContains(t, errs[1], "<no value>")
}

func TestCheckPresets_StrictKeysAcceptProjectInProjectMode(t *testing.T) {
	tmpl, err := sdk.Load(fstest.MapFS{
		"scaffold.yaml": {Data: []byte(`
questions:
  - name: color
    prompt: {message: Color}
presets:
  named: {Project: mine, color: red}
`)},
		"{{ .Project }}/a.txt": {Data: []byte("{{ .Scaffold.color }}")},
	}, sdk.WithStrictPresetKeys())
	require.NoError(t, err)

	assert.Empty(t, tmpl.CheckPresets(context.Background()))
}

func TestCheckPresets_StrictKeysTrip(t *testing.T) {
	assert.Empty(t, loadTrip(t, sdk.WithStrictPresetKeys()).CheckPresets(context.Background()))
}
