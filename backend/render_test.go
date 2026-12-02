package main

import (
	"strings"
	"testing"
)

func TestMarkdownTransformations(t *testing.T) {
	h := markdownHTML("[label](https://example.org)\n\n- [ ] todo\n\n```\nx\n```")
	for _, want := range []string{"<a>label</a>", "[ ] todo", `<pre style="white-space: pre-wrap">`} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q in %q", want, h)
		}
	}
}

func TestMarkdownRuneLimit(t *testing.T) {
	// The public limit is 40,000 characters, including multibyte characters.
	for _, n := range []int{40000, 40001} {
		h := markdownHTML(strings.Repeat("界", n))
		if strings.Count(h, "界") != 40000 || strings.Contains(h, "Shortened") != (n > 40000) {
			t.Fatalf("limit at %d: count=%d", n, strings.Count(h, "界"))
		}
	}
}

func TestPlainHTMLEscapingAndClip(t *testing.T) {
	for _, c := range []struct {
		in    string
		limit int
		want  string
	}{
		{"  <b>\n&  ", 0, "&lt;b&gt;<br>&amp;"},
		{"界éx", 2, "界é…<br><i>(1 more characters)</i>"},
		{"界é", 2, "界é"},
	} {
		if got := plainHTML(c.in, c.limit); got != c.want {
			t.Errorf("%q: got %q want %q", c.in, got, c.want)
		}
	}
}

func TestCodeBlockHasNoEmptyLastLine(t *testing.T) {
	out := markdownHTML("```\n$ pytest\n4 passed\n```\n\nNext.")
	if strings.Contains(out, "\n</code></pre>") || !strings.Contains(out, "4 passed</code></pre>") {
		t.Fatal(out)
	}
}
