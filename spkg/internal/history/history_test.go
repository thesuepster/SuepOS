package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
)

const aptLog = `
Start-Date: 2026-12-22  10:00:00
Commandline: apt-get -y -o Spkg::Id=ab12cd34 install -- vlc
Requested-By: suep (1000)
Install: vlc:amd64 (3.0.21-10), libvlc5:amd64 (3.0.21-10, automatic)
End-Date: 2026-12-22  10:00:09

Start-Date: 2026-12-22  11:00:00
Commandline: /usr/bin/unattended-upgrade
Upgrade: openssl:amd64 (3.5.1-1, 3.5.1-1+deb13u1)
Remove: old:amd64 (1.0)
End-Date: 2026-12-22  11:00:09

Start-Date: 2026-12-22  12:00:00
Commandline: apt install broken
Install: broken:amd64 (1.0)
Error: Sub-process /usr/bin/dpkg returned an error code (1)
End-Date: 2026-12-22  12:00:09
`

func TestMergesWithAPT(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "history.log"), []byte(aptLog), 0o644); err != nil {
		t.Fatal(err)
	}
	l := &Log{Path: filepath.Join(dir, "state/history.jsonl"), APTDir: dir}
	e := Entry{ID: "ab12cd34", Start: time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local), Status: Running, PID: -1}
	if err := l.Write(e); err != nil {
		t.Fatal(err)
	}
	e.Status = OK
	if err := l.Write(e); err != nil {
		t.Fatal(err)
	}
	all, err := l.All()
	if err != nil || len(all) != 3 {
		t.Fatalf("spkg's own entry must appear once: %+v, %v", all, err)
	}
	if all[0].Status != Failed || all[1].By != "unattended-upgrades" || all[2].By != "" {
		t.Errorf("got %+v", all)
	}
	if c := all[1].Changes; len(c) != 2 || c[0].Name != "openssl" || c[0].To != "3.5.1-1+deb13u1" || c[1].Action != pkg.Remove {
		t.Errorf("got %+v", c)
	}
}

func TestInterruptedAndTornLines(t *testing.T) {
	l := &Log{Path: filepath.Join(t.TempDir(), "h.jsonl")}
	if err := l.Write(Entry{ID: "1", Status: Running, PID: 1 << 30}); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(l.Path, os.O_APPEND|os.O_WRONLY, 0)
	_, _ = f.WriteString(`{"id":"2","sta`)
	_ = f.Close()
	got, err := l.Own()
	if err != nil || len(got) != 1 || got[0].Status != Interrupted {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestSummary(t *testing.T) {
	up := func(n int) (c []pkg.Change) {
		for range n {
			c = append(c, pkg.Change{Action: pkg.Upgrade, Name: "p"})
		}
		return
	}
	for _, tc := range []struct {
		in   []pkg.Change
		want string
	}{
		{[]pkg.Change{{Action: pkg.Install, Name: "vlc", Requested: true}, {Action: pkg.Install, Name: "libvlc5"}}, "installing vlc"},
		{up(42), "updating 42 packages"},
		{append(up(2), pkg.Change{Action: pkg.Remove, Name: "old"}), "updating p, p, removing old"},
		{[]pkg.Change{{Action: pkg.Install, Name: "a", Requested: true}, {Action: pkg.Remove, Name: "b"}}, "installing a, removing b"},
		{nil, ""},
	} {
		if got := Summary(tc.in); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
