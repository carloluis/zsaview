package jsonc

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStandardize(t *testing.T) {
	in := `{
  // line comment
  "url": "https://configure.zsa.io/voyager", // trailing comment
  "s": "a /* not a comment */ \"quoted // too\"",
  /* block
     comment */ "list": [1, 2, 3,],
  "obj": {"a": 1,},
}`
	var got map[string]any
	if err := Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	if got["url"] != "https://configure.zsa.io/voyager" {
		t.Errorf("// inside a string must survive: %q", got["url"])
	}
	if got["s"] != `a /* not a comment */ "quoted // too"` {
		t.Errorf("comment markers inside strings must survive: %q", got["s"])
	}
	if l, _ := got["list"].([]any); len(l) != 3 {
		t.Errorf("trailing comma in array: %v", got["list"])
	}
	std, _ := Standardize([]byte(in))
	if len(std) != len(in) || strings.Count(string(std), "\n") != strings.Count(in, "\n") {
		t.Error("standardizing must keep offsets and line breaks")
	}
}

func TestErrorsHaveLineAndColumn(t *testing.T) {
	cases := map[string]string{
		"{\n  \"a\": 1\n  /* open": "3:3: unterminated",
		"{\n  // c\n  \"a\": ?\n}": "3:8:",
		"{\n  \"a\": \"x\"\n}":     "2:11:", // type error below
	}
	for in, want := range cases {
		var v map[string]int
		err := Unmarshal([]byte(in), &v)
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: got %v, want prefix %q", in, err, want)
		}
	}
}

func TestStandardJSONUnchanged(t *testing.T) {
	in := `{"a": [1, {"b": "c,"}], "d": "}"}`
	std, err := Standardize([]byte(in))
	if err != nil || string(std) != in || !json.Valid(std) {
		t.Errorf("plain JSON must pass through untouched: %q %v", std, err)
	}
}
