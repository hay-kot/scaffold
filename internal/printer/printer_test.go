package printer

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/hay-kot/scaffold/app/core/apperrors"
	"github.com/stretchr/testify/assert"
)

func TestFatalError_TemplateError(t *testing.T) {
	terr := apperrors.WrapTemplateError(
		errors.New(`template: scaffold:2:5: function "nope" not defined`),
		"templates/main.go",
	).WithContext([]string{"a", "{{ nope }}", "c"})

	var buf bytes.Buffer
	New(&buf).FatalError(terr)

	out := buf.String()
	assert.Contains(t, out, "Template Error")
	assert.Contains(t, out, "function 'nope' is not defined")
	assert.Contains(t, out, "main.go:2")
	assert.NotContains(t, out, "fatal:")
}

func TestFatalError_WrappedTemplateErrorIsPlain(t *testing.T) {
	terr := apperrors.WrapTemplateError(errors.New("boom"), "x.tmpl")

	var buf bytes.Buffer
	New(&buf).FatalError(fmt.Errorf("render: %w", terr))

	assert.Contains(t, buf.String(), "fatal: ")
}
