package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thesuepster/SuepOS/spkg/internal/run"
	"github.com/thesuepster/SuepOS/spkg/internal/snap"
)

const twoSnapshots = `{"ready":true,"snapshots":[
 {"number":3,"date":"2026-12-22T10:00:00Z","reason":"Before: installing htop","kind":"change","size":1200000},
 {"number":4,"date":"2026-12-22T11:00:00Z","reason":"Before: installing vlc","kind":"change","id":"x"}]}`

func put(t *testing.T, a *app, path, text string) {
	t.Helper()
	path = filepath.Join(a.root, path)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func withSnapshots(t *testing.T, a *app, f *run.Fake) {
	put(t, a, snap.Helper, "")
	f.Answers["sudo -n "+snap.Helper+" list"] = twoSnapshots
	f.Answers["sudo -n "+snap.Helper+" changes*"] = `[{"action":"remove","name":"vlc","source":"apt","from":"3.0","requested":true}]`
}

func called(f *run.Fake, part string) bool {
	return strings.Contains(strings.Join(f.Calls, "\n"), part)
}

func TestUndoTakesTheNewestChange(t *testing.T) {
	a, f, out, _ := fakeApp(t, "y\n", "undo")
	withSnapshots(t, a, f)
	f.Answers["sudo "+snap.Helper+" rollback 4"] = ""
	// The fake can't set the marker the helper leaves, so spkg must notice.
	if code := a.dispatch("undo"); code != exitFailed || !strings.Contains(out.String(), "nothing was changed") {
		t.Errorf("trusted the exit code: %d\n%s", code, out)
	}
	if !called(f, "rollback 4") || !strings.Contains(out.String(), "installing vlc") {
		t.Errorf("%q\n%s", f.Calls, out)
	}
	if e, _ := a.log.Own(); len(e) != 1 || e[0].Status != "failed" {
		t.Errorf("history: %+v", e)
	}
}

func TestUndoAsksFirst(t *testing.T) {
	a, f, out, _ := fakeApp(t, "n\n", "undo", "3")
	withSnapshots(t, a, f)
	if code := a.dispatch("undo"); code != exitDeclined || called(f, "rollback") {
		t.Errorf("%d %q", code, f.Calls)
	}
	if !strings.Contains(out.String(), "also takes back 1 later change") {
		t.Errorf("didn't mention the later change:\n%s", out)
	}
}

func TestNoChangesWhileAnUndoWaits(t *testing.T) {
	a, f, out, _ := fakeApp(t, "y\n", "install", "both")
	put(t, a, "run/spkg/undo-pending", "4 5\n")
	if code := a.dispatch("install"); code != exitFailed || called(f, "apt-get") {
		t.Errorf("%d %q", code, f.Calls)
	}
	if !strings.Contains(out.String(), "Restart first") {
		t.Error(out)
	}
}

func TestSnapshotTable(t *testing.T) {
	a, f, out, _ := fakeApp(t, "", "snap")
	withSnapshots(t, a, f)
	if code := a.dispatch("snap"); code != exitOK || !strings.Contains(out.String(), "1 MB") ||
		strings.Index(out.String(), "vlc") > strings.Index(out.String(), "htop") {
		t.Errorf("%d\n%s", code, out)
	}
	a, _, out, _ = fakeApp(t, "", "snap")
	if code := a.dispatch("snap"); code != exitOK || !strings.Contains(out.String(), "No snapshots") {
		t.Errorf("%d\n%s", code, out)
	}
}

func TestFlatpakGetsASnapshotToo(t *testing.T) {
	a, f, _, _ := fakeApp(t, "y\n", "install", "org.x.Only")
	withSnapshots(t, a, f)
	f.Answers["sudo -n "+snap.Helper+" create*"] = "5\n"
	a.dispatch("install")
	calls := strings.Join(f.Calls, "\n")
	if i, j := strings.Index(calls, " create "), strings.Index(calls, "! flatpak install"); i < 0 || j < i {
		t.Errorf("%s", calls)
	}
}
