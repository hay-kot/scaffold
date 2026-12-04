package commands

import (
	"testing"
	"testing/fstest"

	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/core/rwfs"
	"github.com/hay-kot/scaffold/app/scaffold"
	"github.com/hay-kot/scaffold/app/scaffold/scaffoldrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingHookWFS struct {
	*rwfs.MemoryWFS
	ran map[string]string
}

func (r *recordingHookWFS) RunHook(name string, data []byte, _ []string) error {
	r.ran[name] = string(data)
	return nil
}

func hookController() *Controller {
	rc := scaffoldrc.Default()
	rc.Settings.RunHooks = scaffoldrc.RunHooksAlways
	return &Controller{engine: engine.New(), rc: rc}
}

func TestRunHook(t *testing.T) {
	scaffoldFS := fstest.MapFS{
		"hooks/post_scaffold.sh": {Data: []byte("echo {{ .Project }}")},
	}
	vars := map[string]any{"Project": "demo"}

	t.Run("runs on a HookRunner", func(t *testing.T) {
		wfs := &recordingHookWFS{MemoryWFS: rwfs.NewMemoryWFS(), ran: map[string]string{}}

		err := hookController().runHook(scaffoldFS, wfs, scaffold.PostScaffoldScripts, vars, true)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{scaffold.PostScaffoldScripts: "echo demo"}, wfs.ran)
	})

	t.Run("skips a plain WriteFS", func(t *testing.T) {
		err := hookController().runHook(scaffoldFS, rwfs.NewMemoryWFS(), scaffold.PostScaffoldScripts, vars, true)
		require.NoError(t, err)
	})
}
