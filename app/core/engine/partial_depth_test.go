package engine

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPartial_RecursionReturnsError(t *testing.T) {
	tests := []struct {
		name     string
		partials fstest.MapFS
		entry    string
	}{
		{
			name:     "self",
			partials: fstest.MapFS{"loop.tmpl": {Data: []byte(`{{ partial "loop" . }}`)}},
			entry:    "loop",
		},
		{
			name: "mutual",
			partials: fstest.MapFS{
				"a.tmpl": {Data: []byte(`a{{ partial "b" . }}`)},
				"b.tmpl": {Data: []byte(`b{{ partial "a" . }}`)},
			},
			entry: "a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := New()
			require.NoError(t, e.RegisterPartialsFS(tt.partials, "."))

			_, err := e.TmplString(`{{ partial "`+tt.entry+`" . }}`, Vars{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "nest more than 64 deep")
			assert.Less(t, strings.Count(err.Error(), "error calling partial"), 3,
				"the depth error should not be wrapped once per level")
		})
	}
}

func TestPartial_NestingWithinLimit(t *testing.T) {
	partials := fstest.MapFS{}
	for i := range maxPartialDepth - 1 {
		partials[partialName(i)+".tmpl"] = &fstest.MapFile{Data: []byte(`{{ partial "` + partialName(i+1) + `" . }}`)}
	}
	partials[partialName(maxPartialDepth-1)+".tmpl"] = &fstest.MapFile{Data: []byte(`{{ .Name }}`)}

	e := New()
	require.NoError(t, e.RegisterPartialsFS(partials, "."))

	out, err := e.TmplString(`{{ partial "p0" . }}`, Vars{"Name": "deep"})
	require.NoError(t, err)
	assert.Equal(t, "deep", out)
}

func TestPartial_ConcurrentDepthsAreSeparate(t *testing.T) {
	e := New()
	require.NoError(t, e.RegisterPartialsFS(fstest.MapFS{
		"outer.tmpl": {Data: []byte(`[{{ partial "inner" . }}]`)},
		"inner.tmpl": {Data: []byte(`{{ .Name }}`)},
	}, "."))

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 50 {
				out, err := e.TmplString(`{{ partial "outer" . }}`, Vars{"Name": "x"})
				assert.NoError(t, err)
				assert.Equal(t, "[x]", out)
			}
		})
	}
	wg.Wait()
}

func partialName(i int) string {
	return "p" + strconv.Itoa(i)
}
