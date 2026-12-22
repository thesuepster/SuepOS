// Package apt is spkg's Debian package backend. It coordinates apt-get and
// never resolves dependencies itself.
package apt

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
)

// Backend implements pkg.Backend on top of APT.
type Backend struct {
	Run run.Runner
	// Elevate wraps one command so it runs as root (sudo or pkexec).
	Elevate func(cmd ...string) []string
	// Unattended answers debconf and config file questions with defaults.
	Unattended bool
	// Fancy turns on APT's own progress bar.
	Fancy bool

	arch  string
	repos map[string]string
}

func (b *Backend) Source() pkg.Source { return pkg.APT }

func (b *Backend) Available() bool { return b.Run.Has("apt-get") && b.Run.Has("dpkg-query") }

func (b *Backend) Search(terms []string) ([]pkg.Package, error) {
	args := []string{"search", "--"}
	for _, t := range terms {
		args = append(args, escape(t)) // apt-cache takes regular expressions
	}
	out, err := b.Run.Output("apt-cache", args...)
	if err != nil {
		return nil, err
	}
	return parseSearch(out), nil
}

// escape makes a POSIX extended regex that matches s literally.
func escape(s string) string { return regexp.QuoteMeta(s) }

// Fill looks up versions for all packages with one apt-cache call.
func (b *Backend) Fill(pkgs []pkg.Package) error {
	names := make([]string, len(pkgs))
	for i, p := range pkgs {
		names[i] = p.Name
	}
	pol, err := b.policies(names)
	if err != nil {
		return err
	}
	for i := range pkgs {
		b.fill(&pkgs[i], pol[pkgs[i].Name])
	}
	return nil
}

func (b *Backend) fill(p *pkg.Package, pol policy) {
	p.Installed, p.Candidate = pol.installed, pol.candidate
	p.IsInstalled = pol.installed != ""
	p.Repo = b.repoOf(pol.originsOf(pol.candidate))
}

func (b *Backend) Find(name string) ([]pkg.Package, error) {
	name = strings.TrimSuffix(name, ":"+b.nativeArch())
	if !ValidName(name) {
		return nil, nil
	}
	pol, err := b.policies([]string{name})
	if err != nil {
		return nil, err
	}
	p, ok := pol[name]
	if !ok {
		return nil, nil
	}
	res := pkg.Package{Name: name, Source: pkg.APT, Virtual: p.candidate == "" && p.installed == ""}
	b.fill(&res, p)
	return []pkg.Package{res}, nil
}

func (b *Backend) Installed() (map[string]pkg.Package, error) {
	db, err := b.database()
	if err != nil {
		return nil, err
	}
	out := make(map[string]pkg.Package, len(db))
	for name, i := range db {
		if i.ok() {
			out[name] = pkg.Package{Name: name, Source: pkg.APT, Installed: i.version, IsInstalled: true, Summary: i.summary}
		}
	}
	return out, nil
}

func (b *Backend) Info(p pkg.Package) (*pkg.Details, error) {
	d := &pkg.Details{Package: p}
	pol, err := b.policies([]string{p.Name})
	if err != nil {
		return nil, err
	}
	b.fill(&d.Package, pol[p.Name])

	// An installed package is described by dpkg, so local .debs and
	// packages gone from every repo still have full info.
	var f map[string]string
	if d.IsInstalled {
		out, err := b.Run.Output("dpkg-query", "-s", "--", p.Name)
		if err != nil {
			return nil, err
		}
		f = stanza(out)
		d.InstalledRepo = b.repoOf(pol[p.Name].originsOf(d.Installed))
		if d.InstalledRepo == "" {
			d.InstalledRepo = "local (not from a repo)"
		}
		d.Held = strings.HasPrefix(f["Status"], "hold ")
		auto, err := b.automatic(p.Name)
		if err != nil {
			return nil, err
		}
		d.Automatic = auto[p.Name]
	} else {
		out, err := b.Run.Output("apt-cache", "show", "--no-all-versions", "--", p.Name)
		if err != nil {
			return nil, err
		}
		f = stanza(out)
	}
	desc := f["Description"]
	if desc == "" {
		desc = f["Description-en"]
	}
	d.Summary, _, _ = strings.Cut(desc, "\n")
	d.Description = description(desc)
	d.Homepage, d.Section = f["Homepage"], f["Section"]
	if kb, err := strconv.ParseInt(f["Installed-Size"], 10, 64); err == nil {
		d.InstalledSize = size(kb * 1024)
	}
	return d, nil
}

func size(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d kB", n/1000)
}

// automatic says which of the names were only installed as dependencies.
func (b *Backend) automatic(names ...string) (map[string]bool, error) {
	out, err := b.Run.Output("apt-mark", append([]string{"showauto", "--"}, names...)...)
	if err != nil {
		return nil, err
	}
	res := map[string]bool{}
	for _, n := range strings.Fields(out) {
		res[n] = true
	}
	return res, nil
}

// Refresh runs `apt-get update`. Without Error-Mode=any, APT reports success
// even when a repo could not be reached.
func (b *Backend) Refresh() error {
	b.repos = nil
	return b.root("apt-get", "-q", "-o", "APT::Update::Error-Mode=any",
		"-o", "DPkg::Lock::Timeout=300", "update")
}

func (b *Backend) root(cmd ...string) error {
	c := b.Elevate(cmd...)
	return b.Run.Attached(c[0], c[1:]...)
}

func (b *Backend) simulate(args ...string) ([]pkg.Change, error) {
	out, err := b.Run.Output("apt-get", append([]string{"-s", "-q"}, args...)...)
	if err != nil {
		return nil, planError(out, err)
	}
	return parseSimulation(out), nil
}

// planError adds APT's explanation, which it prints on stdout.
func planError(out string, err error) error {
	_, why, ok := strings.Cut(out, "The following packages have unmet dependencies:\n")
	if !ok {
		return err
	}
	return fmt.Errorf("%w\n%s", err, strings.TrimRight(why, "\n"))
}

func names(pkgs []pkg.Package) []string {
	out := make([]string, len(pkgs))
	for i, p := range pkgs {
		out[i] = p.Name
	}
	return out
}

func command(req pkg.Request) []string {
	switch req.Op {
	case pkg.OpInstall:
		return append([]string{"install", "--"}, names(req.Packages)...)
	case pkg.OpRemove:
		verb := "remove"
		if req.Purge {
			verb = "purge"
		}
		return append([]string{verb, "--"}, names(req.Packages)...)
	case pkg.OpClean:
		if req.Purge {
			return []string{"--purge", "autoremove"}
		}
		return []string{"autoremove"}
	}
	switch {
	case len(req.Packages) > 0:
		return append([]string{"--only-upgrade", "install", "--"}, names(req.Packages)...)
	case req.Full:
		return []string{"dist-upgrade"}
	}
	// New dependencies are fine (every kernel update has one); removals
	// are not, and `upgrade` never does those.
	return []string{"--with-new-pkgs", "upgrade"}
}

func (b *Backend) Plan(req pkg.Request) (*pkg.Plan, error) {
	if req.Op == pkg.OpRemove {
		db, err := b.database()
		if err != nil {
			return nil, err
		}
		for _, p := range req.Packages {
			if i := db[p.Name]; i.essential && i.ok() {
				return nil, fmt.Errorf("%s is essential, and the system would stop working without it: %w", p.Name, pkg.ErrProtected)
			}
		}
	}
	changes, err := b.simulate(command(req)...)
	if err != nil {
		return nil, err
	}
	if len(changes) > 0 && req.Op != pkg.OpInstall {
		if err := b.guardEssential(changes); err != nil {
			return nil, err
		}
	}
	asked := map[string]bool{}
	for _, p := range req.Packages {
		asked[p.Name] = true
	}
	changed := map[string]bool{}
	for i := range changes {
		changes[i].Requested = asked[changes[i].Name]
		changed[changes[i].Name] = true
	}
	if req.Op == pkg.OpInstall {
		if changes, err = b.keep(req, changes, changed); err != nil {
			return nil, err
		}
		if err := b.guardEssential(changes); err != nil {
			return nil, err
		}
	}
	return &pkg.Plan{Request: req, Source: pkg.APT, Changes: changes}, nil
}

// keep adds packages that are installed already, but only as dependencies.
// Asking for one by name means `spkg clean` must not remove it later.
func (b *Backend) keep(req pkg.Request, changes []pkg.Change, changed map[string]bool) ([]pkg.Change, error) {
	var rest []pkg.Package
	for _, p := range req.Packages {
		if p.IsInstalled && !changed[p.Name] {
			rest = append(rest, p)
		}
	}
	if len(rest) == 0 {
		return changes, nil
	}
	auto, err := b.automatic(names(rest)...)
	if err != nil {
		return nil, err
	}
	for _, p := range rest {
		if auto[p.Name] {
			changes = append(changes, pkg.Change{Action: pkg.Keep, Name: p.Name, Source: pkg.APT,
				From: p.Installed, To: p.Installed, Requested: true})
		}
	}
	return changes, nil
}

func (b *Backend) guardEssential(changes []pkg.Change) error {
	removes := false
	for _, c := range changes {
		removes = removes || c.Action.Removes()
	}
	if !removes {
		return nil
	}
	db, err := b.database()
	if err != nil {
		return err
	}
	for _, c := range changes {
		if c.Action.Removes() && db[c.Name].essential && db[c.Name].ok() {
			return fmt.Errorf("this would remove %s, which the system needs to work: %w", c.Name, pkg.ErrProtected)
		}
	}
	return nil
}

// Apply runs the one apt-get command the plan previewed.
func (b *Backend) Apply(p *pkg.Plan, tag pkg.Tag) error {
	cmd := []string{"apt-get", "-y", "-q",
		"-o", "Spkg::Id=" + tag.ID, // ends up in APT's own log
		"-o", "Spkg::Reason=" + tag.Reason, // readable by APT hooks (snapshots)
		"-o", "DPkg::Lock::Timeout=300",
		"-o", "APT::Keep-Downloaded-Packages=false",
	}
	if b.Fancy {
		cmd = append(cmd, "-o", "Dpkg::Progress-Fancy=1")
	}
	if len(p.Removals()) == 0 {
		// The preview showed no removals, so make sure there are none.
		cmd = append(cmd, "--no-remove")
	}
	if b.Unattended {
		cmd = append(cmd, "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold")
		cmd = append([]string{"env", "DEBIAN_FRONTEND=noninteractive"}, cmd...)
	}
	return b.root(append(cmd, command(p.Request)...)...)
}

// ConfigLeft reports whether a package is gone but its config files remain,
// so that `spkg remove --purge` can still clean them up.
func (b *Backend) ConfigLeft(name string) bool {
	db, err := b.database()
	return err == nil && db[name].configLeft()
}

// ListsAge says how long ago the package lists were refreshed. ok is false
// when there are none, as on a fresh install.
func ListsAge(root string) (age time.Duration, ok bool) {
	dir := filepath.Join(root, "var/lib/apt/lists")
	lists, _ := filepath.Glob(filepath.Join(dir, "*_Packages*"))
	if len(lists) == 0 {
		return 0, false
	}
	var newest time.Time
	for _, p := range []string{dir, filepath.Join(dir, "partial")} {
		if st, err := os.Stat(p); err == nil && st.ModTime().After(newest) {
			newest = st.ModTime()
		}
	}
	return time.Since(newest), true
}

// Interrupted says why dpkg needs repair, or "" when it doesn't.
func (b *Backend) Interrupted(root string) (string, error) {
	pending, err := os.ReadDir(filepath.Join(root, "var/lib/dpkg/updates"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, e := range pending {
		if _, err := strconv.Atoi(e.Name()); err == nil {
			return "an earlier package operation was cut off partway", nil
		}
	}
	db, err := b.database()
	if err != nil {
		return "", err
	}
	var broken []string
	for name, i := range db {
		// Half-installed, unpacked, half-configured, or waiting on
		// triggers; or flagged as needing a reinstall.
		if len(i.status) > 2 || (len(i.status) == 2 && strings.ContainsRune("HUFWt", rune(i.status[1]))) {
			broken = append(broken, name)
		}
	}
	if len(broken) > 0 {
		return "not fully set up: " + strings.Join(sorted(broken), ", "), nil
	}
	return "", nil
}

// Repair finishes interrupted dpkg work, then fixes missing dependencies.
func (b *Backend) Repair() error {
	if err := b.root("dpkg", "--configure", "-a"); err != nil {
		// Often a missing dependency, which the next step fetches.
		if run.Interrupted(err) {
			return err
		}
	}
	return b.root("apt-get", "-q", "-y", "--no-remove", "-o", "DPkg::Lock::Timeout=300", "--fix-broken", "install")
}
