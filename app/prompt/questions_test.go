package prompt

import (
	"testing"

	"github.com/hay-kot/scaffold/app/scaffold"
	"github.com/stretchr/testify/require"
)

func TestToAskable_UnknownPromptType(t *testing.T) {
	a, err := ToAskable(scaffold.Question{Name: "nomsg"}, nil)
	require.ErrorContains(t, err, `question "nomsg": unknown prompt type`)
	require.Nil(t, a)
}
