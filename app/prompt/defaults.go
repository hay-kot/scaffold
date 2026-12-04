package prompt

func parseDefaultString(value ...any) string {
	for _, val := range value {
		if str, ok := val.(string); ok {
			return str
		}
	}

	return ""
}

// parseDefaultStrings returns the first value that holds strings. A
// scaffold.yaml default decodes as []any; a --default flag parses as []string.
func parseDefaultStrings(value ...any) []string {
	for _, val := range value {
		out := make([]string, 0)
		switch arr := val.(type) {
		case []string:
			out = append(out, arr...)
		case []any:
			for _, v := range arr {
				if str, ok := v.(string); ok {
					out = append(out, str)
				}
			}
		}

		if len(out) > 0 {
			return out
		}
	}

	return nil
}

func parseDefaultBool(value ...any) bool {
	for _, val := range value {
		if b, ok := val.(bool); ok {
			return b
		}
	}

	return false
}
