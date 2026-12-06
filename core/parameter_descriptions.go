package core

import (
	"strconv"
	"strings"
)

// ParameterEditorLine formats a rule with its optional description.
func ParameterEditorLine(entry, description string) string {
	// Quote entries whose contents would be read as the description delimiter.
	if _, _, split := splitParameterDescription(entry); split || strings.HasPrefix(entry, "\"") {
		entry = strconv.Quote(entry)
	}
	if description != "" {
		return entry + ":" + description
	}
	return entry
}

func splitParameterDescription(line string) (entry, description string, split bool) {
	if strings.HasPrefix(line, "\"") {
		if quoted, err := strconv.QuotedPrefix(line); err == nil {
			rest := strings.TrimSpace(line[len(quoted):])
			description, hasDescription := strings.CutPrefix(rest, ":")
			if rest == "" || hasDescription {
				entry, err := strconv.Unquote(quoted)
				if err == nil {
					return entry, description, true
				}
			}
		}
	}
	if strings.HasPrefix(line, "/") {
		if end := strings.Index(line[1:], "/:"); end >= 0 {
			end += 2
			return line[:end], line[end+1:], true
		}
		return line, "", false
	}
	entry, description, split = strings.Cut(line, ":")
	return strings.TrimSpace(entry), description, split
}
