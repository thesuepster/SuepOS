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

func TestPaletteColors(t *testing.T) {
	a, d, ti := Accent, Dim, Title
	defer func() { Accent, Dim, Title = a, d, ti }()
	usePalette("mode=green\naccent=#33ff66\ndim=oops\n")
	if Accent != "38;2;51;255;102" || Title != "1;38;2;51;255;102" {
		t.Errorf("accent %q, title %q", Accent, Title)
	}
	if Dim != d {
		t.Errorf("a broken line changed dim to %q", Dim)
	}
}
