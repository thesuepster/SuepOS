// Package cli is spkg's command line: it turns commands into backend calls
// and shows the results.
package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/thesuepster/SuepOS/spkg/internal/apt"
	"github.com/thesuepster/SuepOS/spkg/internal/flatpak"
	"github.com/thesuepster/SuepOS/spkg/internal/history"
	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
	"github.com/thesuepster/SuepOS/spkg/internal/ui"
)

// Version is set by the Debian build from debian/changelog.
var Version = "dev"

// Schema is the version of the JSON output. It goes up when a field changes
// meaning or disappears, not when one is added.
const Schema = 1

// Exit codes.
const (
	exitOK        = 0
	exitFailed    = 1 // something didn't work, or nothing was found
	exitUsage     = 2
	exitDeclined  = 3 // you said no; nothing was changed
	exitInterrupt = 130
)

const usage = `spkg: one package manager for SuepOS (APT + Flatpak)

Usage: spkg <command> [options] [names]

Commands:
  search <words>       Find packages in every source
  info <name>          Show everything about a package
  install <names>      Install packages
  remove <names>       Remove packages
  update [names]       Refresh the lists and update everything, or just some
  clean                Remove dependencies nothing needs anymore
  history [id]         Show what was installed, updated and removed, and when
  undo [number]        Take back the last change, or go back to a snapshot
  snap                 List the snapshots made before each change
  snap new [reason]    Make one yourself; it stays until you delete it
  snap pin <number>    Keep one for good (unpin: let it be tidied away again)
  snap delete <number> Delete one
  doctor               Check that package management is healthy

Options:
  --apt, --flatpak     Use only this source (or write apt:name, flatpak:name)
  -y, --yes            Don't ask. Never agrees to removing something you
                       didn't name, unless --allow-removals is given too
  -n, --dry-run        Show what would happen and stop
  --purge              remove, clean: delete config files (and Flatpak app data) too
  --full               update: also do updates that must remove packages
  --allow-removals     With -y: accept removals you didn't ask for by name
  --all                search, history: show everything
  --fix                doctor: repair what can be repaired
  --json               Print JSON for scripts
  -h, --help           This help
  --version            Print the version

spkg runs as your normal user and asks for your password when a step needs it.
Exit codes: 0 done, 1 something failed, 2 wrong usage, 3 you said no.
`

type options struct {
	yes, dryRun, purge, full, allowRemovals, all, fix, json bool

	source pkg.Source
	names  []string
}

// flags each command accepts besides --json.
var accepts = map[string]string{
	"search":  "--apt --flatpak --all",
	"info":    "--apt --flatpak",
	"install": "--apt --flatpak --yes --dry-run --allow-removals",
	"remove":  "--apt --flatpak --yes --dry-run --allow-removals --purge",
	"update":  "--apt --flatpak --yes --dry-run --allow-removals --full",
	"clean":   "--apt --flatpak --yes --dry-run --purge",
	"history": "--all",
	"doctor":  "--fix --yes",
	"undo":    "--yes --dry-run",
	"snap":    "--yes",
}

var aliases = map[string]string{"upgrade": "update", "uninstall": "remove", "autoremove": "clean",
	"snapshots": "snap", "rollback": "undo"}

func parse(cmd string, args []string) (options, error) {
	var o options
	short := map[string]string{"-y": "--yes", "-n": "--dry-run"}
	for i, a := range args {
		if a == "--" {
			o.names = append(o.names, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			o.names = append(o.names, a)
			continue
		}
		if long, ok := short[a]; ok {
			a = long
		}
		if a != "--json" && !strings.Contains(" "+accepts[cmd]+" ", " "+a+" ") {
			return o, fmt.Errorf("spkg %s doesn't take %s", cmd, a)
		}
		switch a {
		case "--yes":
			o.yes = true
		case "--dry-run":
			o.dryRun = true
		case "--purge":
			o.purge = true
		case "--full":
			o.full = true
		case "--allow-removals":
			o.allowRemovals = true
		case "--all":
			o.all = true
		case "--fix":
			o.fix = true
		case "--json":
			o.json = true
		case "--apt", "--flatpak":
			src := pkg.Source(a[2:])
			if o.source != "" && o.source != src {
				return o, fmt.Errorf("pick one of --apt and --flatpak")
			}
			o.source = src
		}
	}
	return o, nil
}

type app struct {
	options
	command string // as typed, for the history

	out    *ui.Out   // for people
	stdout io.Writer // for JSON
	in     *bufio.Reader
	inTTY  bool

	apt     *apt.Backend
	flatpak *flatpak.Backend
	log     *history.Log
	root    string // "/" except in tests
}

// Main runs one spkg command and returns its exit code.
func Main(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return exitUsage
	}
	cmd := args[0]
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" || cmd == "help" {
			fmt.Print(usage)
			return exitOK
		}
	}
	if cmd == "--version" || cmd == "version" {
		fmt.Println("spkg " + Version)
		return exitOK
	}
	if long, ok := aliases[cmd]; ok {
		cmd = long
	}
	if _, ok := accepts[cmd]; !ok {
		fmt.Fprintf(os.Stderr, "spkg: there is no %q command. Try: spkg --help\n", cmd)
		return exitUsage
	}
	o, err := parse(cmd, args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "spkg: %v. Try: spkg --help\n", err)
		return exitUsage
	}
	if os.Geteuid() == 0 {
		fmt.Fprintf(os.Stderr, "spkg runs as your normal user, not as root. Run it without sudo:\n  spkg %s\n", strings.Join(args, " "))
		return exitUsage
	}
	log, err := history.Default()
	if err != nil {
		fmt.Fprintf(os.Stderr, "spkg: %v\n", err)
		return exitFailed
	}

	a := &app{options: o, command: strings.Join(args, " "), out: ui.New(os.Stdout), stdout: os.Stdout,
		in: bufio.NewReader(os.Stdin), inTTY: ui.IsTTY(os.Stdin), log: log, root: "/"}
	sys := run.System{}
	if o.json {
		a.out, sys.Out = ui.New(os.Stderr), os.Stderr
	}
	a.apt = &apt.Backend{Run: sys, Elevate: elevator(sys, a.inTTY), Unattended: o.yes, Fancy: a.out.TTY}
	a.flatpak = &flatpak.Backend{Run: sys, Unattended: o.yes}
	return a.dispatch(cmd)
}

func (a *app) dispatch(cmd string) int {
	needNames := map[string]bool{"search": true, "info": true, "install": true, "remove": true}
	if needNames[cmd] && len(a.names) == 0 {
		return a.wrongUsage("spkg %s needs a name, like: spkg %s vlc", cmd, cmd)
	}
	switch cmd {
	case "clean", "doctor":
		if len(a.names) > 0 {
			return a.wrongUsage("spkg %s doesn't take names", cmd)
		}
	}
	switch cmd {
	case "search":
		return a.search()
	case "info":
		return a.info()
	case "history":
		return a.history()
	case "doctor":
		return a.doctor()
	case "snap":
		return a.snap()
	}
	if a.json && !a.yes && !a.dryRun {
		return a.wrongUsage("--json can't ask questions. Add --yes or --dry-run")
	}
	switch cmd {
	case "install":
		return a.install()
	case "remove":
		return a.remove()
	case "update":
		return a.update()
	case "undo":
		return a.undo()
	}
	return a.clean()
}

func (a *app) wrongUsage(format string, args ...any) int {
	a.out.Fail(fmt.Sprintf(format, args...))
	return exitUsage
}

// elevator picks how the APT step becomes root: sudo in a terminal, pkexec
// when a graphical app started spkg. SPKG_ELEVATE overrides the choice.
func elevator(r run.Runner, tty bool) func(cmd ...string) []string {
	tool := os.Getenv("SPKG_ELEVATE")
	if tool != "sudo" && tool != "pkexec" {
		tool = "sudo"
		graphical := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != ""
		if !tty && graphical && r.Has("pkexec") {
			tool = "pkexec"
		}
	}
	return func(cmd ...string) []string { return append([]string{tool}, cmd...) }
}

// backends lists the engines this command should use, native first.
func (a *app) backends() []pkg.Backend {
	var out []pkg.Backend
	for _, b := range []pkg.Backend{a.apt, a.flatpak} {
		if (a.source == "" || a.source == b.Source()) && b.Available() {
			out = append(out, b)
		}
	}
	return out
}

func (a *app) backend(s pkg.Source) pkg.Backend {
	if s == pkg.Flatpak {
		return a.flatpak
	}
	return a.apt
}

func sourceName(s pkg.Source) string {
	if s == pkg.Flatpak {
		return "Flatpak"
	}
	return "APT"
}

func (a *app) emit(v any) {
	enc := json.NewEncoder(a.stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// confirm asks a yes/no question. No answer (end of input) means no.
func (a *app) confirm(question string, def bool) bool {
	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}
	a.out.Printf("%s %s ", a.out.Paint(ui.Bright, question), hint)
	line, err := a.in.ReadString('\n')
	if err != nil {
		a.out.Printf("\n")
		if line == "" {
			return false
		}
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	case "":
		return def
	}
	return false
}

// choose lets the user pick one of several matches; nil means none of them.
func (a *app) choose(name string, pkgs []pkg.Package) *pkg.Package {
	a.out.Header(fmt.Sprintf("Several packages match %q", name))
	var rows [][]ui.Cell
	for i, p := range pkgs {
		rows = append(rows, []ui.Cell{{Text: strconv.Itoa(i + 1), Style: ui.Accent}, {Text: p.Name, Style: ui.Bright},
			{Text: sourceName(p.Source)}, {Text: firstOf(p.Title, p.Summary), Style: ui.Dim}})
	}
	for _, l := range a.out.Table(rows) {
		a.out.Printf("  %s\n", l)
	}
	a.out.Printf("%s ", a.out.Paint(ui.Bright, "Which one? (number, or Enter for none)"))
	line, _ := a.in.ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(pkgs) {
		return nil
	}
	return &pkgs[n-1]
}

func firstOf(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	if stem, ok := strings.CutSuffix(one, "y"); ok {
		return fmt.Sprintf("%d %sies", n, stem)
	}
	return fmt.Sprintf("%d %ss", n, one)
}
