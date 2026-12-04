package sdk_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bradleyjkemp/cupaloy/v2"
	"github.com/hay-kot/scaffold/app/core/fsast"
	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/require"
)

// snapshotFixtures are the templates whose schema and preset renders are
// snapshotted. The trip presets and the .examples presets render the same
// files as `scaffold new --no-prompt --preset`, except that list answers are
// []string here, as huh produces them.
var snapshotFixtures = []string{
	"testdata/trip",
	"../.examples/cli",
	"../.examples/each",
	"../.examples/hooks",
	"../.examples/nested",
	"../.examples/prompts",
	"../.examples/role",
	"../.examples/types",
}

func TestSnapshot_Schema(t *testing.T) {
	for _, dir := range snapshotFixtures {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			tmpl, err := sdk.Load(os.DirFS(dir))
			require.NoError(t, err)

			out, err := json.MarshalIndent(tmpl.Schema(), "", "  ")
			require.NoError(t, err)

			cupaloy.SnapshotT(t, string(out))
		})
	}
}

func TestSnapshot_RenderPresets(t *testing.T) {
	for _, dir := range snapshotFixtures {
		tmpl, err := sdk.Load(os.DirFS(dir))
		require.NoError(t, err)

		schema := tmpl.Schema()
		for _, name := range sortedPresetNames(schema) {
			t.Run(filepath.Base(dir)+"/"+name, func(t *testing.T) {
				answers := schema.Presets[name]
				if schema.NeedsName {
					answers["Project"] = "demo-proj"
				}

				result, err := tmpl.Render(context.Background(), answers)
				require.NoError(t, err)

				ast, err := fsast.New(result.FS())
				require.NoError(t, err)

				cupaloy.SnapshotT(t, ast.String(), result.Post)
			})
		}
	}
}

func sortedPresetNames(s sdk.Schema) []string {
	names := make([]string, 0, len(s.Presets))
	for name := range s.Presets {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
