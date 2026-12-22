package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"github.com/christophberger/start"
)

// setting is a top-level config file entry.
type setting struct{ key, value string }

// configPath returns the config file that start read the settings from, or,
// if there is none, config.cue in the app's config dir, where start looks
// for it.
func configPath() string {
	if p := start.ConfigFilePath(); p != "" {
		return p
	}
	dir, _ := start.GetUserConfigDir()
	return filepath.Join(dir, "config.cue")
}

// writeConfig sets the given top-level entries in the config file at path,
// keeping all other entries. The file is created if it does not exist. The
// format is CUE unless the file name ends in .toml.
func writeConfig(path string, settings ...setting) error {
	src, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("reading config file: %w", err)
	}
	var out []byte
	if strings.EqualFold(filepath.Ext(path), ".toml") {
		out = setTOML(src, settings)
	} else if out, err = setCUE(path, src, settings); err != nil {
		return fmt.Errorf("updating config file %s: %w", path, err)
	}
	if err := writeFileAtomic(path, out); err != nil {
		return fmt.Errorf("writing config file: %w", err)
	}
	return nil
}

// setCUE replaces or appends top-level string fields in a CUE file,
// preserving comments and all other fields.
func setCUE(path string, src []byte, settings []setting) ([]byte, error) {
	f, err := parser.ParseFile(path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	for _, s := range settings {
		found := false
		for _, d := range f.Decls {
			field, ok := d.(*ast.Field)
			if !ok {
				continue
			}
			if name, _, err := ast.LabelName(field.Label); err == nil && name == s.key {
				field.Value = ast.NewString(s.value)
				found = true
			}
		}
		if !found {
			f.Decls = append(f.Decls, &ast.Field{Label: ast.NewIdent(s.key), Value: ast.NewString(s.value)})
		}
	}
	return format.Node(f)
}

// setTOML replaces or adds top-level "key = value" entries in a TOML
// document, line by line, leaving everything else untouched. New entries go
// before the first [section], as top-level keys must.
func setTOML(src []byte, settings []setting) []byte {
	text := strings.TrimSuffix(string(src), "\n")
	var lines []string
	if text != "" {
		lines = strings.Split(text, "\n")
	}
	for _, s := range settings {
		entry := s.key + " = " + tomlString(s.value)
		keyRe := regexp.MustCompile(`^\s*"?` + regexp.QuoteMeta(s.key) + `"?\s*=`)
		firstSection := len(lines)
		found := false
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "[") {
				firstSection = i
				break
			}
			if keyRe.MatchString(line) {
				lines[i] = entry
				found = true
			}
		}
		if !found {
			lines = append(lines[:firstSection], append([]string{entry}, lines[firstSection:]...)...)
		}
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// tomlString quotes s as a TOML basic string, using only the escapes that
// the TOML parser used by start understands.
func tomlString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// writeFileAtomic writes data to a temporary file and renames it over path,
// so that a crash never leaves a truncated file behind. It creates the
// directory of path if needed.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
