package tomlfile

import (
	"testing"
)

func TestPos(t *testing.T) {
	const text = "\ufeff" + `top = 1
inline = { a = 1, b = { c = 2 } }

[table."x.y"]
key = "é"
dotted.key = 1

[[table."x.y".many]]
when = 1

[[table."x.y".many]]
when = 2

[later.sub]
z = 1

[later]
y = 1

[array]
list = [
  { p = 1 },
  { p = 2, q = 3 },
  {},
]
plain = [1, 2]
`
	var v any
	lines, err := Decode("f", []byte(text), &v)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		key  []string
		line int
	}{
		{[]string{"top"}, 1},
		{[]string{"inline", "a"}, 2},
		{[]string{"inline", "b", "c"}, 2},
		{[]string{"table"}, 4},
		{[]string{"table", "x.y"}, 4},
		{[]string{"table", "x.y", "key"}, 5},
		{[]string{"table", "x.y", "dotted", "key"}, 6},
		{[]string{"table", "x.y", "dotted"}, 6},
		{[]string{"table", "x.y", "missing"}, 4},
		{[]string{"table", "x.y", "many", "when"}, 9},
		{[]string{"later"}, 17}, // its own line, not that of the part it has above
		{[]string{"later", "sub"}, 14},
		{[]string{"array", "plain"}, 26},
		{[]string{"nope"}, 0},
	}
	for _, tt := range tests {
		if got := lines.Pos(tt.key...); got.Line != tt.line {
			t.Errorf("%s is at line %d, want %d", Key(tt.key...), got.Line, tt.line)
		}
	}
	for i, want := range []int{8, 11, 8} { // there is no third one
		if got := lines.Nth(i, "table", "x.y", "many"); got.Line != want {
			t.Errorf("many %d is at line %d, want %d", i, got.Line, want)
		}
	}
	for i, want := range []int{22, 23, 21} { // an empty table has no key to go by
		if got := lines.Nth(i, "array", "list"); got.Line != want {
			t.Errorf("list %d is at line %d, want %d", i, got.Line, want)
		}
	}
}

func TestPlainTableForAList(t *testing.T) {
	type entry struct {
		Name string `toml:"name"`
	}
	type file struct {
		Entry []entry `toml:"entry"`
		Outer []struct {
			Entry []entry `toml:"entry"`
		} `toml:"outer"`
		One   entry    `toml:"one"`
		Words []string `toml:"words"`
		Any   any      `toml:"any"`
		Group map[string]*struct {
			Entry []entry `toml:"entry"`
		} `toml:"group"`
	}
	const message = " is a list of tables: write [["
	for _, tt := range []struct{ text, want string }{
		{"\n[entry]\nname = \"a\"\n", "f:2: entry" + message + "entry]], also if there is only one"},
		{"[entry]\n", "f:1: entry" + message + "entry]], also if there is only one"},
		{"\nentry.name = \"a\"\n", "f:2: entry" + message + "entry]], also if there is only one"},
		{"[group.a]\n\n[group.\"b.c\".entry]\nname = \"a\"\n", `f:3: group."b.c".entry` + message + `group."b.c".entry]], also if there is only one`},
		{"[entry]\n[group.a.entry]\n", "f:1: entry" + message + "entry]], also if there is only one\n" +
			"f:2: group.a.entry" + message + "group.a.entry]], also if there is only one"},
		{"group = { b.entry.name = \"a\", a.entry.name = \"a\" }\n", "f:1: group.a.entry" + message + "group.a.entry]], also if there is only one\n" +
			"f:1: group.b.entry" + message + "group.b.entry]], also if there is only one"},
		{"[[outer]]\n[[outer]]\n[outer.entry]\nname = \"a\"\n", "f:3: outer.entry" + message + "outer.entry]], also if there is only one"},

		{"[[entry]]\nname = \"a\"\n", ""},
		{"[[entry]]\n[[entry]]\n", ""},
		{"entry = [{ name = \"a\" }]\n", ""},
		{"entry = []\n", ""},
		{"[[group.a.entry]]\nname = \"a\"\n", ""},
		{"words = [\"a\"]\n[one]\nname = \"a\"\n[any]\nx = [{ y = 1 }]\n", ""},
	} {
		var v file
		got := ""
		if _, err := Decode("f", []byte(tt.text), &v); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%q gives\n%s\nwant\n%s", tt.text, got, tt.want)
		}
	}
}

func TestKeyInAnotherCase(t *testing.T) {
	type entry struct {
		Name string `toml:"name"`
	}
	type file struct {
		Name  string            `toml:"name"`
		Entry []entry           `toml:"entry"`
		One   *entry            `toml:"one"`
		List  int               `toml:"list"`
		Free  map[string]string `toml:"free"`
		Group map[string]entry  `toml:"group"`
		Any   any               `toml:"any"`
	}
	for _, tt := range []struct{ text, want string }{
		{"\nName = \"a\"\n", "f:2: unknown key Name: write name, in lower case"},
		{"[[entry]]\n[[entry]]\nNAME = \"a\"\n", "f:3: unknown key entry.NAME: write name, in lower case"},
		{"entry = [{ Name = \"a\" }]\n", "f:1: unknown key entry.Name: write name, in lower case"},
		{"[[Entry]]\nname = \"a\"\n", "f:1: unknown key Entry: write entry, in lower case"},
		{"[Entry]\n", "f:1: unknown key Entry: write entry, in lower case"},
		{"one = { Name = \"a\" }\n", "f:1: unknown key one.Name: write name, in lower case"},
		{"One.name = \"a\"\n", "f:1: unknown key One: write one, in lower case"},
		{"[group.\"A.b\"]\n\"Name\" = \"a\"\n", `f:2: unknown key group."A.b".Name: write name, in lower case`},
		{"name = \"a\"\nName = \"b\"\n", "f:2: unknown key Name: write name, in lower case"},
		{"[[entry]]\nName = \"a\"\n[[entry]]\nname = \"b\"\n[[entry]]\nName = \"c\"\n",
			"f:2: unknown key entry.Name: write name, in lower case\nf:6: unknown key entry.Name: write name, in lower case"},
		// The decoder reads İ as i, and does not read ſ as s.
		{"\"lİst\" = 1\n", "f:1: unknown key \"lİst\": write list, in lower case"},
		{"\"liſt\" = 1\n", "f:1: unknown key \"liſt\""},
		// One run reports them all, also beside a key that is not known in any case.
		{"Name = \"a\"\nnope = 1\n[Group.a]\n[[entry]]\nNope = 1\n[any]\n[one]\nnaMe = \"a\"\n",
			"f:1: unknown key Name: write name, in lower case\nf:2: unknown key nope\n" +
				"f:3: unknown key Group: write group, in lower case\nf:5: unknown key entry.Nope\n" +
				"f:8: unknown key one.naMe: write name, in lower case"},

		// These names are the user's.
		{"[free]\nName = \"a\"\nname = \"b\"\n[group.Name]\nname = \"a\"\n[any]\nName = { NAME = 1 }\n", ""},
	} {
		var v file
		got := ""
		if _, err := Decode("f", []byte(tt.text), &v); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%q gives\n%s\nwant\n%s", tt.text, got, tt.want)
		}
	}
}
