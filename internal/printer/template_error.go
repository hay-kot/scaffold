package printer

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/hay-kot/scaffold/app/core/apperrors"
	"github.com/hay-kot/scaffold/internal/styles"
)

func templateErrorOutput(e *apperrors.TemplateError) string {
	var b strings.Builder

	// Error header
	errorHeaderStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(styles.ColorError)).
		Bold(true)

	b.WriteString(errorHeaderStyle.Render(fmt.Sprintf("%s Template Error", styles.Cross)))
	b.WriteString("\n")

	// Create the error box with left border only
	boxStyle := lipgloss.NewStyle().
		BorderLeft(true).
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("243")).
		PaddingLeft(2)

	var boxContent strings.Builder

	// Error message
	errorMsgStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("255")).
		Bold(true)
	boxContent.WriteString(errorMsgStyle.Render(e.CleanMessage()))
	boxContent.WriteString("\n")

	// File location
	if e.FilePath != "" {
		fileStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("69"))
		location := filepath.Base(e.FilePath)
		if e.LineNumber > 0 {
			location = fmt.Sprintf("%s:%d", location, e.LineNumber)
		}

		boxContent.WriteString(fileStyle.Render(location))

		// Show relative path if different from basename
		if e.FilePath != filepath.Base(e.FilePath) {
			pathStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
			boxContent.WriteString(pathStyle.Render(fmt.Sprintf(" (%s)", e.FilePath)))
		}

		// Code context if available
		if len(e.Context) > 0 && e.LineNumber > 0 {
			boxContent.WriteString("\n")

			lineNumStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
			errorLineStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color(styles.ColorError)).
				Bold(true)
			codeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

			// Calculate starting line number based on context
			startLine := e.LineNumber
			if len(e.Context) == 3 {
				// We have before, current, after
				startLine = e.LineNumber - 1
			} else if len(e.Context) == 2 && e.LineNumber > 1 {
				// We have before and current (no after line)
				startLine = e.LineNumber - 1
			}
			// else we only have the error line or error line + after

			for i, line := range e.Context {
				lineNum := startLine + i
				isErrorLine := lineNum == e.LineNumber

				if isErrorLine {
					// Error line with arrow
					boxContent.WriteString(errorLineStyle.Render(fmt.Sprintf("→ %3d │ ", lineNum)))
					boxContent.WriteString(errorLineStyle.Render(line))
				} else {
					// Context line
					boxContent.WriteString(lineNumStyle.Render(fmt.Sprintf("  %3d │ ", lineNum)))
					boxContent.WriteString(codeStyle.Render(line))
				}

				if i < len(e.Context)-1 {
					boxContent.WriteString("\n")
				}
			}
		}

		// Show delimiters if available
		if e.Delimiters.Left != "" && e.Delimiters.Right != "" {
			boxContent.WriteString("\n\n")
			delimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
			boxContent.WriteString(delimStyle.Render(fmt.Sprintf("delimiters: %s ... %s", e.Delimiters.Left, e.Delimiters.Right)))
		}
	}

	b.WriteString(boxStyle.Render(boxContent.String()))
	b.WriteString("\n\n")

	return b.String()
}
