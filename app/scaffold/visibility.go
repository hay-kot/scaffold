package scaffold

import (
	"strconv"

	"github.com/hay-kot/scaffold/app/core/engine"
)

// GroupVisible reports whether a question group is shown for the given
// answers. Only the first question's `when` counts. A `when` that fails to
// render, or renders to something other than a bool, hides the group.
func GroupVisible(eng *engine.Engine, group []Question, vars engine.Vars) bool {
	if len(group) == 0 || group[0].When == "" {
		return true
	}

	result, err := eng.TmplString(group[0].When, vars)
	if err != nil {
		return false
	}

	visible, _ := strconv.ParseBool(result)
	return visible
}

// VisibleGroups runs GroupVisible for each group and returns the results in
// the same order.
func VisibleGroups(eng *engine.Engine, groups [][]Question, vars engine.Vars) []bool {
	out := make([]bool, len(groups))
	for i, group := range groups {
		out[i] = GroupVisible(eng, group, vars)
	}
	return out
}
