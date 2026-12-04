package prompt

import (
	"testing"

	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/scaffold"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The CLI's --default flag goes through argparse, which gives []string for
// "tags:[]string=a,b", while scaffold.yaml defaults decode as []any.
func TestToAskable_StringSliceDefault(t *testing.T) {
	msg := "Pick"
	options := []string{"a", "b", "c"}

	tests := []struct {
		name   string
		prompt scaffold.AnyPrompt
		def    any
		want   []string
	}{
		{"multiselect cli default", scaffold.AnyPrompt{Message: &msg, Options: &options, Multi: true}, []string{"a", "c"}, []string{"a", "c"}},
		{"multiselect yaml default", scaffold.AnyPrompt{Message: &msg, Options: &options, Multi: true, Default: []any{"b"}}, nil, []string{"b"}},
		{"multiselect cli beats yaml", scaffold.AnyPrompt{Message: &msg, Options: &options, Multi: true, Default: []any{"b"}}, []string{"c"}, []string{"c"}},
		{"loop cli default", scaffold.AnyPrompt{Message: &msg, Loop: true}, []string{"x", "y"}, []string{"x", "y"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := scaffold.Question{Name: "tags", Prompt: tc.prompt}
			vars := engine.Vars{}

			askable, err := ToAskable(q, tc.def)
			require.NoError(t, err)
			require.NoError(t, askable.Hook(vars))
			assert.Equal(t, tc.want, vars["tags"])
		})
	}
}
