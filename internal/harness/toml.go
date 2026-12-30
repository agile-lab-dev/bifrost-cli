package harness

import (
	"fmt"
	"sort"
	"strings"
)

// splitTOMLStatements splits text into lines, keeping the lines of a
// multi-line string or array together so none of them reads as a table header
// or an assignment.
func splitTOMLStatements(text string) []string {
	lines := strings.Split(text, "\n")
	statements := make([]string, 0, len(lines))
	start, quote, depth := 0, "", 0
	for i, line := range lines {
		quote, depth = scanTOMLLine(line, quote, depth)
		// An unterminated value ends with the text.
		if (quote == "" && depth == 0) || i == len(lines)-1 {
			statements = append(statements, strings.Join(lines[start:i+1], "\n"))
			start = i + 1
		}
	}
	return statements
}

// scanTOMLLine returns the multi-line string delimiter and the bracket depth
// still open after line, given those open before it.
func scanTOMLLine(line, quote string, depth int) (string, int) {
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != "":
			if c == '\\' && quote[0] == '"' {
				i++
			} else if strings.HasPrefix(line[i:], quote) {
				// A multi-line string may end in up to two quotes of its own.
				end := i + len(quote)
				for len(quote) == 3 && end < len(line) && line[end] == c {
					end++
				}
				i, quote = end-1, ""
			}
		case c == '#':
			return "", depth
		case c == '"' || c == '\'':
			quote = string(c)
			if triple := strings.Repeat(quote, 3); strings.HasPrefix(line[i:], triple) {
				quote = triple
				i += 2
			}
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth = max(depth-1, 0)
		}
	}
	if len(quote) == 1 {
		quote = ""
	}
	return quote, depth
}

// removeTopLevelTOMLKeys drops obsolete assignments before the first table.
func removeTopLevelTOMLKeys(data []byte, keys map[string]struct{}) []byte {
	hasTrailingNewline := strings.HasSuffix(string(data), "\n")
	lines := splitTOMLStatements(strings.TrimSuffix(string(data), "\n"))
	result := make([]string, 0, len(lines))
	inTopLevel := true
	for _, line := range lines {
		if inTopLevel && isTOMLTableHeader(line) {
			inTopLevel = false
		}
		if inTopLevel {
			head, _, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok {
				if _, remove := keys[strings.TrimSpace(head)]; remove {
					continue
				}
			}
		}
		result = append(result, line)
	}
	joined := strings.Join(result, "\n")
	if hasTrailingNewline && joined != "" {
		joined += "\n"
	}
	return []byte(joined)
}

// replaceTOMLTable replaces one exact table while preserving all unrelated content.
func replaceTOMLTable(data []byte, name string, body []string) []byte {
	header := "[" + name + "]"
	lines := splitTOMLStatements(strings.TrimSuffix(string(data), "\n"))
	result := make([]string, 0, len(lines)+len(body)+2)
	skipping := false
	for _, line := range lines {
		if tomlTableHeaderMatches(line, name) {
			skipping = true
			continue
		}
		if skipping {
			if isTOMLTableHeader(line) {
				skipping = false
			} else {
				continue
			}
		}
		result = append(result, line)
	}
	for len(result) > 0 && strings.TrimSpace(result[len(result)-1]) == "" {
		result = result[:len(result)-1]
	}
	if len(result) > 0 {
		result = append(result, "")
	}
	result = append(result, header)
	result = append(result, body...)
	return []byte(strings.Join(result, "\n") + "\n")
}

// removeTOMLTableTree drops a table and all of its descendant tables,
// preserving everything else.
func removeTOMLTableTree(data []byte, name string) []byte {
	hasTrailingNewline := strings.HasSuffix(string(data), "\n")
	lines := splitTOMLStatements(strings.TrimSuffix(string(data), "\n"))
	result := make([]string, 0, len(lines))
	skipping := false
	for _, line := range lines {
		if isTOMLTableHeader(line) {
			skipping = tomlTableHeaderWithin(line, name)
		}
		if !skipping {
			result = append(result, line)
		}
	}
	joined := strings.Join(result, "\n")
	if hasTrailingNewline && joined != "" {
		joined += "\n"
	}
	return []byte(joined)
}

// setTopLevelTOMLKeys returns data with each key in targets set to its
// target value in the top-level section (above any [table] header). Keys
// that already exist in the top-level section are replaced in place; keys
// that don't are appended just before the first table header (or at EOF if
// none). Everything else — table contents, comments, blank lines, ordering
// — is preserved as-is.
func setTopLevelTOMLKeys(data []byte, targets map[string]string) []byte {
	if len(targets) == 0 {
		return data
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		keys := make([]string, 0, len(targets))
		for k := range targets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(k)
			b.WriteString(" = ")
			b.WriteString(tomlQuote(targets[k]))
			b.WriteByte('\n')
		}
		return []byte(b.String())
	}

	hasTrailingNewline := strings.HasSuffix(string(data), "\n")
	lines := splitTOMLStatements(strings.TrimSuffix(string(data), "\n"))

	seen := make(map[string]bool, len(targets))
	out := make([]string, 0, len(lines)+len(targets))
	firstTableIdx := -1

	for _, raw := range lines {
		if firstTableIdx < 0 && isTOMLTableHeader(raw) {
			firstTableIdx = len(out)
		}
		if firstTableIdx < 0 {
			if key, ok := matchTopLevelTOMLKey(raw, targets); ok {
				if seen[key] {
					// Drop duplicate top-level definitions.
					continue
				}
				out = append(out, key+" = "+tomlQuote(targets[key]))
				seen[key] = true
				continue
			}
		}
		out = append(out, raw)
	}

	missing := make([]string, 0, len(targets))
	for k := range targets {
		if !seen[k] {
			missing = append(missing, k+" = "+tomlQuote(targets[k]))
		}
	}
	sort.Strings(missing)

	if len(missing) > 0 {
		if firstTableIdx < 0 {
			for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
				out = out[:len(out)-1]
			}
			out = append(out, missing...)
		} else {
			head := out[:firstTableIdx]
			tail := append([]string{}, out[firstTableIdx:]...)
			for len(head) > 0 && strings.TrimSpace(head[len(head)-1]) == "" {
				head = head[:len(head)-1]
			}
			head = append(head, missing...)
			head = append(head, "")
			out = append(head, tail...)
		}
	}

	result := strings.Join(out, "\n")
	if hasTrailingNewline || len(missing) > 0 {
		result += "\n"
	}
	return []byte(result)
}

// tomlUnquoteKey strips a basic ("...") or literal ('...') TOML string
// wrapper from a key or dotted-path segment, so a quoted identifier can be
// compared against its bare equivalent — TOML treats model_provider,
// "model_provider", and 'model_provider' as the same identifier. Escape
// sequences inside a basic string are deliberately not decoded: a segment
// that needs them is left quoted (and so never matches) rather than risk
// silently mismatching. This is a scoped helper for this file's own
// hardcoded, escape-free target keys and table paths, not a general TOML
// parser (it doesn't handle a literal "." inside a quoted segment).
func tomlUnquoteKey(segment string) string {
	if len(segment) >= 2 {
		if segment[0] == '"' && segment[len(segment)-1] == '"' && !strings.ContainsAny(segment[1:len(segment)-1], `"\`) {
			return segment[1 : len(segment)-1]
		}
		if segment[0] == '\'' && segment[len(segment)-1] == '\'' {
			return segment[1 : len(segment)-1]
		}
	}
	return segment
}

// tomlTableHeaderMatches reports whether line declares exactly the given
// dotted table name, tolerating a trailing inline comment (e.g.
// "[model_providers.bifrost] # custom provider") and a quoted form of any
// dotted segment (e.g. [model_providers."bifrost"]), which TOML treats as
// identical to the bare form. Child tables do not match.
func tomlTableHeaderMatches(line, name string) bool {
	return tomlTableHeaderPrefix(line, name, false)
}

// tomlTableHeaderWithin reports whether line declares the given table or one
// of its descendants.
func tomlTableHeaderWithin(line, name string) bool {
	return tomlTableHeaderPrefix(line, name, true)
}

// tomlTableHeaderPrefix matches name exactly, or also its descendants when
// descendants is set.
func tomlTableHeaderPrefix(line, name string, descendants bool) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "[") {
		return false
	}
	idx := strings.LastIndex(trimmed, "]")
	if idx < 0 {
		return false
	}
	rest := strings.TrimSpace(trimmed[idx+1:])
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return false
	}
	declared := strings.Split(trimmed[1:idx], ".")
	target := strings.Split(name, ".")
	if len(declared) < len(target) || (!descendants && len(declared) != len(target)) {
		return false
	}
	for i, segment := range target {
		if tomlUnquoteKey(strings.TrimSpace(declared[i])) != segment {
			return false
		}
	}
	return true
}

// isTOMLTableHeader reports whether a line is a [table] or [[array]] header,
// optionally followed by an inline comment.
func isTOMLTableHeader(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "[") {
		return false
	}
	idx := strings.LastIndex(t, "]")
	if idx < 0 {
		return false
	}
	rest := strings.TrimSpace(t[idx+1:])
	return rest == "" || strings.HasPrefix(rest, "#")
}

// matchTopLevelTOMLKey returns the target key name if line is a simple
// `key = ...` assignment whose key appears in targets.
func matchTopLevelTOMLKey(line string, targets map[string]string) (string, bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return "", false
	}
	head, _, ok := strings.Cut(t, "=")
	if !ok {
		return "", false
	}
	name := tomlUnquoteKey(strings.TrimSpace(head))
	if _, ok := targets[name]; ok {
		return name, true
	}
	return "", false
}

// tomlQuote returns a TOML basic string literal for s.
func tomlQuote(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
