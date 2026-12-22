package snap

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
)

func TestUndoStepsBackThroughWhatIsInEffect(t *testing.T) {
	st := State{}
	for n := 1; n <= 6; n++ {
		st.Snapshots = append(st.Snapshots, Snapshot{Num: n, Kind: Change})
	}
	st.Snapshots[3].Kind = Undo // 4
	first := func() int { return st.Changes()[0].Num }
	if first() != 6 {
		t.Errorf("newest change: %d", first())
	}
	// Went back to 3, saving what was there as 4; 5 and 6 came after that.
	st.Undone = []Span{{3, 4}}
	if first() != 6 || !st.InEffect(5) || st.InEffect(3) || !st.InEffect(2) {
		t.Errorf("after an undo: %+v", st.Changes())
	}
	// Then went back to 5: next is 2, since 3 was undone before.
	st.Undone = []Span{{3, 4}, {5, 7}}
	if first() != 2 {
		t.Errorf("after two undos: %d", first())
	}
}

const hookInput = `VERSION 3
APT::Architecture=amd64
Spkg::Id=a1feed50
Spkg::Reason=Before:%20installing%20vlc

vlc - - none < 3.0 amd64 none /var/cache/apt/archives/vlc.deb
libc6 2.41-1 amd64 same < 2.41-2 amd64 same /var/cache/apt/archives/libc6.deb
old 1.0 all none > - - none **REMOVE**
vlc 3.0 amd64 none < 3.0 amd64 none **CONFIGURE**
`

func TestHookInput(t *testing.T) {
	r := parseHook(hookInput)
	if r.id != "a1feed50" || hookReason(r, false) != "Before: installing vlc" {
		t.Errorf("%+v", r)
	}
	want := []pkg.Action{pkg.Install, pkg.Upgrade, pkg.Remove}
	if len(r.changes) != 3 {
		t.Fatalf("%+v", r.changes)
	}
	for i, a := range want {
		if r.changes[i].Action != a {
			t.Errorf("%+v isn't %s", r.changes[i], a)
		}
	}
	// Plain apt says nothing about why.
	r = parseHook(strings.Replace(hookInput, "Spkg::", "Other::", -1))
	if got := hookReason(r, false); got != "Before: installing vlc, updating libc6, removing old" {
		t.Error(got)
	}
	if got := hookReason(r, true); got != "Before: automatic updates" {
		t.Error(got)
	}
	if parseHook("VERSION 3\nSpkg::Id=../x\n\n").id != "" {
		t.Error("took a bad ID")
	}
}

func TestOneSnapshotPerRun(t *testing.T) {
	uu := process{10, "5", []string{"/usr/bin/python3", "/usr/bin/unattended-upgrade"}}
	child := process{11, "6", uu.args}
	key, auto := caller([]process{{12, "7", []string{"sh", "-c", "x"}}, child, uu, {2, "1", []string{"systemd"}}})
	if key != "10-5" || !auto {
		t.Errorf("unattended-upgrades: %s %v", key, auto)
	}
	key, auto = caller([]process{{12, "7", []string{"/bin/sh", "-c", "x"}}, {9, "3", []string{"apt-get", "install", "unattended-upgrades"}}, {8, "2", []string{"fish"}}})
	if key != "9-3" {
		t.Errorf("apt-get: %s %v", key, auto)
	}
}

func TestMenuEntry(t *testing.T) {
	cfg := "menuentry 'SuepOS' {\n\tlinux\t/@/boot/vmlinuz-6.12 root=UUID=ab ro rootflags=subvol=@  quiet splash\n\techo x\n\tinitrd\t/@/boot/initrd.img-6.12\n}\n"
	s := Snapshot{Num: 12, Reason: "Before: installing Suep's $(reboot) Boötes"}
	e, err := menuEntry(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"linux /@snapshots/12/snapshot/boot/vmlinuz-6.12 root=UUID=ab ro rootflags=subvol=@snapshots/12/snapshot  quiet splash spkg.snapshot=12\n",
		"initrd /@snapshots/12/snapshot/boot/initrd.img-6.12\n", "Sueps $(reboot) Bo?tes'"} {
		if !strings.Contains(e, want) {
			t.Errorf("no %q in\n%s", want, e)
		}
	}
	if _, err := menuEntry(s, strings.ReplaceAll(cfg, "/@/", "/")); err == nil {
		t.Error("accepted a kernel outside @")
	}
}

func TestReadsWhatSnapperAndSaveWrite(t *testing.T) {
	dir := t.TempDir()
	put := func(n, text string) {
		_ = os.MkdirAll(filepath.Join(dir, n, "snapshot"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, n, "info.xml"), []byte(text), 0o644)
	}
	own, _ := xml.Marshal(info{Type: "single", Num: 10, Date: "2026-12-23 01:02:03", Description: "a & b", Cleanup: "number", Userdata: []userdata{{"kind", Undo}}})
	put("10", string(own))
	put("9", `<?xml version="1.0"?>
<snapshot><type>single</type><num>9</num><date>2026-12-23 01:00:00</date><description>x</description>
<userdata><key>kind</key><value>change</value></userdata><userdata><key>spkg</key><value>a1</value></userdata></snapshot>`)
	put("notes", "")
	_ = os.Mkdir(filepath.Join(dir, "11"), 0o755) // half made
	got, err := read(dir)
	if err != nil || len(got) != 2 || got[0].ID != "a1" || got[1].Kind != Undo || got[1].Reason != "a & b" || got[1].Date.Hour() != 1 {
		t.Errorf("%+v %v", got, err)
	}
}

func TestSizes(t *testing.T) {
	list := "ID 256 gen 9 top level 5 path @\nID 270 gen 8 top level 260 path @snapshots/3/snapshot\nID 271 gen 8 top level 260 path 4/snapshot\n"
	groups := "Qgroupid    Referenced    Exclusive   Path\n--------    ----------    ---------   ----\n0/5   16384   16384   <toplevel>\n0/270   9000   4096   @snapshots/3/snapshot\n0/271   9000   8192   @snapshots/4/snapshot\n"
	if got := parseSizes(list, groups); got[3] != 4096 || got[4] != 8192 || len(got) != 2 {
		t.Error(got)
	}
}

func TestCompare(t *testing.T) {
	now := system{map[string]string{"vlc": "3", "lib": "1", "bash": "2"}, map[string]bool{"lib": true}, map[string]string{"org.x": "b"}}
	then := system{map[string]string{"bash": "1", "old": "1"}, nil, map[string]string{"org.x": "a"}}
	var got []string
	for _, c := range compare(now, then) {
		got = append(got, string(c.Action)+" "+c.Name)
	}
	if s := strings.Join(got, ","); s != "upgrade bash,install old,upgrade org.x,remove vlc,remove lib" {
		t.Error(s)
	}
}

func TestDefaults(t *testing.T) {
	got := setDefaults("## x\nSNAPPER_CONFIGS=\"\"\n# y\nDISABLE_APT_SNAPSHOT=\"no\"\n")
	if got != "## x\nSNAPPER_CONFIGS=\"root\"\n# y\nDISABLE_APT_SNAPSHOT=\"yes\"\n" {
		t.Error(got)
	}
}

func TestPending(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "run/spkg"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "proc"), 0o755)
	if Pending(root) != nil || Booted(root) != 0 {
		t.Error("nothing was pending")
	}
	_ = os.WriteFile(filepath.Join(root, pendingFile), []byte("12 13\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "proc/cmdline"), []byte("quiet spkg.snapshot=12\n"), 0o644)
	if p := Pending(root); p == nil || p.Saved != 13 || Booted(root) != 12 {
		t.Error(p, Booted(root))
	}
}
