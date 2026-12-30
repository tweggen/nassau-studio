// Package tomlfile decodes the TOML files of Bahamas strictly: an unknown key is an error, and
// every error has a line. It is also strict where the decoder is not, see tolerated.
package tomlfile

import (
	"bytes"
	"errors"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"

	"go.nassau-records.de/bahamas/internal/diag"
)

// Lines knows where the keys of a file are.
type Lines struct {
	file    string
	lines   map[string][]int // a table in an array of tables has several
	implied map[string]int   // tables that only occur as a part of longer keys
}

// Pos returns the place of a key, or of the nearest table around it whose place is known.
func (l Lines) Pos(key ...string) diag.Pos {
	for n := len(key); n > 0; n-- {
		p := path(key[:n])
		if lines := l.lines[p]; len(lines) > 0 {
			return diag.Pos{File: l.file, Line: lines[0]}
		}
		if line, ok := l.implied[p]; ok {
			return diag.Pos{File: l.file, Line: line}
		}
	}
	return diag.Pos{File: l.file}
}

// Nth returns the place of the table with index i in an array of tables.
func (l Lines) Nth(i int, key ...string) diag.Pos {
	if lines := l.lines[path(key)]; i < len(lines) {
		return diag.Pos{File: l.file, Line: lines[i]}
	}
	return l.Pos(key...)
}

func path(key []string) string { return strings.Join(key, "\x00") }

// Decode decodes data into v. The name of the file is only used in errors.
func Decode(file string, data []byte, v any) (Lines, error) {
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
	if defect != nil || err != nil && unknown == nil {
		return Lines{file: file}, problems.Err()
	}
	lines := locate(file, data)
	var written any
	if err := toml.Unmarshal(trimMark(data), &written); err != nil {
		return lines, err // not possible, because strict has read the same data
	}
	reported := map[string]int{} // the entries of a list have the same keys, each at a line of its own
	tolerated(reflect.TypeOf(v), written, nil, func(key []string, format string, args ...any) {
		problems.Add(lines.Nth(reported[path(key)], key...), format, args...)
		reported[path(key)]++
	})
	return lines, problems.Err()
}

// tolerated reports what the decoder accepts and another reader of the file would not:
//   - a key that is only right without regard to upper and lower case;
//   - a plain table, [x] or x.y = 1, where the type wants [[x]]. The decoder makes it the only entry of the list.
func tolerated(want reflect.Type, written any, key []string, report func(key []string, format string, args ...any)) {
	for want.Kind() == reflect.Pointer {
		want = want.Elem()
	}
	switch written := written.(type) {
	case []any:
		if want.Kind() == reflect.Slice {
			for _, entry := range written {
				tolerated(want.Elem(), entry, key, report)
			}
		}
	case map[string]any:
		if want.Kind() == reflect.Slice {
			report(key, "%s is a list of tables: write [[%[1]s]], also if there is only one", Key(key...))
			return
		}
		for _, name := range slices.Sorted(maps.Keys(written)) {
			t, known := typeOf(want, name)
			if t == nil {
				continue
			}
			full := append(slices.Clone(key), name)
			if name != known {
				report(full, "unknown key %s: write %s, in lower case", Key(full...), known)
				continue // what is in it would be reported under a wrong name
			}
			tolerated(t, written[name], full, report)
		}
	}
}

// typeOf returns what the decoder reads the key of a table into, and the right spelling of the key. The
// type is nil if it can be anything or the key is unknown. Each field needs a tag that is only the name,
// in lower case, such as `toml:"name"`, and embedded fields are not looked into.
func typeOf(table reflect.Type, key string) (reflect.Type, string) {
	switch table.Kind() {
	case reflect.Map:
		return table.Elem(), key
	case reflect.Struct:
		lower := strings.ToLower(key) // as the decoder does; strings.EqualFold differs for ſ and İ
		for i := range table.NumField() {
			field := table.Field(i)
			if name := field.Tag.Get("toml"); name != "" && name == lower {
				return field.Type, name
			}
		}
	}
	return nil, key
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
	problems.Add(locate(file, data).Pos("format"),
		"format must be %d, the only one this version of bahamas reads", want)
	return problems.Err()
}

// locate finds the lines of the keys in valid TOML. The decoder does not tell them, so this uses the
// parser below it.
func locate(file string, data []byte) Lines {
	data = trimMark(data)
	l := locator{Lines{file: file, lines: map[string][]int{}, implied: map[string]int{}}, data}
	var p unstable.Parser
	p.Reset(data)
	var table []string
	for p.NextExpression() {
		switch e := p.Expression(); e.Kind {
		case unstable.Table, unstable.ArrayTable:
			table = l.key(nil, e)
		case unstable.KeyValue:
			l.keyValue(table, e)
		}
	}
	return l.Lines
}

type locator struct {
	Lines
	data []byte
}

// key records the key of a node inside the given table and returns it in full.
func (l *locator) key(table []string, n *unstable.Node) []string {
	full := slices.Clone(table)
	line := 0
	for it := n.Key(); it.Next(); {
		if line == 0 {
			line = 1 + bytes.Count(l.data[:it.Node().Raw.Offset], []byte("\n"))
		}
		full = append(full, string(it.Node().Data))
		if p := path(full); l.implied[p] == 0 {
			l.implied[p] = line
		}
	}
	p := path(full)
	l.lines[p] = append(l.lines[p], line)
	return full
}

func (l *locator) keyValue(table []string, n *unstable.Node) {
	key := l.key(table, n)
	switch value := n.Value(); value.Kind {
	case unstable.InlineTable:
		for it := value.Children(); it.Next(); {
			l.keyValue(key, it.Node())
		}
	case unstable.Array:
		// Tables in an array are placed by their first key, as [[…]] is by its own line.
		var tables []int
		for it := value.Children(); it.Next(); {
			if it.Node().Kind != unstable.InlineTable {
				continue
			}
			line := l.lines[path(key)][0]
			for i, in := 0, it.Node().Children(); in.Next(); i++ {
				full := l.key(key, in.Node())
				if i == 0 {
					all := l.lines[path(full)]
					line = all[len(all)-1]
				}
			}
			tables = append(tables, line)
		}
		if tables != nil {
			l.lines[path(key)] = tables
		}
	}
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
			quoted[i] = strconv.Quote(p)
		}
	}
	return strings.Join(quoted, ".")
}
