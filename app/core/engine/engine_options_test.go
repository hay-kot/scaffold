package engine

import (
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_KeepsHostAccessByDefault(t *testing.T) {
	t.Setenv("SCAFFOLD_ENGINE_TEST", "yes")

	out, err := New().TmplString(`{{ env "SCAFFOLD_ENGINE_TEST" }}`, nil)
	require.NoError(t, err)
	assert.Equal(t, "yes", out)
}

func TestWithoutHostAccess(t *testing.T) {
	e := New(WithoutHostAccess())

	for _, name := range HostAccessFuncs {
		_, err := e.TmplString("{{ "+name+` "x" }}`, nil)
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "not defined", name)
	}

	out, err := e.TmplString(`{{ "a-b" | upper }}`, nil)
	require.NoError(t, err)
	assert.Equal(t, "A-B", out)
}

func TestWithFuncs(t *testing.T) {
	e := New(
		WithFuncs(template.FuncMap{"shout": func(s string) string { return strings.ToUpper(s) + "!" }}),
		WithFuncs(template.FuncMap{"upper": func(string) string { return "replaced" }}),
	)

	out, err := e.TmplString(`{{ shout "hi" }} {{ upper "x" }}`, nil)
	require.NoError(t, err)
	assert.Equal(t, "HI! replaced", out)
}
