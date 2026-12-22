package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thesuepster/SuepOS/spkg/internal/apt"
	"github.com/thesuepster/SuepOS/spkg/internal/flatpak"
	"github.com/thesuepster/SuepOS/spkg/internal/history"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
	"github.com/thesuepster/SuepOS/spkg/internal/ui"
)

const dpkgBase = "vlc\tamd64\tii \t1.0\tno\tno\tPlayer\n"

// fakeApp is spkg on a pretend system: vlc 1.0 installed with 2.0 available,
// and "both" on offer from APT and Flathub.
func fakeApp(t *testing.T, input string, args ...string) (*app, *run.Fake, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	policy := func(name, inst, cand string) string {
		return name + ":\n  Installed: " + inst + "\n  Candidate: " + cand + "\n  Version table:\n     " + cand + " 500\n        500 http://deb.debian.org/debian trixie/main amd64 Packages\n"
	}
	f := &run.Fake{Answers: map[string]string{
		"dpkg --print-architecture":     "amd64\n",
		"dpkg-query -W*":                dpkgBase,
		"apt-cache policy":              "",
		"apt-cache policy -- vlc":       policy("vlc", "1.0", "2.0"),
		"apt-cache policy -- both":      policy("both", "(none)", "1.0"),
		"apt-cache policy -- *":         "",
		"apt-mark*":                     "",
		"apt-get -s -q install -- both": "Inst both (1.0 Debian:13/stable [amd64])\n",
		"flatpak list*":                 "",
		"flatpak remotes*":              "flathub\n",
		"flatpak search*":               "org.x.Both\tBoth\t5\tstable\tflathub\tApp\norg.x.Only\tOnly\t6\tstable\tflathub\tApp\n",
	}}
	o, err := parse(args[0], args[1:])
	if err != nil {
		t.Fatal(err)
	}
	var out, stdout bytes.Buffer
	root := t.TempDir()
	a := &app{options: o, command: strings.Join(args, " "), out: &ui.Out{W: &out, Width: 100}, stdout: &stdout,
		in: bufio.NewReader(strings.NewReader(input)), root: root, log: &history.Log{Path: filepath.Join(root, "h.jsonl"), APTDir: root}}
	a.apt = &apt.Backend{Run: f, Unattended: o.yes, Elevate: func(c ...string) []string { return append([]string{"sudo"}, c...) }}
	a.flatpak = &flatpak.Backend{Run: f, Unattended: o.yes}
	return a, f, &out, &stdout
}

func ran(f *run.Fake, part string) bool {
	for _, c := range f.Calls {
		if strings.HasPrefix(c, "! ") && strings.Contains(c, part) {
			return true
		}
	}
	return false
}

func TestNativePackageWins(t *testing.T) {
	a, f, out, _ := fakeApp(t, "y\n", "install", "both")
	f.OnAttached = func(line string) {
		if strings.Contains(line, "install -- both") {
			f.Answers["dpkg-query -W*"] = dpkgBase + "both\tamd64\tii \t1.0\tno\tno\tX\n"
		}
	}
	if code := a.dispatch("install"); code != exitOK {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if ran(f, "flatpak install") || !ran(f, "sudo apt-get") {
		t.Errorf("calls: %q", f.Calls)
	}
	if e, _ := a.log.Own(); len(e) != 1 || e[0].Status != history.OK {
		t.Errorf("history: %+v", e)
	}
}

func TestReportsWhatReallyHappened(t *testing.T) {
	// apt-get claims success, but the package never shows up.
	a, _, out, _ := fakeApp(t, "y\n", "install", "both")
	if code := a.dispatch("install"); code != exitFailed || !strings.Contains(out.String(), "✗ both") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if e, _ := a.log.Own(); len(e) != 1 || e[0].Status != history.Failed {
		t.Errorf("history: %+v", e)
	}
}

func TestFallsBackToFlatpak(t *testing.T) {
	a, f, out, _ := fakeApp(t, "", "install", "-y", "only")
	f.OnAttached = func(line string) {
		if strings.HasPrefix(line, "flatpak install") {
			f.Answers["flatpak list*"] = "org.x.Only\tOnly\t6\tstable\tflathub\tApp\n"
		}
	}
	if code := a.dispatch("install"); code != exitOK || !ran(f, "flatpak install --system") {
		t.Errorf("exit %d, calls %q\n%s", code, f.Calls, out)
	}
}

func TestDecline(t *testing.T) {
	for _, answer := range []string{"n\n", "", "what\n"} {
		a, f, _, _ := fakeApp(t, answer, "install", "both")
		if code := a.dispatch("install"); code != exitDeclined || ran(f, "apt-get -y") {
			t.Errorf("answer %q: exit %d, calls %q", answer, code, f.Calls)
		}
	}
}

func TestExtraRemovals(t *testing.T) {
	setup := func(input string, args ...string) (int, bool, string) {
		a, f, out, _ := fakeApp(t, input, args...)
		f.Answers["apt-get -s -q install -- both"] = "Remv vlc [1.0]\nInst both (1.0 Debian:13/stable [amd64])\n"
		return a.dispatch("install"), ran(f, "apt-get -y"), out.String()
	}
	if code, did, _ := setup("\n", "install", "both"); code != exitDeclined || did {
		t.Error("just pressing Enter must not agree to a removal")
	}
	if code, did, _ := setup("", "install", "-y", "both"); code != exitFailed || did {
		t.Error("-y must not agree to a removal")
	}
	if _, did, out := setup("y\n", "install", "both"); !did || !strings.Contains(out, "REMOVES 1 package") {
		t.Errorf("an explicit yes must go ahead:\n%s", out)
	}
	if _, did, _ := setup("", "install", "-y", "--allow-removals", "both"); !did {
		t.Error("--allow-removals must go ahead")
	}
}

func TestKeptBackUpdatesAreASeparateQuestion(t *testing.T) {
	a, f, out, _ := fakeApp(t, "y\nn\n", "update", "--apt")
	f.Answers["apt-get -s -q --with-new-pkgs upgrade"] = "Inst vlc [1.0] (2.0 Debian:13/stable [amd64])\n"
	f.Answers["apt-get -s -q dist-upgrade"] = "Remv old [1]\nInst suite [1.0] (2.0 Debian:13/stable [amd64])\n"
	f.OnAttached = func(line string) {
		if strings.Contains(line, "upgrade") {
			f.Answers["dpkg-query -W*"] = strings.Replace(dpkgBase, "1.0", "2.0", 1)
		}
	}
	if code := a.dispatch("update"); code != exitOK {
		t.Errorf("exit %d\n%s", code, out)
	}
	if !ran(f, "--with-new-pkgs upgrade") || ran(f, "dist-upgrade") || !strings.Contains(out.String(), "FULL UPDATE") {
		t.Errorf("calls %q\n%s", f.Calls, out)
	}
}

func TestJSONIsClean(t *testing.T) {
	a, _, _, stdout := fakeApp(t, "", "install", "--json", "-n", "both", "nope")
	if code := a.dispatch("install"); code != exitFailed {
		t.Errorf("exit %d", code)
	}
	var v struct {
		Schema  int
		OK      bool
		Changes []struct{ Name string }
		Results []outcome
	}
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if v.Schema != Schema || v.OK || len(v.Changes) != 1 || len(v.Results) != 1 {
		t.Errorf("got %+v", v)
	}
}

func TestParse(t *testing.T) {
	o, err := parse("install", []string{"vlc", "-y", "--", "--weird"})
	if err != nil || !o.yes || len(o.names) != 2 || o.names[1] != "--weird" {
		t.Errorf("got %+v, %v", o, err)
	}
	for _, bad := range [][]string{{"search", "-y"}, {"install", "--nope"}, {"install", "--apt", "--flatpak"}} {
		if _, err := parse(bad[0], bad[1:]); err == nil {
			t.Errorf("%v should be refused", bad)
		}
	}
}
