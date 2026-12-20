package config

import (
	"bytes"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
)

type canonicalEntry struct {
	path  string
	table string
	key   string
	value string
}

type canonicalDoc struct {
	entries []canonicalEntry
	values  map[string]string
	tables  []string
}

func encodeTOML(cfg Config) ([]byte, error) {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parseCanonicalTOML(data []byte) (*canonicalDoc, error) {
	doc := &canonicalDoc{values: make(map[string]string)}
	currentTable := ""
	seenTable := map[string]bool{"": true}
	for _, raw := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if table, ok := parseTableHeader(trimmed); ok {
			currentTable = table
			if !seenTable[table] {
				seenTable[table] = true
				doc.tables = append(doc.tables, table)
			}
			continue
		}
		key, eq, ok := parseAssignment(raw)
		if !ok {
			continue
		}
		value := strings.TrimSpace(raw[eq+1:])
		path := joinTOMLPath(currentTable, key)
		table, leaf := splitTOMLPath(path)
		doc.entries = append(doc.entries, canonicalEntry{path: path, table: table, key: leaf, value: value})
		doc.values[path] = value
	}
	return doc, nil
}

// mergeTOML applies every value from canonical onto the existing document,
// preserving comments, formatting around unchanged keys, unknown keys and
// unknown tables. Known keys that are missing are added to their tables.
func mergeTOML(existing string, canonical []byte) (string, error) {
	doc, err := parseCanonicalTOML(canonical)
	if err != nil {
		return "", err
	}
	lines := strings.Split(existing, "\n")
	out := make([]string, 0, len(lines)+len(doc.entries))
	updated := make(map[string]bool, len(doc.entries))
	currentTable := ""
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if table, ok := parseTableHeader(trimmed); ok {
			currentTable = table
			out = append(out, line)
			i++
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			out = append(out, line)
			i++
			continue
		}
		key, eq, ok := parseAssignment(line)
		if !ok {
			out = append(out, line)
			i++
			continue
		}
		path := joinTOMLPath(currentTable, key)
		newValue, exists := doc.values[path]
		if !exists {
			out = append(out, line)
			i++
			continue
		}

		chunk := line[eq+1:]
		consumed := 1
		for {
			if _, complete := scanTOMLValue(chunk); complete {
				break
			}
			if i+consumed >= len(lines) {
				break
			}
			chunk += "\n" + lines[i+consumed]
			consumed++
		}
		end, complete := scanTOMLValue(chunk)
		if !complete {
			// Keep malformed input untouched instead of destroying user data.
			out = append(out, lines[i:i+consumed]...)
			i += consumed
			continue
		}
		if tomlValuesEqual(strings.TrimSpace(chunk[:end]), newValue) {
			out = append(out, lines[i:i+consumed]...)
			updated[path] = true
			i += consumed
			continue
		}
		tail := strings.TrimRight(chunk[end:], "\r")
		newLine := strings.TrimRight(line[:eq+1], " \t") + " " + newValue + tail
		out = append(out, newLine)
		updated[path] = true
		i += consumed
	}

	exists, endIndex := tableBoundaries(out)
	missingByTable := make(map[string][]canonicalEntry)
	missingTables := make(map[string]bool)
	for _, entry := range doc.entries {
		if updated[entry.path] {
			continue
		}
		missingByTable[entry.table] = append(missingByTable[entry.table], entry)
		if !exists[entry.table] {
			missingTables[entry.table] = true
		}
	}
	if len(missingByTable) == 0 {
		return strings.Join(out, "\n"), nil
	}

	eof := len(out)
	if eof > 0 && out[eof-1] == "" {
		eof--
	}
	inserts := make(map[int][]string)
	for _, entry := range doc.entries {
		if updated[entry.path] || !exists[entry.table] {
			continue
		}
		idx, ok := endIndex[entry.table]
		if !ok {
			continue
		}
		line := formatTOMLAssignment(entry)
		inserts[idx] = append(inserts[idx], line)
	}

	for _, table := range doc.tables {
		if !missingTables[table] {
			continue
		}
		tail := []string{"[" + table + "]"}
		for _, entry := range missingByTable[table] {
			tail = append(tail, formatTOMLAssignment(entry))
		}
		if len(inserts[eof]) > 0 {
			inserts[eof] = append(inserts[eof], "")
		}
		inserts[eof] = append(inserts[eof], tail...)
	}
	// Root-level missing keys cannot be represented by a table header.
	if entries := missingByTable[""]; len(entries) > 0 {
		rootLines := make([]string, 0, len(entries))
		for _, entry := range entries {
			rootLines = append(rootLines, formatTOMLAssignment(entry))
		}
		idx, ok := endIndex[""]
		if !ok {
			idx = eof
		}
		inserts[idx] = append(rootLines, inserts[idx]...)
	}

	final := make([]string, 0, len(out)+len(missingByTable))
	for i := 0; i <= len(out); i++ {
		if extra := inserts[i]; len(extra) > 0 {
			final = append(final, extra...)
		}
		if i < len(out) {
			final = append(final, out[i])
		}
	}
	return strings.Join(final, "\n"), nil
}

func tomlValuesEqual(a, b string) bool {
	var left, right map[string]any
	if _, err := toml.Decode("v = "+a, &left); err != nil {
		return false
	}
	if _, err := toml.Decode("v = "+b, &right); err != nil {
		return false
	}
	return reflect.DeepEqual(left["v"], right["v"])
}

func formatTOMLAssignment(entry canonicalEntry) string {
	if entry.table == "" {
		return entry.key + " = " + entry.value
	}
	return "  " + entry.key + " = " + entry.value
}

func tableBoundaries(lines []string) (map[string]bool, map[string]int) {
	exists := map[string]bool{"": true}
	end := make(map[string]int)
	current := ""
	eof := len(lines)
	if eof > 0 && lines[eof-1] == "" {
		eof--
	}
	for i, line := range lines {
		table, ok := parseTableHeader(strings.TrimSpace(line))
		if !ok {
			continue
		}
		if v, done := end[current]; !done || v == -1 {
			end[current] = i
		}
		current = table
		exists[table] = true
		if _, has := end[table]; !has {
			end[table] = -1
		}
	}
	if current == "" {
		end[""] = eof
	} else if v, ok := end[current]; !ok || v == -1 {
		end[current] = eof
	}
	return exists, end
}

func parseTableHeader(line string) (string, bool) {
	if strings.HasPrefix(line, "[[") {
		idx := strings.Index(line, "]]")
		if idx <= 2 {
			return "", false
		}
		return strings.TrimSpace(line[2:idx]), true
	}
	if strings.HasPrefix(line, "[") {
		idx := strings.IndexByte(line, ']')
		if idx <= 1 {
			return "", false
		}
		return strings.TrimSpace(line[1:idx]), true
	}
	return "", false
}

func parseAssignment(line string) (key string, eq int, ok bool) {
	eq = strings.IndexByte(line, '=')
	if eq <= 0 {
		return "", 0, false
	}
	key = strings.TrimSpace(line[:eq])
	if key == "" || strings.ContainsAny(key, "[]{}") {
		return "", 0, false
	}
	return key, eq, true
}

func joinTOMLPath(table, key string) string {
	if table == "" {
		return key
	}
	return table + "." + key
}

func splitTOMLPath(path string) (table, key string) {
	idx := strings.LastIndexByte(path, '.')
	if idx < 0 {
		return "", path
	}
	return path[:idx], path[idx+1:]
}

// scanTOMLValue reports the exclusive end offset of a TOML value and whether
// the value is complete. It understands quoted strings, nested arrays/inline
// tables and comments; it is used only to find replacement boundaries.
func scanTOMLValue(s string) (int, bool) {
	inBasic, inLiteral, inComment, escaped := false, false, false, false
	depth := 0
	end := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inComment {
			if c == '\n' {
				inComment = false
				if depth == 0 {
					return end, true
				}
			}
			continue
		}
		if inBasic {
			if escaped {
				escaped = false
				end = i + 1
				continue
			}
			if c == '\\' {
				escaped = true
				end = i + 1
				continue
			}
			if c == '"' {
				inBasic = false
			}
			end = i + 1
			continue
		}
		if inLiteral {
			if c == '\'' {
				inLiteral = false
			}
			end = i + 1
			continue
		}
		switch c {
		case '"':
			inBasic = true
			end = i + 1
		case '\'':
			inLiteral = true
			end = i + 1
		case '#':
			inComment = true
		case '[', '{':
			depth++
			end = i + 1
		case ']', '}':
			if depth > 0 {
				depth--
			}
			end = i + 1
		case '\n':
			if depth == 0 {
				return end, true
			}
		case ' ', '\t', '\r':
		default:
			end = i + 1
		}
	}
	if inBasic || inLiteral || depth > 0 {
		return end, false
	}
	return end, true
}
