package sdk_test

import (
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
	"text/template"

	"github.com/hay-kot/scaffold/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tripFS() fstest.MapFS {
	return dirToMapFS("testdata/trip")
}

// dirToMapFS copies a fixture into memory, so tests run against the same
// fs.FS type a database-backed caller would use.
func dirToMapFS(dir string) fstest.MapFS {
	out := fstest.MapFS{}
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, path)
		out[path] = &fstest.MapFile{Data: data, Mode: 0o644}
		return err
	})
	if err != nil {
		panic(err)
	}
	return out
}

// templateFS builds a minimal template from a scaffold.yaml and a body for
// templates/out.md.
func templateFS(scaffoldYAML, body string) fstest.MapFS {
	return fstest.MapFS{
		"scaffold.yaml":    {Data: []byte(scaffoldYAML)},
		"templates/out.md": {Data: []byte(body)},
	}
}

func TestLoad(t *testing.T) {
	tmpl, err := sdk.Load(tripFS())
	require.NoError(t, err)
	assert.NotNil(t, tmpl)
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name    string
		fsys    fstest.MapFS
		wantErr []string
	}{
		{
			name:    "no scaffold file",
			fsys:    fstest.MapFS{"templates/out.md": {Data: []byte("x")}},
			wantErr: []string{"scaffold.{yml,yaml} does not exist"},
		},
		{
			name:    "no root directory",
			fsys:    fstest.MapFS{"scaffold.yaml": {Data: []byte("questions: []")}},
			wantErr: []string{"templates directory does not exist"},
		},
		{
			name: "every question problem is reported",
			fsys: templateFS(`
questions:
  - name: a
    prompt: {description: "no message"}
  - name: b
    prompt: {message: B}
  - name: b
    prompt: {message: B again}
  - name: c
    prompt: {message: C}
    validate: {match: {regex: "(", message: bad}}
  - name: d
    when: '{{ if }}'
    prompt: {message: D}
  - name: e
    prompt: {message: E, options: []}
  - prompt: {message: no name}
computed:
  broken: '{{ .Scaffold.a | nosuchfunc }}'
`, "x"),
			wantErr: []string{
				`question "a": unknown prompt type`,
				`question "b": name is used more than once`,
				`question "c": validate.match.regex`,
				`question "d": when:`,
				`question "e": options is empty`,
				`question with message "no name": name is empty`,
				`computed "broken"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := sdk.Load(tt.fsys)
			require.Error(t, err)
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestLoad_HostAccessFuncs(t *testing.T) {
	fsys := templateFS(`
questions:
  - name: a
    prompt: {message: A}
computed:
  home: '{{ env "HOME" }}'
`, "x")

	_, err := sdk.Load(fsys)
	require.ErrorContains(t, err, `function "env" not defined`)

	_, err = sdk.Load(fsys, sdk.WithUnsafeFuncs())
	require.NoError(t, err)
}

func TestLoad_WithFuncs(t *testing.T) {
	fsys := templateFS(`
questions:
  - name: a
    prompt: {message: A}
computed:
  greeting: '{{ shout .Scaffold.a }}'
`, "x")

	_, err := sdk.Load(fsys)
	require.ErrorContains(t, err, `function "shout" not defined`)

	_, err = sdk.Load(fsys, sdk.WithFuncs(template.FuncMap{"shout": func(s string) string { return s + "!" }}))
	require.NoError(t, err)
}
