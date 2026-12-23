package snap

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/thesuepster/SuepOS/spkg/internal/run"
)

// The installer's btrfs layout (suepos.toml, [installer] subvolumes).
const (
	rootName  = "@"
	snapsName = "@snapshots"
	snapsDir  = "/.snapshots"

	config     = "/etc/snapper/configs/root"
	undoneFile = "var/lib/spkg/undone"
	finishFile = "var/lib/spkg/finish-undo"
	keep       = 10 // snapshots of changes; pinned and weekly ones are extra
)

// System is the running computer. Its methods need root.
type System struct {
	Run    run.Runner
	device string // the disk with @ and @snapshots
}

type mount struct{ subvolume, fstype, device string }

func mounts() (map[string]mount, error) {
	text, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	out := map[string]mount{}
	for _, line := range strings.Split(string(text), "\n") {
		a, b, ok := strings.Cut(line, " - ")
		f, g := strings.Fields(a), strings.Fields(b)
		if ok && len(f) > 4 && len(g) > 1 {
			out[f[4]] = mount{f[3], g[0], g[1]}
		}
	}
	return out, nil
}

// layout checks that the disk is set up the way the installer does it.
func (s *System) layout() error {
	m, err := mounts()
	if err != nil {
		return err
	}
	if x := m[snapsDir]; x.fstype != "btrfs" || x.subvolume != "/"+snapsName {
		return errors.New("this system wasn't installed with room for snapshots")
	} else {
		s.device = x.device
	}
	// After an undo and until the restart, the running system isn't @ anymore.
	if x := m["/"]; Booted("/") == 0 && Pending("/") == nil && (x.fstype != "btrfs" || x.subvolume != "/"+rootName) {
		return fmt.Errorf("the system isn't running from the btrfs subvolume %s", rootName)
	}
	return nil
}

func (s *System) ready() error {
	if _, err := os.Stat(config); err != nil {
		return errors.New("snapshots aren't set up on this system")
	}
	return s.layout()
}

// normal is ready, and not in a session that is about to be thrown away.
func (s *System) normal() error {
	if err := s.ready(); err != nil {
		return err
	}
	if n := Booted("/"); n > 0 {
		return fmt.Errorf("this session runs from snapshot %d. Keep it with \"spkg undo\", or restart, first", n)
	}
	if p := Pending("/"); p != nil {
		return errors.New("an undo is waiting for a restart. Restart first")
	}
	return nil
}

func (s *System) snapper(args ...string) (string, error) {
	return s.Run.Output("snapper", append([]string{"--no-dbus", "-c", "root"}, args...)...)
}

// State reads all snapshots.
func (s *System) State(sizes bool) (State, error) {
	st := State{Snapshots: []Snapshot{}, Booted: Booted("/")}
	if err := s.ready(); err != nil {
		st.Why = err.Error()
		return st, nil
	}
	var err error
	if st.Snapshots, err = read(snapsDir); err != nil {
		return st, err
	}
	st.Ready = true
	text, _ := os.ReadFile("/" + undoneFile)
	st.Undone = parseSpans(string(text))
	if sizes {
		s.sizes(st.Snapshots)
	}
	return st, nil
}

var (
	subvolLine = regexp.MustCompile(`(?m)^ID (\d+) .* path (?:(?:<FS_TREE>/)?` + snapsName + `/)?(\d+)/snapshot$`)
	qgroupLine = regexp.MustCompile(`(?m)^\s*0/(\d+)\s+\d+\s+(\d+)\b`)
)

// sizes fills in how much space deleting each snapshot would free. Without
// btrfs quotas nobody knows, and the sizes stay empty.
func (s *System) sizes(snaps []Snapshot) {
	list, err := s.Run.Output("btrfs", "subvolume", "list", snapsDir)
	if err != nil {
		return
	}
	groups, err := s.Run.Output("btrfs", "qgroup", "show", "--raw", "--sync", snapsDir)
	if err != nil {
		return
	}
	size := parseSizes(list, groups)
	for i := range snaps {
		if n, ok := size[snaps[i].Num]; ok {
			snaps[i].Size = &n
		}
	}
}

func parseSizes(list, groups string) map[int]int64 {
	exclusive := map[string]int64{}
	for _, m := range qgroupLine.FindAllStringSubmatch(groups, -1) {
		exclusive[m[1]], _ = strconv.ParseInt(m[2], 10, 64)
	}
	out := map[int]int64{}
	for _, m := range subvolLine.FindAllStringSubmatch(list, -1) {
		if n, ok := exclusive[m[1]]; ok {
			num, _ := strconv.Atoi(m[2])
			out[num] = n
		}
	}
	return out
}

// clean makes a reason fit on one line of a menu.
func clean(reason string) string {
	reason = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, reason)), " ")
	if r := []rune(reason); len(r) > 200 {
		reason = string(r[:199]) + "…"
	}
	return reason
}

func (s *System) create(kind, reason, id, runKey string) (int, error) {
	data := "kind=" + kind
	args := []string{"create", "--type", "single", "--print-number", "--description", clean(reason)}
	switch kind {
	case Change:
		args = append(args, "--cleanup-algorithm", "number")
		if id != "" {
			data += ",spkg=" + id
		}
		if runKey != "" {
			data += ",run=" + runKey
		}
	case Manual:
		data += ",pinned=yes"
	}
	out, err := s.snapper(append(args, "--userdata", data)...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// tidy prunes old snapshots and updates the boot menu.
func (s *System) tidy() error {
	_, err := s.snapper("cleanup", "number")
	return errors.Join(err, s.Menu())
}

// Menu rewrites the boot menu's list of snapshots.
func (s *System) Menu() error {
	if err := s.ready(); err != nil {
		return err
	}
	snaps, err := read(snapsDir)
	if err != nil {
		return err
	}
	return writeMenu(snapsDir, snaps)
}

// Hook runs before every dpkg call APT makes. It never stops the change:
// a missing snapshot is only reported.
func (s *System) Hook(in io.Reader, out io.Writer) {
	text, _ := io.ReadAll(in) // always, or APT gets a broken pipe
	if s.normal() != nil {
		return
	}
	r := parseHook(string(text))
	key, unattended := caller(parents("/", os.Getppid()))
	n, err := s.before(r.id, key, hookReason(r, unattended))
	if err != nil {
		fmt.Fprintf(out, "! No snapshot was made, so this can't be undone: %v\n", err)
	} else if n > 0 {
		fmt.Fprintf(out, "■ Made snapshot %d\n", n)
	}
}

// before makes the one snapshot a change gets, or returns 0 when that change
// already has it.
func (s *System) before(id, runKey, reason string) (int, error) {
	defer lock()()
	snaps, err := read(snapsDir)
	if err != nil {
		return 0, err
	}
	for _, x := range snaps {
		if (id != "" && x.ID == id) || (id == "" && runKey != "" && x.run == runKey) {
			return 0, nil
		}
	}
	n, err := s.create(Change, reason, id, runKey)
	if err != nil {
		return 0, err
	}
	return n, s.tidy()
}

// Before makes the snapshot for a change that APT's hook won't see, such as
// installing a Flatpak.
func (s *System) Before(id, reason string) (int, error) {
	if !validID.MatchString(id) {
		return 0, errors.New("not a change ID")
	}
	if err := s.normal(); err != nil {
		return 0, err
	}
	return s.before(id, "", reason)
}

// New makes a snapshot because someone asked for one. It stays until deleted.
func (s *System) New(reason string) (int, error) {
	if err := s.normal(); err != nil {
		return 0, err
	}
	defer lock()()
	if clean(reason) == "" {
		reason = "Made by hand"
	}
	n, err := s.create(Manual, reason, "", "")
	if err != nil {
		return 0, err
	}
	return n, s.Menu()
}

// Week replaces the weekly snapshot with a new one.
func (s *System) Week() error {
	if s.normal() != nil {
		return nil // nothing to do here, which is fine for a timer
	}
	defer lock()()
	n, err := s.create(Weekly, "Weekly snapshot", "", "")
	if err != nil {
		return err
	}
	snaps, err := read(snapsDir)
	if err != nil {
		return err
	}
	var errs []error
	for _, x := range snaps {
		if x.Kind == Weekly && !x.Pinned && x.Num != n {
			_, err := s.snapper("delete", strconv.Itoa(x.Num))
			errs = append(errs, err)
		}
	}
	return errors.Join(append(errs, s.tidy())...)
}

func (s *System) find(n int) (*Snapshot, error) {
	snaps, err := read(snapsDir)
	if err != nil {
		return nil, err
	}
	if x := (State{Snapshots: snaps}).Find(n); x != nil {
		return x, nil
	}
	return nil, fmt.Errorf("there is no snapshot %d", n)
}

// Pin protects a snapshot from pruning, or stops doing so.
func (s *System) Pin(n int, pin bool) error {
	if err := s.normal(); err != nil {
		return err
	}
	defer lock()()
	x, err := s.find(n)
	if err != nil {
		return err
	}
	cleanup, data := "", "pinned=yes"
	if !pin {
		data = "pinned="
		if x.Kind != Weekly {
			cleanup = "number"
		}
	}
	_, err = s.snapper("modify", "--cleanup-algorithm", cleanup, "--userdata", data, strconv.Itoa(n))
	return err
}

// Delete deletes one snapshot.
func (s *System) Delete(n int) error {
	if err := s.normal(); err != nil {
		return err
	}
	defer lock()()
	if _, err := s.find(n); err != nil {
		return err
	}
	if _, err := s.snapper("delete", strconv.Itoa(n)); err != nil {
		return err
	}
	return s.Menu()
}

// lock keeps two helpers from working on the snapshots at once. The returned
// function lets go; so does exiting.
func lock() func() {
	_ = os.MkdirAll("/run/spkg", 0o755)
	f, err := os.OpenFile("/run/spkg/lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { _ = f.Close() }
}

// openTop mounts the disk's top level, where @ and @snapshots are.
func (s *System) openTop() (dir string, done func(), err error) {
	_ = os.MkdirAll("/run/spkg", 0o755)
	if dir, err = os.MkdirTemp("/run/spkg", "top-"); err != nil {
		return "", nil, err
	}
	if err := syscall.Mount(s.device, dir, "btrfs", 0, "subvolid=5"); err != nil {
		_ = os.Remove(dir)
		return "", nil, fmt.Errorf("opening %s: %w", s.device, err)
	}
	return dir, func() {
		_ = syscall.Unmount(dir, syscall.MNT_DETACH)
		_ = os.Remove(dir)
	}, nil
}

func (s *System) btrfs(args ...string) error {
	_, err := s.Run.Output("btrfs", args...)
	return err
}

// swap exchanges two names in one step, so a power cut can't leave the disk
// without a system to start.
func swap(a, b string) error {
	pa, err := syscall.BytePtrFromString(a)
	if err != nil {
		return err
	}
	pb, err := syscall.BytePtrFromString(b)
	if err != nil {
		return err
	}
	const renameat2, atCwd, exchange = 316, -100, 2 // amd64
	cwd := atCwd
	if _, _, e := syscall.Syscall6(renameat2, uintptr(cwd), uintptr(unsafe.Pointer(pa)),
		uintptr(cwd), uintptr(unsafe.Pointer(pb)), exchange, 0); e != 0 {
		return e
	}
	return nil
}

func undoReason(x *Snapshot) string {
	if what, ok := strings.CutPrefix(x.Reason, "Before: "); ok && x.Kind == Change {
		return "Before: undoing " + what
	}
	return fmt.Sprintf("Before: going back to snapshot %d", x.Num)
}

// Rollback makes a copy of snapshot n the system, from the next start on. The
// system as it is now is saved as a snapshot first.
func (s *System) Rollback(n int) (Span, error) {
	var span Span
	if err := s.ready(); err != nil {
		return span, err
	}
	if Pending("/") != nil {
		return span, errors.New("an undo is already waiting for a restart. Restart first")
	}
	defer lock()()
	target, err := s.find(n)
	if err != nil {
		return span, err
	}
	top, done, err := s.openTop()
	if err != nil {
		return span, err
	}
	defer done()
	root, snaps, next := filepath.Join(top, rootName), filepath.Join(top, snapsName), filepath.Join(top, "@new")

	saved, err := s.save(root, snaps, undoReason(target))
	if err != nil {
		return span, fmt.Errorf("saving the system as it is now: %w", err)
	}
	span = Span{To: n, Saved: saved}

	if _, err := os.Lstat(next); err == nil { // left by one that was cut off
		if err := s.btrfs("subvolume", "delete", next); err != nil {
			return span, err
		}
	}
	if err := s.btrfs("subvolume", "snapshot", filepath.Join(snaps, strconv.Itoa(n), "snapshot"), next); err != nil {
		return span, err
	}
	old := "@undone-" + time.Now().UTC().Format("20060102-150405")
	if err := s.prepareRoot(root, next, span, old); err != nil {
		return span, errors.Join(err, s.btrfs("subvolume", "delete", next))
	}
	if err := s.btrfs("filesystem", "sync", top); err != nil {
		return span, err
	}
	if err := swap(root, next); err != nil {
		return span, errors.Join(fmt.Errorf("switching systems: %w", err), s.btrfs("subvolume", "delete", next))
	}
	// From here on the undo has happened; the rest is tidying up.
	return span, errors.Join(
		os.Rename(next, filepath.Join(top, old)),
		s.btrfs("filesystem", "sync", top),
		os.WriteFile("/"+pendingFile, []byte(fmt.Sprintf("%d %d\n", span.To, span.Saved)), 0o644),
		s.Menu())
}

// save keeps the system in root as a new snapshot. Snapper can't do this: in
// a session started from a snapshot, the system to save isn't the running one.
func (s *System) save(root, snaps, reason string) (int, error) {
	list, err := read(snaps)
	if err != nil {
		return 0, err
	}
	n := 1
	if len(list) > 0 {
		n = list[len(list)-1].Num + 1
	}
	dir := ""
	for ; ; n++ {
		dir = filepath.Join(snaps, strconv.Itoa(n))
		if err := os.Mkdir(dir, 0o755); err == nil {
			break
		} else if !errors.Is(err, os.ErrExist) {
			return 0, err
		}
	}
	text, err := xml.MarshalIndent(info{Type: "single", Num: n, Date: time.Now().UTC().Format(infoDate),
		Description: clean(reason), Cleanup: "number", Userdata: []userdata{{"kind", Undo}}}, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "info.xml"), append([]byte(xml.Header), append(text, '\n')...), 0o644)
	}
	if err == nil {
		err = s.btrfs("subvolume", "snapshot", "-r", root, filepath.Join(dir, "snapshot"))
	}
	if err != nil {
		_ = os.Remove(filepath.Join(dir, "info.xml"))
		_ = os.Remove(dir)
	}
	return n, err
}

// prepareRoot fits a copy of a snapshot out to take over from the system in
// old.
func (s *System) prepareRoot(old, next string, span Span, oldName string) error {
	// GRUB's core sits outside @ and stays as new as it is now. Modules
	// from another version won't load into it, so they stay too.
	for _, platform := range []string{"x86_64-efi", "i386-pc"} {
		from, to := filepath.Join(old, "boot/grub", platform), filepath.Join(next, "boot/grub", platform)
		if _, err := os.Stat(from); err != nil {
			continue
		}
		if err := os.RemoveAll(to); err != nil {
			return err
		}
		if _, err := s.Run.Output("cp", "-a", "--reflink=auto", "--", from, to); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(next, "var/lib/spkg"), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(next, undoneFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%d %d\n", span.To, span.Saved)
	return errors.Join(err, f.Close(), os.WriteFile(filepath.Join(next, finishFile), []byte(oldName+"\n"), 0o644))
}

// Finish runs early in the first start after an undo and deletes the old
// system, which is still there as a snapshot.
func (s *System) Finish() error {
	if Booted("/") > 0 {
		return nil
	}
	if err := s.layout(); err != nil {
		return err
	}
	top, done, err := s.openTop()
	if err != nil {
		return err
	}
	defer done()
	olds, _ := filepath.Glob(filepath.Join(top, "@undone-*"))
	var errs []error
	for _, old := range olds {
		if err := s.moveNested(top, old); err != nil {
			errs = append(errs, err)
			continue
		}
		errs = append(errs, s.btrfs("subvolume", "delete", old))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return os.Remove("/" + finishFile)
}

// moveNested brings along subvolumes inside the old system, such as
// containers. Snapshots don't include them, so they'd be lost otherwise.
func (s *System) moveNested(top, old string) error {
	out, err := s.Run.Output("btrfs", "subvolume", "list", "-o", old)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		_, path, ok := strings.Cut(line, " path ")
		if !ok {
			continue
		}
		path = strings.TrimPrefix(path, "<FS_TREE>/")
		rel, ok := strings.CutPrefix(path, filepath.Base(old)+"/")
		if !ok {
			continue
		}
		from, to := filepath.Join(top, path), filepath.Join(top, rootName, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.Remove(to); err != nil && !errors.Is(err, os.ErrNotExist) {
			to += ".before-undo" // something is there already; keep both
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	return nil
}
