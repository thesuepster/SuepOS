package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/apt"
	"github.com/thesuepster/SuepOS/spkg/internal/history"
	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
	"github.com/thesuepster/SuepOS/spkg/internal/ui"
)

// outcome is how one package fared.
type outcome struct {
	Name   string     `json:"name"`
	Source pkg.Source `json:"source,omitempty"`
	Status string     `json:"status"` // done, unchanged, failed or skipped
	Detail string     `json:"detail,omitempty"`

	shown bool // already told the user, before asking to go ahead
}

const (
	done      = "done"
	unchanged = "unchanged"
	failed    = "failed"
	skipped   = "skipped"
)

// transaction is one install, remove, update or clean from start to finish.
type transaction struct {
	*app
	plans    []*pkg.Plan
	changes  []pkg.Change // what will happen or, once applied, did happen
	outcomes []outcome
	keptBack []pkg.Change
	id       string
	declined bool
	stopped  bool // Ctrl+C
	snapshot int  // the one made before it, if any
}

func (t *transaction) add(name string, src pkg.Source, status, detail string) {
	t.outcomes = append(t.outcomes, outcome{Name: name, Source: src, Status: status, Detail: detail})
}

func (t *transaction) addPlan(b pkg.Backend, req pkg.Request) *pkg.Plan {
	p, err := b.Plan(req)
	if err != nil {
		if len(req.Packages) == 0 {
			t.add(sourceName(b.Source()), b.Source(), failed, err.Error())
		}
		for _, x := range req.Packages {
			t.add(x.Name, b.Source(), failed, err.Error())
		}
		return nil
	}
	if !p.Empty() {
		t.plans = append(t.plans, p)
	}
	return p
}

// splitSource reads "apt:name" and "flatpak:name". Debian's own "name:i386"
// is left alone.
func splitSource(name string, def pkg.Source) (string, pkg.Source) {
	for _, s := range []pkg.Source{pkg.APT, pkg.Flatpak} {
		if rest, ok := strings.CutPrefix(name, string(s)+":"); ok {
			return rest, s
		}
	}
	return name, def
}

// prepare makes sure APT can be used: nobody else holds its lock, and no
// earlier run was cut off halfway.
func (t *transaction) prepare() bool {
	a := t.app
	if a.dryRun {
		return true
	}
	if why := a.temporary(); why != "" {
		t.add("spkg", "", failed, why)
		return false
	}
	if a.source == pkg.Flatpak {
		return true
	}
	stop := func(why string) bool {
		t.add("APT", pkg.APT, failed, why)
		return false
	}
	if !a.waitForLock() {
		return stop(fmt.Sprintf("still locked after %d minutes; nothing was changed", int(lockPatience.Minutes())))
	}
	why, err := a.apt.Interrupted(a.root)
	if err != nil {
		return stop(err.Error())
	}
	if why == "" {
		return true
	}
	a.out.Warn("APT needs a repair first: " + why)
	if !a.yes && !a.confirm("Repair it now?", true) {
		return stop("needs a repair before anything else can change")
	}
	if err := a.apt.Repair(); err != nil {
		return stop(fmt.Sprintf("the repair didn't work: %v", err))
	}
	if why, err := a.apt.Interrupted(a.root); err != nil || why != "" {
		return stop("still needs a repair: " + why)
	}
	a.out.Success("Repaired")
	return true
}

const lockPatience = 15 * time.Minute

func (a *app) waitForLock() bool {
	h := apt.LockHolder(a.root)
	if h == nil {
		return true
	}
	a.out.Warn(fmt.Sprintf("%s (process %d) is using APT right now. Waiting for it to finish; Ctrl+C to stop waiting.", h.Name, h.PID))
	for start := time.Now(); time.Since(start) < lockPatience; {
		time.Sleep(time.Second)
		if apt.LockHolder(a.root) == nil {
			return true
		}
	}
	return false
}

const staleLists = 7 * 24 * time.Hour

// freshen downloads package lists when there are none or they're old, since
// an install from stale lists tends to fail with "404 not found".
func (a *app) freshen() {
	if a.dryRun || a.source == pkg.Flatpak {
		return
	}
	age, ok := apt.ListsAge(a.root)
	if ok && age < staleLists {
		return
	}
	a.out.Header("Refreshing the package lists")
	if err := a.apt.Refresh(); err != nil {
		a.out.Warn(fmt.Sprintf("Some lists couldn't be refreshed: %v", err))
	}
}

func (a *app) install() int {
	t := &transaction{app: a}
	if !t.prepare() {
		return t.finish()
	}
	a.freshen()
	want := map[pkg.Source][]pkg.Package{}
	for _, name := range a.names {
		p := t.pick(name, func(b pkg.Backend, n string) ([]pkg.Package, error) { return b.Find(n) })
		if p != nil && !contains(want[p.Source], p.Name) {
			want[p.Source] = append(want[p.Source], *p)
		}
	}
	for _, b := range []pkg.Backend{a.apt, a.flatpak} {
		pkgs := want[b.Source()]
		if len(pkgs) == 0 {
			continue
		}
		plan := t.addPlan(b, pkg.Request{Op: pkg.OpInstall, Packages: pkgs})
		if plan == nil {
			continue
		}
		for _, p := range pkgs {
			if !changesName(plan.Changes, p.Name) {
				t.add(p.Name, p.Source, unchanged, strings.TrimSpace("already installed "+p.Installed))
			}
		}
	}
	return t.carryOut("INSTALL")
}

func contains(pkgs []pkg.Package, name string) bool {
	return slices.ContainsFunc(pkgs, func(p pkg.Package) bool { return p.Name == name })
}

func changesName(c []pkg.Change, name string) bool {
	return slices.ContainsFunc(c, func(c pkg.Change) bool { return c.Name == name })
}

// pick turns a name into one package. The native package wins; Flatpak is
// asked only when APT has nothing by that name.
func (t *transaction) pick(name string, find func(pkg.Backend, string) ([]pkg.Package, error)) *pkg.Package {
	want, source := splitSource(name, t.source)
	var trouble []string
	virtual := false
	for _, b := range t.backends() {
		if source != "" && b.Source() != source {
			continue
		}
		hits, err := find(b, want)
		if err != nil {
			trouble = append(trouble, fmt.Sprintf("%s: %v", sourceName(b.Source()), err))
			continue
		}
		hits = slices.DeleteFunc(hits, func(p pkg.Package) bool {
			virtual = virtual || p.Virtual
			return p.Virtual
		})
		switch {
		case len(hits) == 1:
			return &hits[0]
		case len(hits) > 1:
			if t.yes || t.dryRun {
				var ids []string
				for _, h := range hits {
					ids = append(ids, string(h.Source)+":"+h.Name)
				}
				t.add(want, b.Source(), failed, "matches several packages, so name one: "+strings.Join(ids, ", "))
				return nil
			}
			p := t.choose(want, hits)
			if p == nil {
				t.add(want, b.Source(), skipped, "none chosen")
			}
			return p
		}
	}
	switch {
	case len(trouble) > 0:
		t.add(want, source, failed, strings.Join(trouble, "\n"))
	case source == pkg.Flatpak && !t.flatpak.Available():
		t.add(want, source, failed, "Flatpak isn't installed")
	case virtual:
		t.add(want, source, failed, "is only a name that other packages provide. Try: spkg search "+want)
	default:
		t.add(want, source, failed, "not found. Try: spkg search "+want)
	}
	return nil
}

func (a *app) remove() int {
	t := &transaction{app: a}
	if !t.prepare() {
		return t.finish()
	}
	var native map[string]pkg.Package
	want := map[pkg.Source][]pkg.Package{}
	for _, name := range a.names {
		short, source := splitSource(name, a.source)
		var hits []pkg.Package
		if source != pkg.Flatpak {
			if native == nil {
				var err error
				if native, err = a.apt.Installed(); err != nil {
					t.add(short, pkg.APT, failed, err.Error())
					return t.finish()
				}
			}
			if p, ok := native[short]; ok {
				hits = append(hits, p)
			} else if a.purge && a.apt.ConfigLeft(short) {
				hits = append(hits, pkg.Package{Name: short, Source: pkg.APT})
			}
		}
		if source != pkg.APT && a.flatpak.Available() {
			apps, err := a.flatpak.FindInstalled(short)
			if err != nil {
				t.add(short, pkg.Flatpak, failed, err.Error())
				continue
			}
			hits = append(hits, apps...)
		}
		// Removing the wrong one is worse than asking, so here a name
		// that exists in both sources is never settled silently.
		p := t.only(short, hits)
		if p != nil && !contains(want[p.Source], p.Name) {
			want[p.Source] = append(want[p.Source], *p)
		}
	}
	for _, b := range []pkg.Backend{a.apt, a.flatpak} {
		if pkgs := want[b.Source()]; len(pkgs) > 0 {
			t.addPlan(b, pkg.Request{Op: pkg.OpRemove, Packages: pkgs, Purge: a.purge})
		}
	}
	return t.carryOut("REMOVE")
}

func (t *transaction) only(name string, hits []pkg.Package) *pkg.Package {
	switch {
	case len(hits) == 0:
		t.add(name, "", failed, "isn't installed")
		return nil
	case len(hits) == 1:
		return &hits[0]
	case t.yes || t.dryRun:
		var ids []string
		for _, h := range hits {
			ids = append(ids, string(h.Source)+":"+h.Name)
		}
		t.add(name, "", failed, "is installed more than once, so name one: "+strings.Join(ids, ", "))
		return nil
	}
	p := t.choose(name, hits)
	if p == nil {
		t.add(name, "", skipped, "none chosen")
	}
	return p
}

func (a *app) update() int {
	t := &transaction{app: a}
	if len(a.names) == 1 && a.names[0] == "all" { // spkg v2 habit
		a.names = nil
	}
	if !t.prepare() {
		return t.finish()
	}
	if a.dryRun {
		if age, ok := apt.ListsAge(a.root); ok && a.source != pkg.Flatpak {
			a.out.Note(fmt.Sprintf("Using the package lists from %s ago.", ago(age)))
		}
	} else {
		a.out.Header("Refreshing the package lists")
		for _, b := range a.backends() {
			if err := b.Refresh(); err != nil {
				if run.Interrupted(err) {
					t.stopped = true
					return t.finish()
				}
				t.add(sourceName(b.Source())+" lists", b.Source(), failed, "couldn't refresh all of them, so some updates may be missing\n"+err.Error())
			}
		}
	}

	want := map[pkg.Source][]pkg.Package{}
	for _, name := range a.names {
		p := t.pick(name, func(b pkg.Backend, n string) ([]pkg.Package, error) {
			if b.Source() == pkg.Flatpak {
				return a.flatpak.FindInstalled(n)
			}
			hits, err := b.Find(n)
			return slices.DeleteFunc(hits, func(p pkg.Package) bool { return !p.IsInstalled }), err
		})
		if p == nil {
			last := &t.outcomes[len(t.outcomes)-1]
			if strings.HasPrefix(last.Detail, "not found") {
				last.Detail = "isn't installed"
			}
			continue
		}
		want[p.Source] = append(want[p.Source], *p)
	}
	for _, b := range a.backends() {
		pkgs := want[b.Source()]
		if len(a.names) > 0 && len(pkgs) == 0 {
			continue
		}
		plan := t.addPlan(b, pkg.Request{Op: pkg.OpUpdate, Packages: pkgs, Full: a.full})
		if plan == nil {
			continue
		}
		for _, p := range pkgs {
			if !changesName(plan.Changes, p.Name) {
				t.add(p.Name, p.Source, unchanged, strings.TrimSpace("already up to date "+p.Installed))
			}
		}
	}
	whole := len(a.names) == 0 && !a.full && a.source != pkg.Flatpak
	if whole && len(t.plans) == 0 {
		t.findKeptBack(nil)
		if len(t.keptBack) == 0 || a.yes || a.dryRun {
			return t.finish()
		}
		return t.offerFull()
	}
	if whole {
		var safe []pkg.Change
		for _, p := range t.plans {
			if p.Source == pkg.APT {
				safe = p.Changes
			}
		}
		t.findKeptBack(safe)
	}
	code := t.carryOut("UPDATE")
	if len(t.keptBack) == 0 || a.yes || a.dryRun || t.declined || t.stopped {
		return code
	}
	second := &transaction{app: a}
	second.findKeptBack(nil) // the first round may have changed what's needed
	if len(second.keptBack) == 0 {
		return code
	}
	return max(code, second.offerFull())
}

// findKeptBack looks for updates the safe upgrade leaves out because they
// need packages removed.
func (t *transaction) findKeptBack(safe []pkg.Change) {
	full, err := t.apt.Plan(pkg.Request{Op: pkg.OpUpdate, Full: true})
	if err != nil {
		t.out.Warn(fmt.Sprintf("Couldn't check for updates that need removals: %v", err))
		return
	}
	for _, c := range full.Changes {
		if !changesName(safe, c.Name) {
			t.keptBack = append(t.keptBack, c)
		}
	}
}

// offerFull shows the updates that need removals and does them if told to.
func (t *transaction) offerFull() int {
	t.keptBack = nil
	t.out.Warn("More updates are waiting, but they need packages removed or replaced.")
	t.addPlan(t.apt, pkg.Request{Op: pkg.OpUpdate, Full: true})
	code := t.carryOut("FULL UPDATE")
	if t.declined {
		return exitOK // leaving these for later is fine
	}
	return code
}

func (a *app) clean() int {
	t := &transaction{app: a}
	if !t.prepare() {
		return t.finish()
	}
	if a.source != pkg.APT && a.flatpak.Available() {
		if a.dryRun {
			a.out.Note("Flatpak can't preview this, so its unused runtimes aren't listed here.")
		} else {
			a.out.Header("Flatpak runtimes no app uses")
			if err := a.flatpak.CleanUnused(); err != nil {
				t.stopped = run.Interrupted(err)
				t.add("Flatpak", pkg.Flatpak, failed, err.Error())
			}
		}
	}
	if a.source != pkg.Flatpak && !t.stopped {
		t.addPlan(a.apt, pkg.Request{Op: pkg.OpClean, Purge: a.purge})
	}
	return t.carryOut("CLEAN")
}

var actionLook = map[pkg.Action]struct {
	mark  string
	style ui.Style
}{
	pkg.Install: {"+", ui.Good},
	pkg.Upgrade: {"↑", ui.Accent},
	pkg.Remove:  {"-", ui.Bad},
	pkg.Purge:   {"-", ui.Bad},
	pkg.Keep:    {"=", ui.Dim},
}

func (a *app) changeTable(changes []pkg.Change) []string {
	var rows [][]ui.Cell
	for _, c := range changes {
		ver := firstOf(c.To, c.From)
		if c.Action == pkg.Upgrade && c.From != "" && c.To != "" && c.From != c.To {
			ver = c.From + " → " + c.To
		}
		note := repoName(pkg.Package{Source: c.Source, Repo: c.Repo})
		switch {
		case c.Action == pkg.Keep:
			note = "already here as a dependency; now kept for good"
		case c.Action == pkg.Purge && c.Source == pkg.Flatpak:
			note = "and its data in ~/.var/app"
		case c.Action == pkg.Purge:
			note = "and its config files"
		case c.Action == pkg.Remove:
			note = ""
		case c.Repo == "":
			note = ""
		}
		name := c.Name
		if c.Title != "" {
			name = c.Title + " (" + c.Name + ")"
		}
		look := actionLook[c.Action]
		rows = append(rows, []ui.Cell{{Text: look.mark, Style: look.style}, {Text: name, Style: ui.Bright}, {Text: ver}, {Text: note, Style: ui.Dim}})
	}
	return a.out.Table(rows)
}

// preview shows what's about to happen. Removals and named packages always
// get their own line; dependencies are only listed by name.
func (t *transaction) preview(title string) {
	var main, gone []pkg.Change
	var deps []string
	for _, c := range t.changes {
		switch {
		case c.Action.Removes() && !c.Requested && title != "CLEAN":
			gone = append(gone, c)
		case c.Action == pkg.Install && !c.Requested:
			deps = append(deps, c.Name)
		default:
			main = append(main, c)
		}
	}
	lines := t.changeTable(main)
	if len(deps) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, t.out.Wrap(fmt.Sprintf("Along with %s: %s", plural(len(deps), "new dependency"), strings.Join(deps, ", ")))...)
	}
	if len(gone) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, t.out.Paint(ui.Bad, fmt.Sprintf("This also REMOVES %s:", plural(len(gone), "package"))))
		lines = append(lines, t.changeTable(gone)...)
	}
	t.out.Panel(title, lines)
	if len(t.keptBack) > 0 {
		t.noteKeptBack()
	}
}

func (t *transaction) noteKeptBack() {
	t.out.Note(fmt.Sprintf("Left out for now: %s that need packages removed or replaced. See them with: spkg update --full --dry-run", plural(len(t.keptBack), "change")))
}

// carryOut previews, asks, applies and reports.
func (t *transaction) carryOut(title string) int {
	extra := 0
	for _, p := range t.plans {
		t.changes = append(t.changes, p.Changes...)
		if p.Op != pkg.OpClean {
			extra += len(p.ExtraRemovals())
		}
	}
	if len(t.changes) == 0 {
		return t.finish()
	}
	t.preview(title)
	if t.dryRun {
		return t.finish()
	}
	for i := range t.outcomes {
		if o := &t.outcomes[i]; o.Status == failed {
			t.out.Fail(o.Name + ": " + o.Detail)
			o.shown = true
		}
	}
	switch {
	case t.yes && extra > 0 && !t.allowRemovals:
		for _, p := range t.plans {
			for _, c := range p.Changes {
				t.add(c.Name, c.Source, skipped, "")
			}
		}
		t.changes = nil
		t.add("spkg", "", failed, fmt.Sprintf("--yes doesn't cover removing %s you didn't name. Add --allow-removals to accept that", plural(extra, "package")))
		return t.finish()
	case t.yes:
	case extra > 0:
		t.declined = !t.confirm(fmt.Sprintf("Remove %s you didn't name, and go ahead?", plural(extra, "package")), false)
	default:
		t.declined = !t.confirm("Go ahead?", true)
	}
	if t.declined {
		t.changes = nil
		t.out.Note("Nothing was changed.")
		return exitDeclined
	}
	t.apply()
	return t.finish()
}

func (t *transaction) apply() {
	t.id = history.NewID()
	entry := history.Entry{ID: t.id, Start: time.Now(), Command: t.command, Reason: "Before: " + history.Summary(t.changes),
		Status: history.Running, Changes: t.changes, PID: os.Getpid()}
	if err := t.log.Write(entry); err != nil {
		t.out.Warn(fmt.Sprintf("Couldn't write to the history: %v", err))
	}
	var happened []pkg.Change
	for _, p := range t.plans {
		if t.stopped {
			for _, c := range p.Changes {
				t.add(c.Name, c.Source, skipped, "stopped before this one")
			}
			continue
		}
		if p.Source == pkg.Flatpak { // APT's hook makes its own
			t.app.snapshotBefore(t.id, entry.Reason)
		}
		err := t.backend(p.Source).Apply(p, pkg.Tag{ID: t.id, Reason: entry.Reason})
		ok := t.check(p, err)
		happened = append(happened, ok...)
		if err != nil {
			entry.Errors = append(entry.Errors, err.Error())
			t.stopped = t.stopped || run.Interrupted(err)
		}
	}
	bad := len(entry.Errors) > 0
	for _, o := range t.outcomes {
		if o.Status == failed {
			bad = true
			entry.Errors = append(entry.Errors, o.Name+": "+o.Detail)
		}
	}
	end := time.Now()
	entry.End, entry.Changes, entry.PID = &end, happened, 0
	switch {
	case t.stopped:
		entry.Status = history.Interrupted
	case !bad:
		entry.Status = history.OK
	case len(happened) > 0:
		entry.Status = history.Partial
	default:
		entry.Status = history.Failed
	}
	if err := t.log.Write(entry); err != nil {
		t.out.Warn(fmt.Sprintf("Couldn't write to the history: %v", err))
	}
	t.changes = happened
	if len(happened) > 0 && !t.stopped {
		t.noteSnapshot()
	}
}

// check compares the plan with what is really installed now, instead of
// trusting one exit code for a whole list of packages.
func (t *transaction) check(p *pkg.Plan, applyErr error) (happened []pkg.Change) {
	why := "didn't go through"
	if applyErr != nil {
		why = "didn't go through; the messages above say why"
	}
	b := t.backend(p.Source)
	now, err := b.Installed()
	if err != nil {
		t.add(sourceName(p.Source), p.Source, failed, err.Error())
		return nil
	}
	// Flatpak versions are often blank, and runtimes aren't in the app
	// list, so its updates are checked by asking what's still pending.
	var pending []pkg.Change
	if p.Source == pkg.Flatpak && p.Op == pkg.OpUpdate && applyErr != nil {
		pending = p.Changes
		if left, err := b.Plan(p.Request); err == nil {
			pending = left.Changes
		}
	}
	for _, c := range p.Changes {
		cur, there := now[c.Name]
		var ok bool
		switch {
		case c.Action.Removes():
			ok = !there
		case c.Action == pkg.Keep:
			ok = applyErr == nil
		case p.Source == pkg.Flatpak && c.Action == pkg.Upgrade:
			ok = !changesName(pending, c.Name)
		case p.Source == pkg.Flatpak:
			ok = there
		default:
			ok = there && cur.Installed == c.To
		}
		if ok {
			happened = append(happened, c)
			t.add(c.Name, c.Source, done, "")
		} else {
			t.add(c.Name, c.Source, failed, why)
		}
	}
	if applyErr != nil && len(happened) == len(p.Changes) {
		// Every package made it, yet the tool complained (a failing
		// trigger or hook). That still needs saying.
		t.add(sourceName(p.Source), p.Source, failed, "reported a problem: "+applyErr.Error())
	}
	return happened
}

// finish prints the summary and settles the exit code.
func (t *transaction) finish() int {
	count := map[string]int{}
	for _, o := range t.outcomes {
		count[o.Status]++
	}
	code := exitOK
	if count[failed] > 0 {
		code = exitFailed
	}
	if t.stopped {
		code = exitInterrupt
	}
	if t.json {
		t.emit(map[string]any{"schema": Schema, "id": t.id, "snapshot": t.snapshot, "dry_run": t.dryRun, "ok": code == exitOK,
			"changes": append([]pkg.Change{}, t.changes...), "kept_back": append([]pkg.Change{}, t.keptBack...),
			"results": append([]outcome{}, t.outcomes...)})
		return code
	}
	if t.stopped {
		t.out.Warn("Interrupted. If something was left half done, the next spkg command will offer to repair it.")
	}
	for _, o := range t.outcomes {
		if o.shown {
			continue
		}
		switch o.Status {
		case failed:
			t.out.Fail(o.Name + ": " + o.Detail)
		case unchanged:
			t.out.Note(o.Name + ": " + o.Detail)
		case skipped:
			if o.Detail != "" {
				t.out.Note(o.Name + ": skipped, " + o.Detail)
			}
		}
	}
	switch {
	case t.id != "" && count[failed] == 0 && !t.stopped:
		t.out.Success("Done: " + history.Summary(t.changes))
		if t.snapshot > 0 {
			t.out.Note("Not what you wanted? Take it back with: spkg undo")
		}
	case t.id != "":
		t.out.Printf("  %d done, %d failed. Details: spkg history %s\n", count[done], count[failed], t.id)
	case len(t.outcomes) == 0 && len(t.changes) == 0 && code == exitOK:
		t.out.Success("Nothing to do")
		if len(t.keptBack) > 0 {
			t.noteKeptBack()
		}
	}
	return code
}

func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute")
	case d < 48*time.Hour:
		return plural(int(d.Hours()), "hour")
	}
	return plural(int(d.Hours()/24), "day")
}
