package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestPanelLinesUp(t *testing.T) {
	var b bytes.Buffer
	o := &Out{W: &b, Color: true, Width: 60}
	o.Panel("TEST", o.Table([][]Cell{
		{{Text: "vlc", Style: Bright}, {Text: "1.0"}, {Text: strings.Repeat("long summary ", 20), Style: Dim}},
		{{Text: "日本語"}, {Text: "2.0"}, {Text: "wide"}},
	}))
	for _, l := range strings.Split(strings.TrimRight(b.String(), "\n"), "\n") {
		if width(l) != 60 {
			t.Errorf("%d columns: %q", width(l), l)
		}
	}
}

func TestCleanDropsEscapes(t *testing.T) {
	if got := Clean("a\x1b[2Jb\u009bc"); got != "a[2Jbc" {
		t.Errorf("got %q", got)
	}
}
