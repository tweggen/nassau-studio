// Package tomlfile decodes the TOML files of Bahamas strictly: an unknown key is an error, and
// every error has a line.
package tomlfile

import (
	"bytes"
	"errors"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"go.nassau-records.de/bahamas/internal/diag"
)

// Lines knows where the keys of a file are.
type Lines struct {
	file  string
	lines map[string]int
}

// Pos returns the place of a key, or of the nearest table around it whose place is known.
func (l Lines) Pos(key ...string) diag.Pos {
	for n := len(key); n > 0; n-- {
		if line, ok := l.lines[path(key[:n])]; ok {
			return diag.Pos{File: l.file, Line: line}
		}
	}
	return diag.Pos{File: l.file}
}

func path(key []string) string { return strings.Join(key, "\x00") }

// Decode decodes data into v. The name of the file is only used in errors.
//
// outline makes the lines of keys inside tables known: it is a pointer to a value with the tables
// of v, but without the keys in them. Keys at the top level need no outline.
func Decode(file string, data []byte, v, outline any) (Lines, error) {
	var problems diag.List
	err := strict(data, v)
	var unknown *toml.StrictMissingError
	var defect *toml.DecodeError
	switch {
	case err == nil:
	case errors.As(err, &unknown):
		for _, e := range unknown.Errors {
			row, _ := e.Position()
			problems.Add(diag.Pos{File: file, Line: row}, "unknown key %s", Key(e.Key()...))
		}
	case errors.As(err, &defect):
		row, _ := defect.Position()
		problems.Add(diag.Pos{File: file, Line: row}, "%s", describe(defect))
	default:
		problems.Add(diag.Pos{File: file}, "%s", err)
	}
	if err := problems.Err(); err != nil {
		return Lines{file: file}, err
	}
	return locate(file, data, outline), nil
}

// CheckFormat reports a file whose key format is not want. It comes before Decode, because the
// keys of another format would only be reported as unknown. It leaves invalid TOML to Decode.
func CheckFormat(file string, data []byte, want int64) error {
	var head struct {
		Format any `toml:"format"`
	}
	if err := toml.Unmarshal(trimMark(data), &head); err != nil || head.Format == want {
		return nil
	}
	var problems diag.List
	problems.Add(locate(file, data, &struct{}{}).Pos("format"),
		"format must be %d, the only one this version of bahamas reads", want)
	return problems.Err()
}

// locate finds the lines of the keys. The parser gives positions only for keys it cannot place.
// Decoding into a value without those keys therefore lists them with their lines: first the top
// level, then what the outline leaves out.
func locate(file string, data []byte, outline any) Lines {
	lines := Lines{file: file, lines: map[string]int{}}
	var unknown *toml.StrictMissingError
	for _, v := range []any{&struct{}{}, outline} {
		if errors.As(strict(data, v), &unknown) {
			for _, e := range unknown.Errors {
				row, _ := e.Position()
				if p := path(e.Key()); lines.lines[p] == 0 {
					lines.lines[p] = row
				}
			}
		}
	}
	return lines
}

func strict(data []byte, v any) error {
	return toml.NewDecoder(bytes.NewReader(trimMark(data))).DisallowUnknownFields().Decode(v)
}

// trimMark removes the byte order mark that some editors write.
func trimMark(data []byte) []byte { return bytes.TrimPrefix(data, []byte("\ufeff")) }

var wrongType = regexp.MustCompile(`cannot decode TOML (\w+)`)

// describe replaces the parser's message about a wrong type, which names Go types.
func describe(e *toml.DecodeError) string {
	if m := wrongType.FindStringSubmatch(e.Error()); m != nil && len(e.Key()) > 0 {
		return Key(e.Key()...) + " has the wrong type: " + m[1]
	}
	return strings.TrimPrefix(e.Error(), "toml: ")
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Key writes a key the way TOML does, with quotes around the parts that need them.
func Key(parts ...string) string {
	quoted := make([]string, len(parts))
	for i, p := range parts {
		if bareKey.MatchString(p) {
			quoted[i] = p
		} else {
			quoted[i] = `"` + p + `"`
		}
	}
	return strings.Join(quoted, ".")
}
