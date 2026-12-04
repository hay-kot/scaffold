// Package prompt asks a scaffold's questions in the terminal with huh.
package prompt

import (
	"fmt"
	"io"
	"maps"

	"charm.land/huh/v2"
	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/scaffold"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// AskQuestions prompts for the project's questions and writes a summary of the
// answers to summary. It sets p.Name from the answers.
func AskQuestions(p *scaffold.Project, def map[string]any, e *engine.Engine, theme huh.Theme, summary io.Writer) (map[string]any, error) {
	projectMode := p.ProjectMode()

	if projectMode {
		name, ok := def["Project"]

		switch ok {
		case false:
			pre := []scaffold.Question{scaffold.ProjectNameQuestion()}
			p.Conf.Questions = append(pre, p.Conf.Questions...)
		case true:
			nameStr, ok := name.(string)
			if !ok {
				return nil, fmt.Errorf("Project name must be a string") //nolint:staticcheck // "Project" is the variable name users type, keep it capitalized
			}

			p.Name = nameStr
		}
	}

	vars := maps.Clone(def)

	qgroups := scaffold.QuestionGroupBy(p.Conf.Questions)
	askables := []*Askable{}
	patchvars := func() error {
		for _, askable := range askables {
			err := askable.Hook(vars)
			if err != nil {
				return err
			}
		}

		return nil
	}

	var form *huh.Form
	formgroups := []*huh.Group{}

	for _, qgroup := range qgroups {
		fields := []huh.Field{}

		for _, q := range qgroup {
			question, err := ToAskable(q, vars[q.Name])
			if err != nil {
				return nil, err
			}
			fields = append(fields, question.Field)
			askables = append(askables, question)
		}

		group := huh.NewGroup(fields...)

		if qgroup[0].When != "" {
			group.WithHideFunc(func() bool {
				if form == nil {
					return false
				}

				_ = patchvars()

				return !scaffold.GroupVisible(e, qgroup, vars)
			})
		}

		formgroups = append(formgroups, group)
	}

	form = huh.NewForm(formgroups...).WithTheme(theme)

	err := form.Run()
	if err != nil {
		return nil, err
	}

	err = patchvars()
	if err != nil {
		return nil, err
	}

	if projectMode {
		p.Name = vars["Project"].(string)
	} else {
		p.Name = scaffold.TemplateDirName
		vars["Project"] = scaffold.TemplateDirName
	}

	if log.Logger.GetLevel() == zerolog.DebugLevel {
		for k, v := range vars {
			log.Debug().
				Str("key", k).
				Type("type", v).
				Interface("value", v).
				Msg("question")
		}
	}

	for _, askable := range askables {
		_, _ = fmt.Fprint(summary, askable.String())
	}

	_, _ = fmt.Fprint(summary, "\n")

	return vars, nil
}
