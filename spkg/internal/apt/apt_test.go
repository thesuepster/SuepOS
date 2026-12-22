package apt

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
)

const policyOut = `vlc:
  Installed: 3.0.20-1
  Candidate: 3.0.21-10
  Version table:
     3.0.21-10 500
        500 http://deb.debian.org/debian trixie/main amd64 Packages
 *** 3.0.20-1 100
        100 /var/lib/dpkg/status
g++:
  Installed: (none)
  Candidate: 4:14.2.0-1
  Version table:
     4:14.2.0-1 500
        500 http://deb.debian.org/debian trixie/main amd64 Packages
mail-transport-agent:
  Installed: (none)
  Candidate: (none)
  Version table:
`

const reposOut = `Package files:
 100 /var/lib/dpkg/status
     release a=now
 500 https://apt.suep.org andromeda/main amd64 Packages
     release v=13,o=SuepOS,a=andromeda,n=andromeda,l=SuepOS,c=main,b=amd64
     origin apt.suep.org
 100 http://deb.debian.org/debian trixie-backports/main amd64 Packages
     release o=Debian Backports,a=stable-backports,n=trixie-backports,l=Debian Backports,c=main,b=amd64
     origin deb.debian.org
 500 http://deb.debian.org/debian-security trixie-security/main amd64 Packages
     release v=13,o=Debian,a=stable-security,n=trixie-security,l=Debian-Security,c=main,b=amd64
     origin deb.debian.org
 500 http://deb.debian.org/debian trixie/main amd64 Packages
     release v=13.2,o=Debian,a=stable,n=trixie,l=Debian,c=main,b=amd64
     origin deb.debian.org
Pinned packages:
`

func TestPolicies(t *testing.T) {
	p := parsePolicies(policyOut)
	if len(p) != 3 {
		t.Fatalf("got %d packages", len(p))
	}
	if v := p["vlc"]; v.installed != "3.0.20-1" || v.candidate != "3.0.21-10" || len(v.versions) != 2 {
		t.Errorf("vlc: %+v", v)
	}
	if v := p["g++"]; v.installed != "" || v.candidate != "4:14.2.0-1" {
		t.Errorf("g++: %+v", v)
	}
	if v := p["mail-transport-agent"]; v.candidate != "" {
		t.Errorf("virtual: %+v", v)
	}
}

func TestRepoNames(t *testing.T) {
	want := map[string]string{
		"https://apt.suep.org andromeda/main amd64 Packages":                        "SuepOS",
		"http://deb.debian.org/debian trixie-backports/main amd64 Packages":         "Debian backports",
		"http://deb.debian.org/debian-security trixie-security/main amd64 Packages": "Debian security",
		"http://deb.debian.org/debian trixie/main amd64 Packages":                   "Debian",
	}
	got := parseRepos(reposOut)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}
}

func TestSimulation(t *testing.T) {
	out := `Reading package lists...
Remv st-old [1.0]
Inst libfoo [1.0] (1.1 Debian:13.2/stable [amd64])
Inst vlc (3.0.21-10 Debian:13.2/stable [amd64]) []
Inst openssl [3.5.1-1] (3.5.1-1+deb13u1 Debian-Security:13/stable-security [amd64])
Inst spkg [3.0.0] (3.0.1 SuepOS:13/andromeda [amd64])
Inst libc6:i386 (2.41-12 Debian:13.2/stable [i386])
Conf vlc (3.0.21-10 Debian:13.2/stable [amd64])
Purg gone [2]
`
	want := []pkg.Change{
		{Action: pkg.Remove, Name: "st-old", Source: pkg.APT, From: "1.0"},
		{Action: pkg.Upgrade, Name: "libfoo", Source: pkg.APT, From: "1.0", To: "1.1", Repo: "Debian"},
		{Action: pkg.Install, Name: "vlc", Source: pkg.APT, To: "3.0.21-10", Repo: "Debian"},
		{Action: pkg.Upgrade, Name: "openssl", Source: pkg.APT, From: "3.5.1-1", To: "3.5.1-1+deb13u1", Repo: "Debian security"},
		{Action: pkg.Upgrade, Name: "spkg", Source: pkg.APT, From: "3.0.0", To: "3.0.1", Repo: "SuepOS"},
		{Action: pkg.Install, Name: "libc6:i386", Source: pkg.APT, To: "2.41-12", Repo: "Debian"},
		{Action: pkg.Purge, Name: "gone", Source: pkg.APT, From: "2"},
	}
	if got := parseSimulation(out); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestValidName(t *testing.T) {
	for _, s := range []string{"vlc", "g++", "libc6:i386", "lib32gcc-s1", "0ad"} {
		if !ValidName(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"", "-y", "--force", "a b", "vlc;ls", "org.mozilla.Firefox", "vlc=1.0", "vlc/sid", "*", "../x"} {
		if ValidName(s) {
			t.Errorf("%q should not be valid", s)
		}
	}
}

func TestSearchEscapes(t *testing.T) {
	f := &run.Fake{Answers: map[string]string{"apt-cache*": "g++ - GNU C++ compiler\nnot a result line\n"}}
	got, err := (&Backend{Run: f}).Search([]string{"g++", "a.b"})
	if err != nil || len(got) != 1 || got[0].Name != "g++" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if want := `apt-cache search -- g\+\+ a\.b`; f.Calls[0] != want {
		t.Errorf("ran %q, want %q", f.Calls[0], want)
	}
}

func dpkgLine(name, status, essential string) string {
	return strings.Join([]string{name, "amd64", status, "1.0", essential, "no", "Summary"}, "\t") + "\n"
}

func TestProtectsEssential(t *testing.T) {
	f := &run.Fake{Answers: map[string]string{
		"dpkg --print-architecture": "amd64\n",
		"dpkg-query*":               dpkgLine("dpkg", "ii ", "yes") + dpkgLine("liba", "ii ", "no"),
		"apt-get -s*":               "Remv liba [1.0]\nRemv dpkg [1.0]\n",
	}}
	b := &Backend{Run: f}
	for _, name := range []string{"dpkg", "liba"} { // named directly, or dragged along
		_, err := b.Plan(pkg.Request{Op: pkg.OpRemove, Packages: []pkg.Package{{Name: name}}})
		if !errors.Is(err, pkg.ErrProtected) {
			t.Errorf("removing %s: got %v", name, err)
		}
	}
}

func TestApplyCommand(t *testing.T) {
	f := &run.Fake{}
	b := &Backend{Run: f, Unattended: true, Elevate: func(c ...string) []string { return append([]string{"sudo"}, c...) }}
	p := &pkg.Plan{Request: pkg.Request{Op: pkg.OpInstall, Packages: []pkg.Package{{Name: "vlc"}}},
		Changes: []pkg.Change{{Action: pkg.Install, Name: "vlc"}}}
	if err := b.Apply(p, pkg.Tag{ID: "ab12", Reason: "Before: installing vlc"}); err != nil {
		t.Fatal(err)
	}
	line := f.Calls[0]
	for _, want := range []string{"! sudo env DEBIAN_FRONTEND=noninteractive apt-get -y", "Spkg::Id=ab12",
		"Spkg::Reason=Before: installing vlc", "--no-remove", "install -- vlc"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q is missing from %q", want, line)
		}
	}
	p.Changes = append(p.Changes, pkg.Change{Action: pkg.Remove, Name: "old"})
	_ = b.Apply(p, pkg.Tag{})
	if strings.Contains(f.Calls[1], "--no-remove") {
		t.Error("an approved removal must not be blocked")
	}
}

func TestInterrupted(t *testing.T) {
	root := t.TempDir()
	updates := filepath.Join(root, "var/lib/dpkg/updates")
	if err := os.MkdirAll(updates, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &run.Fake{Answers: map[string]string{"dpkg --print-architecture": "amd64\n",
		"dpkg-query*": dpkgLine("good", "ii ", "no") + dpkgLine("held", "hi ", "no") + dpkgLine("gone", "rc ", "no")}}
	b := &Backend{Run: f}
	if why, err := b.Interrupted(root); why != "" || err != nil {
		t.Errorf("healthy system: %q, %v", why, err)
	}
	f.Answers["dpkg-query*"] += dpkgLine("half", "iF ", "no")
	if why, _ := b.Interrupted(root); !strings.Contains(why, "half") {
		t.Errorf("half-configured package: %q", why)
	}
	if err := os.WriteFile(filepath.Join(updates, "0001"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if why, _ := b.Interrupted(root); !strings.Contains(why, "cut off") {
		t.Errorf("pending dpkg journal: %q", why)
	}
}

func TestParseLock(t *testing.T) {
	pid, ino, ok := parseLock("3: POSIX  ADVISORY  WRITE 1234 00:21:98765 0 EOF")
	if !ok || pid != 1234 || ino != 98765 {
		t.Errorf("got %d %d %v", pid, ino, ok)
	}
	for _, l := range []string{"", "3: -> POSIX  ADVISORY  WRITE 1234 00:21:98765 0 EOF", "4: FLOCK  ADVISORY  READ 12 00:21:5 0 EOF"} {
		if _, _, ok := parseLock(l); ok {
			t.Errorf("%q should not count", l)
		}
	}
}

func TestDescription(t *testing.T) {
	f := stanza("Package: x\nDescription: Short\n First line\n .\n  code\nHomepage: https://x\n\nPackage: y\n")
	if f["Package"] != "x" || f["Homepage"] != "https://x" {
		t.Fatalf("%v", f)
	}
	if got := description(f["Description"]); got != "First line\n\n code" {
		t.Errorf("got %q", got)
	}
}
