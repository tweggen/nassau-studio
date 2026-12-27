package diag

import (
	"fmt"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	numbers := func(from, to int) string {
		var b strings.Builder
		for i := from; i <= to; i++ {
			fmt.Fprintf(&b, "%d\n", i)
		}
		return b.String()
	}
	tests := []struct{ name, a, b, want string }{
		{"equal", "x\n", "x\n", ""},
		{"changed", numbers(1, 9), strings.Replace(numbers(1, 9), "5", "five", 1),
			"--- A\n+++ B\n@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+five\n 6\n 7\n 8\n"},
		{"added to nothing", "", "a\n", "--- A\n+++ B\n@@ -0,0 +1,1 @@\n+a\n"},
		{"removed at the end", "a\nb\n", "a\n", "--- A\n+++ B\n@@ -1,2 +1,1 @@\n a\n-b\n"},
		{"no line end", "a", "a\n", "--- A\n+++ B\n@@ -1,1 +1,1 @@\n-a\n\\ No newline at end of file\n+a\n"},
		{"two places", numbers(1, 20), strings.Replace(strings.Replace(numbers(1, 20), "2\n", "", 1), "18\n", "", 1),
			"--- A\n+++ B\n@@ -1,5 +1,4 @@\n 1\n-2\n 3\n 4\n 5\n@@ -15,6 +14,5 @@\n 15\n 16\n 17\n-18\n 19\n 20\n"},
		{"added in two places", numbers(1, 20), strings.Replace(strings.Replace(numbers(1, 20), "2\n", "x\n2\n", 1), "18\n", "y\n18\n", 1),
			"--- A\n+++ B\n@@ -1,4 +1,5 @@\n 1\n+x\n 2\n 3\n 4\n@@ -15,6 +16,7 @@\n 15\n 16\n 17\n+y\n 18\n 19\n 20\n"},
		{"near each other", numbers(1, 9), strings.Replace(strings.Replace(numbers(1, 9), "2\n", "", 1), "9\n", "", 1),
			"--- A\n+++ B\n@@ -1,9 +1,7 @@\n 1\n-2\n 3\n 4\n 5\n 6\n 7\n 8\n-9\n"},
	}
	for _, tt := range tests {
		if got := Diff("A", "B", tt.a, tt.b); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
	for name, b := range map[string]string{"one long": numbers(500, 700), "many short": strings.ReplaceAll(numbers(1, 200), "5\n", "five\n"), "huge": numbers(5000, 9000)} {
		got := Diff("A", "B", numbers(1, 200), b)
		if n := strings.Count(got, "\n"); n > diffLimit+15 || !strings.HasSuffix(got, "There are more differences below.\n") {
			t.Errorf("%s: %d lines, ending in %q", name, n, got[max(0, len(got)-50):])
		}
	}
}
