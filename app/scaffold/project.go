// Package scaffold provides a simple way to scaffold a project from a template
package scaffold

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/hay-kot/scaffold/app/core/rwfs"
)

const (
	HooksDir            = "hooks"
	PostScaffoldScripts = "post_scaffold"
	TemplateDirName     = "templates"
)

var projectNames = [...]string{
	"{{ .Project }}",
	"{{ .ProjectSlug }}",
	"{{ .ProjectSnake }}",
	"{{ .ProjectKebab }}",
	"{{ .ProjectCamel }}",
	"{{ .ProjectPascal }}",
}

var templateNames = [...]string{
	TemplateDirName,
}

// Project structure hold the project templates file system and configuration for
// rendering the project.
type Project struct {
	RootFS       rwfs.ReadFS
	NameTemplate string
	Name         string
	Conf         *ProjectScaffoldFile
	Options      Options
}

func readFirst(fsys fs.FS, names ...string) (fs.File, error) {
	for _, name := range names {
		file, err := fsys.Open(name)
		if err == nil {
			return file, nil
		}
	}

	return nil, fmt.Errorf("file not found")
}

func LoadProject(fileSys fs.FS, opts Options) (*Project, error) {
	p := &Project{
		RootFS:  fileSys,
		Options: opts,
	}

	var err error

	scaffoldFile, err := readFirst(p.RootFS, "scaffold.yaml", "scaffold.yml")
	if err != nil {
		return nil, fmt.Errorf("scaffold.{yml,yaml} does not exist")
	}

	p.NameTemplate, err = RootDir(p.RootFS)
	if err != nil {
		return nil, err
	}

	scaffold, err := ReadScaffoldFile(scaffoldFile)
	if err != nil {
		return nil, err
	}

	p.Conf = scaffold

	return p, nil
}

// RootDir returns the name of the scaffold's root template directory: either
// "templates" or one of the "{{ .Project }}" name variants. It returns an error
// when none exist, or when more than one exists, because only one of them can
// be rendered and the others would be silently ignored.
func RootDir(fsys fs.FS) (string, error) {
	var found []string
	for _, dir := range append(projectNames[:], templateNames[:]...) {
		info, err := fs.Stat(fsys, dir)
		if err == nil && info.IsDir() {
			found = append(found, dir)
		}
	}

	switch len(found) {
	case 0:
		return "", fmt.Errorf("{{ .Project }} or templates directory does not exist")
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("scaffold must have exactly one root directory, found %d: %s", len(found), strings.Join(quoteAll(found), ", "))
	}
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strconv.Quote(s)
	}
	return out
}

// ProjectMode reports whether the scaffold renders a "{{ .Project }}" style
// root directory, which needs a project name to render.
func (p *Project) ProjectMode() bool {
	return p.NameTemplate != TemplateDirName
}

// ProjectNameQuestion is the question asked for the project name in project
// mode when no name was given up front.
func ProjectNameQuestion() Question {
	msg := "Project Name"
	desc := "The name your project will be generated with"

	return Question{
		Name:  "Project",
		Group: "default",
		Prompt: AnyPrompt{
			Message:     &msg,
			Description: &desc,
		},
		Required: true,
	}
}
