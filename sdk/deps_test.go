package sdk_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// forbiddenDeps keeps sdk free of the terminal UI, the CLI framework, git and
// process execution. Programs that embed scaffold render untrusted templates
// on a server and must not pull those in.
var forbiddenDeps = []string{
	"charm.land/",
	"github.com/charmbracelet/",
	"github.com/urfave/cli",
	"github.com/go-git/",
	"github.com/rs/zerolog",
	"github.com/hay-kot/scaffold/internal/styles",
	"github.com/hay-kot/scaffold/internal/huhext",
	"github.com/hay-kot/scaffold/internal/printer",
	"github.com/hay-kot/scaffold/app/prompt",
	"github.com/hay-kot/scaffold/app/commands",
	"os/exec",
}

func TestDependencies(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}

	out, err := exec.Command(gobin, "list", "-deps", ".").Output()
	require.NoError(t, err)

	for _, dep := range strings.Fields(string(out)) {
		for _, bad := range forbiddenDeps {
			if dep == strings.TrimSuffix(bad, "/") || strings.HasPrefix(dep, bad) {
				t.Errorf("sdk depends on %s (matches %q)", dep, bad)
			}
		}
	}
}
