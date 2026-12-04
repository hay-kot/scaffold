package sdk_test

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const nestedLoops = `{{ range 100000 }}{{ range 100000 }}{{ end }}{{ end }}`

func loadBody(t *testing.T, body string, opts ...sdk.Option) *sdk.Template {
	t.Helper()
	tmpl, err := sdk.Load(templateFS("questions: []\npresets:\n  default: {}\n", body), opts...)
	require.NoError(t, err)
	return tmpl
}

func TestRender_MaxStepsStopsNestedLoopsInOneFile(t *testing.T) {
	tmpl := loadBody(t, nestedLoops, sdk.WithLimits(sdk.Limits{MaxSteps: 10_000}))

	_, err := tmpl.Render(context.Background(), nil)
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)
	assert.ErrorContains(t, err, "more than 10000 template steps")

	errs := tmpl.CheckPresets(context.Background())
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], sdk.ErrLimitExceeded)
}

func TestRender_MaxStepsAllowsSmallTemplates(t *testing.T) {
	tmpl := loadTrip(t, sdk.WithLimits(sdk.Limits{MaxSteps: 10_000, MaxOutputBytes: 1 << 20}))

	for name, preset := range tmpl.Schema().Presets {
		_, err := tmpl.Render(context.Background(), preset)
		require.NoError(t, err, name)
	}
}

func TestRender_MaxOutputBytes(t *testing.T) {
	tmpl := loadBody(t, `{{ range 1000 }}0123456789{{ end }}`, sdk.WithLimits(sdk.Limits{MaxOutputBytes: 5000}))

	_, err := tmpl.Render(context.Background(), nil)
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)
	assert.ErrorContains(t, err, "more than 5000 bytes")
}

func TestRender_MaxOutputBytesCountsEveryFile(t *testing.T) {
	fsys := templateFS("questions: []\n", "{{ range 60 }}x{{ end }}")
	fsys["templates/second.md"] = &fstest.MapFile{Data: []byte("{{ range 60 }}y{{ end }}")}
	tmpl, err := sdk.Load(fsys, sdk.WithLimits(sdk.Limits{MaxOutputBytes: 100}))
	require.NoError(t, err)

	_, err = tmpl.Render(context.Background(), nil)
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)
}

func TestRender_TimeoutStopsLoopInOneFile(t *testing.T) {
	tmpl := loadBody(t, nestedLoops, sdk.WithLimits(sdk.Limits{Timeout: 50 * time.Millisecond}))

	start := time.Now()
	_, err := tmpl.Render(context.Background(), nil)
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)
	assert.ErrorContains(t, err, "took longer than 50ms")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestRender_ContextStopsLoopInOneFile(t *testing.T) {
	tmpl := loadBody(t, nestedLoops)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := tmpl.Render(ctx, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, sdk.ErrLimitExceeded)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestRender_MaxStepsBoundsComputedValues(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions: []
computed:
  slow: "`+nestedLoops+`"
`, "{{ .Computed.slow }}"), sdk.WithLimits(sdk.Limits{MaxSteps: 1000}))
	require.NoError(t, err)

	_, err = tmpl.Render(context.Background(), nil)
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)
}

func TestRender_LimitsApplyPerRender(t *testing.T) {
	tmpl := loadBody(t, `{{ range 50 }}x{{ end }}`, sdk.WithLimits(sdk.Limits{MaxSteps: 100, MaxOutputBytes: 80}))

	for range 3 {
		_, err := tmpl.Render(context.Background(), nil)
		require.NoError(t, err)
	}
}

func TestResolve_LimitInWhenIsAnError(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: a
    prompt: {message: A}
  - name: b
    when: "{{ range 100000 }}{{ end }}true"
    prompt: {message: B}
    validate: {required: true}
`, "x"), sdk.WithLimits(sdk.Limits{MaxSteps: 1000}))
	require.NoError(t, err)

	_, err = tmpl.Resolve(map[string]any{"a": "x"})
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)

	_, err = tmpl.Render(context.Background(), map[string]any{"a": "x"})
	require.ErrorIs(t, err, sdk.ErrLimitExceeded)
}

func TestResolve_WithoutLimitsHasNoBound(t *testing.T) {
	tmpl, err := sdk.Load(templateFS(`
questions:
  - name: b
    when: "{{ range 20000 }}{{ end }}true"
    prompt: {message: B}
`, "x"))
	require.NoError(t, err)

	res, err := tmpl.Resolve(nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"b"}, res.Visible)
}
