package scaffold

import (
	"testing"

	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/stretchr/testify/assert"
)

func TestGroupVisible(t *testing.T) {
	eng := engine.New()

	tests := []struct {
		name  string
		group []Question
		vars  engine.Vars
		want  bool
	}{
		{name: "empty group", group: nil, want: true},
		{name: "no when", group: []Question{{Name: "a"}}, want: true},
		{
			name:  "when true",
			group: []Question{{Name: "a", When: `{{ has "Backpacking" .activities }}`}},
			vars:  engine.Vars{"activities": []string{"Backpacking"}},
			want:  true,
		},
		{
			name:  "when false",
			group: []Question{{Name: "a", When: `{{ has "Backpacking" .activities }}`}},
			vars:  engine.Vars{"activities": []string{"Swimming"}},
			want:  false,
		},
		{
			name:  "only the first question's when counts",
			group: []Question{{Name: "a"}, {Name: "b", When: "false"}},
			want:  true,
		},
		{
			name:  "not a bool hides",
			group: []Question{{Name: "a", When: "{{ .name }}"}},
			vars:  engine.Vars{"name": "yes"},
			want:  false,
		},
		{
			name:  "render error hides",
			group: []Question{{Name: "a", When: "{{ nope }}"}},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, GroupVisible(eng, tt.group, tt.vars))
		})
	}
}

func TestVisibleGroups(t *testing.T) {
	groups := [][]Question{
		{{Name: "a"}},
		{{Name: "b", When: "{{ .show }}"}},
	}

	got := VisibleGroups(engine.New(), groups, engine.Vars{"show": false})
	assert.Equal(t, []bool{true, false}, got)
}
