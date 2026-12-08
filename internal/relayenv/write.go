package relayenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Values returns every key in the file at filename. A missing or unreadable
// file yields no values. The last assignment of a key wins.
func Values(filename string) (map[string]string, error) {
	values := map[string]string{}
	if filename == "" {
		return values, nil
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return values, nil
		}
		return nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := parseLine(line)
		if !ok {
			continue
		}
		parsed, err := literalValue(value)
		if err != nil {
			return nil, fmt.Errorf("%s in %s: %w", key, filename, err)
		}
		values[key] = parsed
	}
	return values, nil
}

// Set writes key=value into the file at filename, replacing any earlier
// assignment of the same key and keeping every other line, comment included.
// The write is atomic: the file is replaced by a rename, so a reader never
// sees a half-written environment.
func Set(filename, key, value string) error {
	if filename == "" {
		return fmt.Errorf("cannot set %s without an environment file", key)
	}
	lines, err := readLines(filename)
	if err != nil {
		return err
	}
	quoted, err := quoteValue(value)
	if err != nil {
		return err
	}
	assignment := key + "=" + quoted
	replaced := false
	for index, line := range lines {
		existing, _, ok := parseLine(line)
		if !ok || existing != key {
			continue
		}
		lines[index] = assignment
		replaced = true
		break
	}
	if !replaced {
		lines = append(lines, assignment)
	}
	return writeLines(filename, lines)
}

// Unset removes every assignment of key from the file at filename. A file
// without that key is left exactly as it was.
func Unset(filename, key string) error {
	if filename == "" {
		return nil
	}
	lines, err := readLines(filename)
	if err != nil {
		return err
	}
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		existing, _, ok := parseLine(line)
		if ok && existing == key {
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == len(lines) {
		return nil
	}
	return writeLines(filename, kept)
}

// parseLine splits an environment line into its key and raw value. A comment
// line and a line without an assignment are not assignments.
func parseLine(line string) (string, string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false
	}
	trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "export "))
	key, value, ok := strings.Cut(trimmed, "=")
	if !ok {
		return "", "", false
	}
	return strings.TrimSpace(key), strings.TrimSpace(value), true
}

// quoteValue wraps a value in single quotes when it holds characters the
// environment file would otherwise read as syntax. A value with a quote or a
// reference of its own cannot be written safely, so it is refused instead of
// being written into a file that would later read back differently.
func quoteValue(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.ContainsAny(value, "'\"$`\n") {
		return "", fmt.Errorf("refusing to write a value with quotes or references: %q", value)
	}
	for _, character := range value {
		switch {
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character >= '0' && character <= '9':
		case strings.ContainsRune("_-./:@+=,", character):
		default:
			return "'" + value + "'", nil
		}
	}
	return value, nil
}

func readLines(filename string) ([]string, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}

// writeLines replaces the file atomically. The environment holds a relay
// token, so the file keeps owner-only permissions.
func writeLines(filename string, lines []string) error {
	directory := filepath.Dir(filename)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create environment directory: %w", err)
	}
	content := ""
	if len(lines) > 0 {
		content = strings.Join(lines, "\n") + "\n"
	}
	temporary, err := os.CreateTemp(directory, ".relay-env-*")
	if err != nil {
		return fmt.Errorf("create temporary environment file: %w", err)
	}
	name := temporary.Name()
	defer os.Remove(name)
	if _, err := temporary.WriteString(content); err != nil {
		temporary.Close()
		return fmt.Errorf("write temporary environment file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary environment file: %w", err)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return fmt.Errorf("protect temporary environment file: %w", err)
	}
	if err := os.Rename(name, filename); err != nil {
		return fmt.Errorf("replace environment file: %w", err)
	}
	return nil
}
