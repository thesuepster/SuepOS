package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/history"
	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
	"github.com/thesuepster/SuepOS/spkg/internal/snap"
	"github.com/thesuepster/SuepOS/spkg/internal/ui"
)

// ask runs one of the snapshot helper's harmless commands, which admins may
// use without a password.
func (a *app) ask(into any, args ...string) error {
	out, err := a.apt.Run.Output("sudo", append([]string{"-n", snap.Helper}, args...)...)
	if err != nil {
		if strings.Contains(err.Error(), "password is required") {
			return fmt.Errorf("only users who can use sudo can see snapshots")
		}
		return err
	}
	return json.Unmarshal([]byte(out), into)
}

func (a *app) hasHelper() bool {
	_, err := os.Stat(filepath.Join(a.root, snap.Helper))
	return err == nil
}

func (a *app) snapshots() (snap.State, error) {
	st := snap.State{Why: "spkg's snapshot helper isn't installed"}
	if !a.hasHelper() {
		return st, nil
	}
	err := a.ask(&st, "list")
	return st, err
}

// temporary says why changes made now wouldn't last, or "".
func (a *app) temporary() string {
	if n := snap.Booted(a.root); n > 0 {
		return fmt.Sprintf("you're running snapshot %d from the boot menu, so changes would be gone after a restart. Keep the snapshot first with: spkg undo", n)
	}
	if snap.Pending(a.root) != nil {
		return "an undo is waiting for a restart, and changes made now would be lost. Restart first"
	}
	return ""
}

// snapshotBefore makes the snapshot for changes APT isn't part of. If APT was
// part of them, there is one already and this does nothing.
func (a *app) snapshotBefore(id, reason string) {
	if !a.hasHelper() {
		return
	}
	if st, err := a.snapshots(); err != nil || !st.Ready {
		return // noteSnapshot reports it
	}
	var n int
	if err := a.ask(&n, "create", id, reason); err != nil {
		a.out.Warn(fmt.Sprintf("Couldn't make a snapshot: %v", err))
	}
}

// noteSnapshot checks that the change can be undone.
func (t *transaction) noteSnapshot() {
	st, err := t.snapshots()
	if err != nil || !st.Ready {
		return // spkg doctor says why
	}
	if s := st.For(t.id); s != nil {
		t.snapshot = s.Num
		return
	}
	for _, c := range t.changes {
		if c.Action != pkg.Keep { // nothing on disk changed for those
			t.out.Warn("No snapshot was made before this, so spkg undo can't take it back")
			return
		}
	}
}

func (a *app) snapshotCheck() check {
	st, err := a.snapshots()
	switch {
	case err != nil:
		return check{Name: "Snapshots", Status: "warn", Detail: err.Error()}
	case !st.Ready:
		return check{Name: "Snapshots", Status: "info", Detail: st.Why + ", so changes can't be undone"}
	case st.Booted > 0:
		return check{Name: "Snapshots", Status: "warn", Detail: fmt.Sprintf("running snapshot %d until the next restart", st.Booted), Fix: "to keep it: spkg undo"}
	case snap.Pending(a.root) != nil:
		return check{Name: "Snapshots", Status: "info", Detail: "an undo takes effect after a restart"}
	case len(st.Snapshots) == 0:
		return check{Name: "Snapshots", Status: "ok", Detail: "on; the first change will make one"}
	}
	last := st.Snapshots[len(st.Snapshots)-1]
	return check{Name: "Snapshots", Status: "ok", Detail: fmt.Sprintf("%s, newest %s ago", plural(len(st.Snapshots), "snapshot"), ago(time.Since(last.Date)))}
}

func number(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
	return n, err == nil && n > 0
}

func (a *app) snap() int {
	st, err := a.snapshots()
	if err != nil {
		a.out.Fail(err.Error())
		return exitFailed
	}
	if len(a.names) == 0 {
		return a.listSnapshots(st)
	}
	verb, rest := a.names[0], a.names[1:]
	if long, ok := map[string]string{"create": "new", "remove": "delete", "rm": "delete"}[verb]; ok {
		verb = long
	}
	switch verb {
	case "new", "pin", "unpin", "delete":
	default:
		return a.wrongUsage("spkg snap can't %q. Try: spkg snap, spkg snap new, spkg snap pin 3, spkg snap delete 3", verb)
	}
	if !st.Ready {
		a.out.Fail(st.Why)
		return exitFailed
	}
	if why := a.temporary(); why != "" {
		a.out.Fail(why)
		return exitFailed
	}
	if verb == "new" {
		return a.changeSnapshots([]string{"new", strings.Join(rest, " ")}, "Made a snapshot. It stays until you delete it")
	}
	if len(rest) == 0 {
		return a.wrongUsage("spkg snap %s needs a number, like: spkg snap %s 3", verb, verb)
	}
	var picked []snap.Snapshot
	for _, r := range rest {
		n, ok := number(r)
		if !ok {
			return a.wrongUsage("%q isn't a snapshot number. See them with: spkg snap", r)
		}
		s := st.Find(n)
		if s == nil {
			a.out.Fail(fmt.Sprintf("There is no snapshot %d. See them with: spkg snap", n))
			return exitFailed
		}
		picked = append(picked, *s)
	}
	if verb == "delete" && !a.yes {
		if a.json {
			return a.wrongUsage("--json can't ask questions. Add --yes")
		}
		a.out.Panel("DELETE", a.snapshotTable(st, picked))
		if !a.confirm("Delete for good?", false) {
			a.out.Note("Nothing was changed.")
			return exitDeclined
		}
	}
	past := map[string]string{"pin": "Pinned", "unpin": "Unpinned", "delete": "Deleted"}[verb]
	for _, s := range picked {
		if code := a.changeSnapshots([]string{verb, strconv.Itoa(s.Num)}, fmt.Sprintf("%s snapshot %d", past, s.Num)); code != exitOK {
			return code
		}
	}
	return exitOK
}

func (a *app) changeSnapshots(args []string, success string) int {
	cmd := a.apt.Elevate(append([]string{snap.Helper}, args...)...)
	if err := a.quietly(cmd); err != nil {
		if run.Interrupted(err) {
			return exitInterrupt
		}
		a.out.Fail(fmt.Sprintf("That didn't work: %v", err))
		return exitFailed
	}
	if a.json {
		a.emit(map[string]any{"schema": Schema, "ok": true})
	}
	a.out.Success(success)
	return exitOK
}

// quietly runs an elevated command and keeps its output to itself. sudo asks
// for the password on the terminal directly.
func (a *app) quietly(cmd []string) error {
	_, err := a.apt.Run.Output(cmd[0], cmd[1:]...)
	return err
}

func (a *app) snapshotTable(st snap.State, snaps []snap.Snapshot) []string {
	var rows [][]ui.Cell
	for i := len(snaps) - 1; i >= 0; i-- {
		s := snaps[i]
		size, note := "", ""
		if s.Size != nil {
			size = diskSize(*s.Size)
		}
		switch {
		case s.Num == st.Booted:
			note = "running now"
		case s.Pinned:
			note = "pinned"
		case s.Kind == snap.Change && !st.InEffect(s.Num):
			note = "undone"
		}
		rows = append(rows, []ui.Cell{{Text: strconv.Itoa(s.Num), Style: ui.Accent}, {Text: when(s.Date), Style: ui.Dim},
			{Text: firstOf(s.Reason, "(no reason given)"), Style: ui.Bright}, {Text: size}, {Text: note, Style: ui.Dim}})
	}
	return a.out.Table(rows)
}

func diskSize(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d kB", n/1000)
}

func (a *app) listSnapshots(st snap.State) int {
	pending := snap.Pending(a.root)
	if a.json {
		if st.Snapshots == nil {
			st.Snapshots = []snap.Snapshot{}
		}
		a.emit(struct {
			Schema int `json:"schema"`
			snap.State
			Pending *snap.Span `json:"pending,omitempty"`
		}{Schema, st, pending})
		return exitOK
	}
	switch {
	case !st.Ready:
		a.out.Note("No snapshots: " + st.Why + ".")
		return exitOK
	case len(st.Snapshots) == 0:
		a.out.Note("No snapshots yet. One is made before every install, update and removal.")
		return exitOK
	}
	a.out.Panel("SNAPSHOTS", a.snapshotTable(st, st.Snapshots))
	switch {
	case pending != nil:
		a.out.Warn(fmt.Sprintf("Going back to snapshot %d at the next restart.", pending.To))
	case st.Booted > 0:
		a.out.Warn(fmt.Sprintf("You're running snapshot %d until the next restart. To keep it: spkg undo", st.Booted))
	default:
		a.out.Note("Take back the last change with: spkg undo. Go further back with: spkg undo <number>")
	}
	return exitOK
}

// undo goes back to the snapshot before the last change, or to a chosen one.
func (a *app) undo() int {
	fail := func(format string, args ...any) int {
		a.out.Fail(fmt.Sprintf(format, args...))
		return exitFailed
	}
	if len(a.names) > 1 {
		return a.wrongUsage("spkg undo takes one snapshot number at most")
	}
	st, err := a.snapshots()
	switch {
	case err != nil:
		return fail("%v", err)
	case !st.Ready:
		return fail("Can't undo: %s", st.Why)
	}
	if p := snap.Pending(a.root); p != nil {
		return fail("Going back to snapshot %d is already set up. Restart to finish it.", p.To)
	}
	target := (*snap.Snapshot)(nil)
	switch {
	case len(a.names) == 1:
		n, ok := number(a.names[0])
		if !ok {
			return a.wrongUsage("%q isn't a snapshot number. See them with: spkg snap", a.names[0])
		}
		if target = st.Find(n); target == nil {
			return fail("There is no snapshot %d. See them with: spkg snap", n)
		}
	case st.Booted > 0:
		if target = st.Find(st.Booted); target == nil {
			return fail("Snapshot %d, which you're running, was deleted. Restart and pick another", st.Booted)
		}
	default:
		c := st.Changes()
		if len(c) == 0 {
			return fail("There's no change to undo. Older snapshots, if any: spkg snap")
		}
		target = &c[0]
	}
	if !a.dryRun && st.Booted == 0 && !a.waitForLock() {
		return fail("APT is still busy; nothing was changed")
	}
	changes := []pkg.Change{}
	if err := a.ask(&changes, "changes", strconv.Itoa(target.Num)); err != nil {
		return fail("Couldn't compare the system with snapshot %d: %v", target.Num, err)
	}
	a.previewUndo(st, target, changes)
	if a.dryRun {
		if a.json {
			a.emit(map[string]any{"schema": Schema, "ok": true, "dry_run": true, "snapshot": target, "changes": changes})
		}
		return exitOK
	}
	question := "Go back?"
	if st.Booted == target.Num {
		question = "Keep this snapshot as your system?"
	}
	if !a.yes && !a.confirm(question, true) {
		a.out.Note("Nothing was changed.")
		return exitDeclined
	}

	entry := history.Entry{ID: history.NewID(), Start: time.Now(), Command: a.command,
		Reason: fmt.Sprintf("Going back to snapshot %d", target.Num), Status: history.Running, Changes: changes, PID: os.Getpid()}
	record := func() {
		if err := a.log.Write(entry); err != nil {
			a.out.Warn(fmt.Sprintf("Couldn't write to the history: %v", err))
		}
	}
	record()
	cmd := a.apt.Elevate(snap.Helper, "rollback", strconv.Itoa(target.Num))
	err = a.quietly(cmd)
	p := snap.Pending(a.root)
	end := time.Now()
	entry.End, entry.PID, entry.Status = &end, 0, history.OK
	if err != nil {
		entry.Errors = []string{err.Error()}
		entry.Status = history.Partial
	}
	if p == nil {
		entry.Status, entry.Changes = history.Failed, nil
	}
	record()
	if p == nil {
		return fail("The undo didn't go through, and nothing was changed: %v", err)
	}
	if err != nil {
		a.out.Warn(fmt.Sprintf("The undo is set up, but something was left untidy: %v", err))
	}
	if a.json {
		a.emit(map[string]any{"schema": Schema, "ok": true, "id": entry.ID, "snapshot": target, "saved": p.Saved, "changes": changes, "restart_needed": true})
		return exitOK
	}
	a.out.Success("Ready. Restart to finish; until then, everything stays as it is now")
	a.out.Note(fmt.Sprintf("Changed your mind afterwards? Snapshot %d is the system as it is now: spkg undo %d", p.Saved, p.Saved))
	if !a.yes && a.inTTY && a.confirm("Restart now?", false) {
		if err := a.apt.Run.Attached("systemctl", "reboot"); err != nil {
			return fail("Couldn't restart: %v", err)
		}
	}
	return exitOK
}

const undoListLimit = 15

func (a *app) previewUndo(st snap.State, target *snap.Snapshot, changes []pkg.Change) {
	lines := a.out.Wrap(fmt.Sprintf("Back to snapshot %d, %s", target.Num, when(target.Date)))
	lines = append(lines, a.out.Wrap(firstOf(target.Reason, "(no reason given)"))...)
	var later []string
	for _, s := range st.Changes() {
		if s.Num > target.Num {
			later = append(later, "  "+s.Reason)
		}
	}
	if len(later) > 0 && st.InEffect(target.Num) {
		lines = append(lines, "", a.out.Paint(ui.Accent, "This also takes back "+plural(len(later), "later change")+":"))
		for _, l := range later {
			lines = append(lines, a.out.Wrap(l)...)
		}
	}
	lines = append(lines, "")
	var main []pkg.Change
	deps := 0
	for _, c := range changes {
		if c.Requested && len(main) < undoListLimit {
			main = append(main, c)
		} else {
			deps++
		}
	}
	lines = append(lines, a.changeTable(main)...)
	switch {
	case len(changes) == 0:
		lines = append(lines, "The same packages are installed; only other system files differ.")
	case deps > 0 && len(main) > 0:
		lines = append(lines, fmt.Sprintf("and %s", plural(deps, "other package")))
	case deps > 0:
		lines = append(lines, plural(deps, "package")+" that came along as dependencies")
	}
	a.out.Panel("UNDO", lines)
	a.out.Note("Your files in /home stay as they are. Everything else on the system goes back, including settings in /etc.")
}
