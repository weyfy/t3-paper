package main

// Message text to the HTML subset a QML Text with textFormat RichText draws (Qt's rich text engine:
// headings, lists, pre, code, tables with border attributes; no CSS boxes, no forms, no remote images).

import (
	"bytes"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

const assistantMsgMax = 40000

var md = goldmark.New(goldmark.WithExtensions(extension.GFM)) // raw HTML in the text stays escaped (no WithUnsafe)

var (
	reImg      = regexp.MustCompile(`<img [^>]*alt="([^"]*)"[^>]*>`)
	reImgBare  = regexp.MustCompile(`<img [^>]*>`)
	reChecked  = regexp.MustCompile(`<input checked="" disabled="" type="checkbox"\s*/?>`)
	reCheckbox = regexp.MustCompile(`<input disabled="" type="checkbox"\s*/?>`)
	reLink     = regexp.MustCompile(`<a href="[^"]*"[^>]*>`)
)

func markdownHTML(text string) string {
	note := ""
	if r := []rune(text); len(r) > assistantMsgMax {
		text = string(r[:assistantMsgMax])
		note = "<p><i>(Shortened on the tablet; the full reply is in T3.)</i></p>"
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(text), &buf); err != nil {
		return plainHTML(text, 0)
	}
	s := buf.String()
	s = reImg.ReplaceAllString(s, "[image: $1]")
	s = reImgBare.ReplaceAllString(s, "[image]")
	s = reChecked.ReplaceAllString(s, "[x]")
	s = reCheckbox.ReplaceAllString(s, "[ ]")
	s = reLink.ReplaceAllString(s, "<a>") // links are shown, not followed
	s = strings.ReplaceAll(s, "<table>", `<table border="1" cellspacing="0" cellpadding="8">`)
	s = strings.ReplaceAll(s, "<pre>", `<pre style="white-space: pre-wrap">`)
	s = strings.ReplaceAll(s, "\n</code></pre>", "</code></pre>") // the block's last line break shows as an empty line
	return s + note
}

// plainHTML shows text as typed: escaped, line breaks kept; clipped to max runes when max > 0.
func plainHTML(text string, max int) string {
	text = strings.TrimSpace(text)
	extra := ""
	if r := []rune(text); max > 0 && len(r) > max {
		extra = "<br><i>(" + strconv.Itoa(len(r)-max) + " more characters)</i>"
		text = string(r[:max]) + "…"
	}
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + extra
}
