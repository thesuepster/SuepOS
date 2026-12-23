// Package ui draws spkg's terminal output: ■ headers and box-drawn panels in
// the phosphor color, plain text when the output isn't a terminal.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// Style is one text style.
type Style string

const (
	Bright Style = "1"
	Good   Style = "38;2;140;200;110"
	Bad    Style = "38;2;255;95;70"
)

// These follow `suep phosphor`, and are amber without it.
var (
	Accent Style = "38;2;255;176;0"
	Dim    Style = "38;2;150;125;85"
	Title  Style = "1;" + Accent
)

const paletteFile = "/etc/suepos/palette"

func init() {
	if b, err := os.ReadFile(paletteFile); err == nil {
		usePalette(string(b))
	}
}

// usePalette takes the colors from a SuepOS palette: lines like accent=#ffb000.
func usePalette(text string) {
	for line := range strings.Lines(text) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		var r, g, b uint8
		if n, _ := fmt.Sscanf(value, "#%02x%02x%02x", &r, &g, &b); n != 3 {
			continue
		}
		c := Style(fmt.Sprintf("38;2;%d;%d;%d", r, g, b))
		switch key {
		case "accent":
			Accent, Title = c, "1;"+c
		case "dim":
			Dim = c
		}
	}
}

// Out is where output goes and what it can show.
type Out struct {
	W     io.Writer
	Color bool
	TTY   bool
	Width int
}

// New looks at the file to decide on color and width.
func New(f *os.File) *Out {
	w, tty := termWidth(f)
	if w < 40 {
		w = 100
	}
	return &Out{W: f, TTY: tty, Width: min(w, 110),
		Color: tty && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"}
}

func termWidth(f *os.File) (int, bool) {
	var ws struct{ Row, Col, X, Y uint16 }
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
	return int(ws.Col), e == 0
}

// IsTTY reports whether f is a terminal.
func IsTTY(f *os.File) bool { _, ok := termWidth(f); return ok }

// Paint applies a style.
func (o *Out) Paint(s Style, text string) string {
	if !o.Color || text == "" {
		return text
	}
	return "\x1b[" + string(s) + "m" + text + "\x1b[0m"
}

// Clean drops control characters, so nothing in a package's description can
// drive the terminal.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// width is the number of columns text takes up, ignoring styles.
func width(s string) int {
	n, esc := 0, false
	for _, r := range s {
		switch {
		case r == '\x1b':
			esc = true
		case esc:
			esc = r != 'm'
		case unicode.Is(unicode.Mn, r):
		case r >= 0x1100 && (r <= 0x115f || (r >= 0x2e80 && r <= 0xa4cf) || (r >= 0xac00 && r <= 0xd7a3) ||
			(r >= 0xf900 && r <= 0xfaff) || (r >= 0xfe30 && r <= 0xfe6f) || (r >= 0xff00 && r <= 0xff60) || r >= 0x1f300):
			n += 2
		default:
			n++
		}
	}
	return n
}

// cut shortens unstyled text to n columns.
func cut(s string, n int) string {
	if width(s) <= n {
		return s
	}
	for n > 0 && width(s) > n-1 {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s + "…"
}

func pad(s string, n int) string {
	if d := n - width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// Printf writes text as is.
func (o *Out) Printf(format string, a ...any) { fmt.Fprintf(o.W, format, a...) }

// Header prints a ■ heading.
func (o *Out) Header(text string) {
	o.Printf("%s %s\n", o.Paint(Accent, "■"), o.Paint(Title, text))
}

// Line prints one line with a colored mark in front.
func (o *Out) Line(s Style, mark, text string) {
	lines := strings.Split(Clean(text), "\n")
	o.Printf("  %s %s\n", o.Paint(s, mark), lines[0])
	for _, l := range lines[1:] {
		o.Printf("    %s\n", o.Paint(Dim, strings.TrimSpace(l)))
	}
}

func (o *Out) Success(text string) { o.Line(Good, "✓", text) }
func (o *Out) Fail(text string)    { o.Line(Bad, "✗", text) }
func (o *Out) Warn(text string)    { o.Line(Accent, "!", text) }
func (o *Out) Note(text string)    { o.Line(Dim, "·", text) }

// Panel draws lines in a box under a ■ title.
func (o *Out) Panel(title string, lines []string) {
	inner := o.Width - 4
	frame := func(s string) string { return o.Paint(Dim, s) }
	fill := max(0, inner-width(title)-3)
	o.Printf("%s%s %s %s\n", frame("╭─ "), o.Paint(Accent, "■"), o.Paint(Title, title), frame(strings.Repeat("─", fill)+"╮"))
	for _, l := range lines {
		o.Printf("%s %s %s\n", frame("│"), pad(l, inner), frame("│"))
	}
	o.Printf("%s\n", frame("╰"+strings.Repeat("─", inner+2)+"╯"))
}

// Cell is one styled table cell.
type Cell struct {
	Text  string
	Style Style
}

// Table lines columns up inside a panel's width. The last column gives way
// first when space runs out; then the widest.
func (o *Out) Table(rows [][]Cell) []string {
	if len(rows) == 0 {
		return nil
	}
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	w := make([]int, cols)
	for _, r := range rows {
		for i := range r {
			r[i].Text = strings.ReplaceAll(Clean(r[i].Text), "\n", " ")
			w[i] = max(w[i], width(r[i].Text))
		}
	}
	total := func() int {
		n := 2 * (cols - 1)
		for _, x := range w {
			n += x
		}
		return n
	}
	avail := o.Width - 4
	if over := total() - avail; over > 0 {
		w[cols-1] = max(min(w[cols-1], 12), w[cols-1]-over)
	}
	for total() > avail {
		big := 0
		for i := range w {
			if w[i] > w[big] {
				big = i
			}
		}
		if w[big] <= 6 {
			break
		}
		w[big]--
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		var b strings.Builder
		for j, c := range r {
			t := cut(c.Text, w[j])
			if c.Style != "" {
				b.WriteString(o.Paint(c.Style, t))
			} else {
				b.WriteString(t)
			}
			if j < len(r)-1 {
				b.WriteString(strings.Repeat(" ", w[j]-width(t)+2))
			}
		}
		out[i] = b.String()
	}
	return out
}

// Wrap breaks text into lines that fit a panel, keeping existing line breaks
// and the indentation of preformatted lines.
func (o *Out) Wrap(text string) []string {
	limit := o.Width - 4
	var out []string
	for _, para := range strings.Split(Clean(text), "\n") {
		indent := para[:len(para)-len(strings.TrimLeft(para, " "))]
		line := indent
		for _, word := range strings.Fields(para) {
			if width(line) > len(indent) && width(line)+1+width(word) > limit {
				out = append(out, line)
				line = indent
			}
			if width(line) > len(indent) {
				line += " "
			}
			line += cut(word, limit-len(indent))
		}
		out = append(out, line)
	}
	return out
}
