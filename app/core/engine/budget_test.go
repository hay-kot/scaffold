package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errBudget = errors.New("budget spent")

func countingCheck(limit int) (func() error, *int) {
	steps := 0
	return func() error {
		steps++
		if steps > limit {
			return errBudget
		}
		return nil
	}, &steps
}

func TestWithStepCheck_StopsNestedRangesInsideOneExecution(t *testing.T) {
	check, steps := countingCheck(1000)
	e := New(WithStepCheck(check))

	_, err := e.TmplString(`{{ range 100000 }}{{ range 100000 }}{{ end }}{{ end }}`, nil)
	require.ErrorIs(t, err, errBudget)
	assert.Equal(t, 1001, *steps)
}

func TestWithStepCheck_CountsTemplateRootsAndIterations(t *testing.T) {
	check, steps := countingCheck(1 << 30)
	e := New(WithStepCheck(check))
	require.NoError(t, e.RegisterPartial("item", `{{ range 2 }}-{{ end }}`))

	out, err := e.TmplString(`{{ range 3 }}{{ partial "item" . }}{{ end }}{{ if true }}{{ range 1 }}x{{ end }}{{ end }}`, nil)
	require.NoError(t, err)
	assert.Equal(t, "------x", out)
	// root 1 + outer range 3 + 3 partial roots + 6 partial iterations + 1 range in if
	assert.Equal(t, 14, *steps)
}

func TestWithStepCheck_StopsRecursiveDefinedTemplates(t *testing.T) {
	check, _ := countingCheck(10_000)
	e := New(WithStepCheck(check))

	// Each level calls the next twice, so without a step check this runs
	// 2^100000 times before text/template's depth limit could matter.
	tmpl := `{{ define "t" }}{{ if lt . 100000 }}{{ template "t" (add . 1) }}{{ template "t" (add . 1) }}{{ end }}{{ end }}{{ template "t" 0 }}`
	_, err := e.TmplString(tmpl, nil)
	require.Error(t, err)
}

func TestWithStepCheck_DoesNotChangeOutput(t *testing.T) {
	tmpl := "a\n{{- range $i, $v := list 1 2 }}\n  {{ $i }}={{ $v }}{{ else }}none{{ end }}\n{{ with 1 }}{{ range list }}x{{ else }}empty{{ end }}{{ end }}"

	plain, err := New().TmplString(tmpl, nil)
	require.NoError(t, err)

	check, _ := countingCheck(1 << 30)
	checked, err := New(WithStepCheck(check)).TmplString(tmpl, nil)
	require.NoError(t, err)
	assert.Equal(t, plain, checked)
}

func TestWithOutputLimit(t *testing.T) {
	e := New(WithOutputLimit(10))

	out, err := e.TmplString(`{{ "12345" }}`, nil)
	require.NoError(t, err)
	assert.Equal(t, "12345", out)

	// The cap is shared by every execution on the engine.
	_, err = e.TmplString(`{{ range 10 }}x{{ end }}`, nil)
	require.ErrorIs(t, err, ErrOutputLimit)
}

func TestWithOutputLimit_ZeroMeansNoCap(t *testing.T) {
	out, err := New(WithOutputLimit(0)).TmplString(`{{ range 1000 }}x{{ end }}`, nil)
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("x", 1000), out)
}
