package apperrors

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// TemplateError represents an error that occurred during template processing
type TemplateError struct {
	FilePath     string
	LineNumber   int
	ColumnNumber int
	Original     error
	Context      []string // Lines of code around the error
	Delimiters   DelimiterInfo
}

type DelimiterInfo struct {
	Left  string
	Right string
}

func (e *TemplateError) Error() string {
	var b strings.Builder
	b.WriteString(e.Original.Error())
	if e.FilePath != "" {
		fmt.Fprintf(&b, " in %s", e.FilePath)
		if e.LineNumber > 0 {
			fmt.Fprintf(&b, ":%d", e.LineNumber)
			if e.ColumnNumber > 0 {
				fmt.Fprintf(&b, ":%d", e.ColumnNumber)
			}
		}
	}
	return b.String()
}

func (e *TemplateError) Unwrap() error {
	return e.Original
}

// CleanMessage returns the original error message without the text/template
// location prefix, reworded to read better.
func (e *TemplateError) CleanMessage() string {
	errMsg := e.Original.Error()

	// Remove the "template: scaffold:123:" prefix if present
	if strings.HasPrefix(errMsg, "template:") {
		parts := strings.SplitN(errMsg, ": ", 3)
		if len(parts) >= 3 {
			// The actual error message is usually the last part
			errMsg = parts[len(parts)-1]
		} else if len(parts) == 2 {
			errMsg = parts[1]
		}
	}

	// Clean up common template error messages to be more readable
	replacements := map[string]string{
		"function \"":     "function '",
		"\" not defined":  "' is not defined",
		"unexpected ":     "unexpected token ",
		"unclosed action": "unclosed template action (missing closing delimiter)",
		"bad character":   "invalid character",
		"expected":        "expected",
	}

	for old, new := range replacements {
		errMsg = strings.ReplaceAll(errMsg, old, new)
	}

	return errMsg
}

// WrapTemplateError wraps an error with template-specific context
func WrapTemplateError(err error, filePath string) *TemplateError {
	if err == nil {
		return nil
	}

	// If it's already a TemplateError, just update the file path if needed
	var te *TemplateError
	if errors.As(err, &te) {
		if filePath != "" && te.FilePath == "" {
			te.FilePath = filePath
		}
		return te
	}

	te = &TemplateError{
		FilePath: filePath,
		Original: err,
	}

	// Try to extract line and column numbers from the error message
	te.extractLocationFromError()

	return te
}

// extractLocationFromError attempts to extract line and column numbers from the error message
func (e *TemplateError) extractLocationFromError() {
	errMsg := e.Original.Error()

	// Look for patterns like "template:name:123:45" or "template:name:123"
	// Common in Go template errors
	if strings.Contains(errMsg, "template:") {
		parts := strings.Split(errMsg, ":")
		for i := 1; i < len(parts)-1; i++ {
			part := strings.TrimSpace(parts[i])
			if lineNum, err := strconv.Atoi(part); err == nil && lineNum > 0 {
				e.LineNumber = lineNum
				// Try to get column number from the next part
				if i+1 < len(parts)-1 {
					nextPart := strings.TrimSpace(parts[i+1])
					if colNum, err := strconv.Atoi(nextPart); err == nil && colNum > 0 {
						e.ColumnNumber = colNum
					}
				}
				break
			}
		}
	}
}

// WithContext adds code context lines to the error
func (e *TemplateError) WithContext(lines []string) *TemplateError {
	e.Context = lines
	return e
}

// WithDelimiters adds delimiter information to the error
func (e *TemplateError) WithDelimiters(left, right string) *TemplateError {
	e.Delimiters = DelimiterInfo{
		Left:  left,
		Right: right,
	}
	return e
}
