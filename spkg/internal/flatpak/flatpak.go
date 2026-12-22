// Package flatpak is spkg's Flatpak backend. Everything is system-wide, and
// Flatpak's own polkit rules handle permission, so nothing here runs as root.
package flatpak

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
)

// Backend implements pkg.Backend on top of Flatpak.
type Backend struct {
	Run run.Runner
	// Unattended skips Flatpak's own questions and terminal effects.
	Unattended bool
}

// Flathub's address, for setting the remote up when it's missing.
const FlathubURL = "https://dl.flathub.org/repo/flathub.flatpakrepo"

var idRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z0-9_][A-Za-z0-9_-]*){2,}$`)

// ValidID reports whether s looks like an application ID.
func ValidID(s string) bool { return idRE.MatchString(s) }

func (b *Backend) Source() pkg.Source { return pkg.Flatpak }

func (b *Backend) Available() bool { return b.Run.Has("flatpak") }

// rows splits Flatpak's tab-separated output. Messages such as "No matches
// found" have no tabs and are dropped.
func rows(out string, cols int) [][]string {
	var res [][]string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < cols || f[0] == "Application ID" {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		res = append(res, f)
	}
	return res
}

// RemoteList returns the configured system-wide remotes.
func (b *Backend) RemoteList() ([]string, error) {
	out, err := b.Run.Output("flatpak", "remotes", "--system", "--columns=name")
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// Search takes every column, version included, from the same result row.
//
// `flatpak search` only looks for a single word, so it gets the longest one
// and the rest are matched here.
func (b *Backend) Search(terms []string) ([]pkg.Package, error) {
	words := strings.Fields(strings.ToLower(strings.Join(terms, " ")))
	if len(words) == 0 {
		return nil, nil
	}
	longest := words[0]
	for _, w := range words {
		if len(w) > len(longest) {
			longest = w
		}
	}
	out, err := b.Run.Output("flatpak", "search", "--system",
		"--columns=application,name,version,branch,remotes,description", "--", longest)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(parseSearch(out), func(p pkg.Package) bool {
		text := strings.ToLower(p.Name + " " + p.Title + " " + p.Summary)
		return slices.ContainsFunc(words, func(w string) bool { return w != longest && !strings.Contains(text, w) })
	}), nil
}

func parseSearch(out string) []pkg.Package {
	var res []pkg.Package
	at := map[string]int{}
	for _, f := range rows(out, 6) {
		if !ValidID(f[0]) {
			continue
		}
		remote, _, _ := strings.Cut(f[4], ",")
		p := pkg.Package{Name: f[0], Title: f[1], Source: pkg.Flatpak, Candidate: f[2],
			Repo: remote, Remote: remote, Branch: f[3], Summary: f[5]}
		// The same app on several branches: stable wins.
		if i, dup := at[p.Name]; dup {
			if p.Branch == "stable" && res[i].Branch != "stable" {
				res[i] = p
			}
			continue
		}
		at[p.Name] = len(res)
		res = append(res, p)
	}
	return res
}

func (b *Backend) Fill(pkgs []pkg.Package) error {
	inst, err := b.Installed()
	if err != nil {
		return err
	}
	for i := range pkgs {
		if p, ok := inst[pkgs[i].Name]; ok {
			pkgs[i].IsInstalled, pkgs[i].Installed = true, p.Installed
		}
	}
	return nil
}

// Find accepts an application ID, an app's name ("Spotify"), or the last part
// of its ID ("firefox" for org.mozilla.firefox).
func (b *Backend) Find(name string) ([]pkg.Package, error) {
	inst, err := b.Installed()
	if err != nil {
		return nil, err
	}
	if p, ok := inst[name]; ok {
		return []pkg.Package{p}, nil
	}
	hits, err := b.Search([]string{name})
	if err != nil {
		return nil, err
	}
	for i := range hits {
		if p, ok := inst[hits[i].Name]; ok {
			hits[i].IsInstalled, hits[i].Installed = true, p.Installed
		}
	}
	// Installed apps may be gone from every remote.
	for _, p := range inst {
		hits = append(hits, p)
	}
	return bestNamed(hits, name), nil
}

// FindInstalled is Find among installed apps only, so removing one needs no
// network and no remotes.
func (b *Backend) FindInstalled(name string) ([]pkg.Package, error) {
	inst, err := b.Installed()
	if err != nil {
		return nil, err
	}
	if p, ok := inst[name]; ok {
		return []pkg.Package{p}, nil
	}
	var all []pkg.Package
	for _, p := range inst {
		all = append(all, p)
	}
	return bestNamed(all, name), nil
}

// bestNamed keeps exact name matches: by ID, else by title, else by the last
// part of the ID.
func bestNamed(pkgs []pkg.Package, name string) []pkg.Package {
	tests := []func(p pkg.Package) bool{
		func(p pkg.Package) bool { return strings.EqualFold(p.Name, name) },
		func(p pkg.Package) bool { return strings.EqualFold(p.Title, name) },
		func(p pkg.Package) bool {
			return strings.EqualFold(p.Name[strings.LastIndex(p.Name, ".")+1:], name)
		},
	}
	for _, ok := range tests {
		var res []pkg.Package
		seen := map[string]bool{}
		for _, p := range pkgs {
			if ok(p) && !seen[p.Name] {
				seen[p.Name] = true
				res = append(res, p)
			}
		}
		if len(res) > 0 {
			return pkg.Rank(res, []string{name})
		}
	}
	return nil
}

func (b *Backend) Installed() (map[string]pkg.Package, error) {
	return b.list("--app")
}

func (b *Backend) list(kind ...string) (map[string]pkg.Package, error) {
	out, err := b.Run.Output("flatpak", append([]string{"list", "--system",
		"--columns=application,name,version,branch,origin,description"}, kind...)...)
	if err != nil {
		return nil, fmt.Errorf("listing Flatpaks: %w", err)
	}
	res := map[string]pkg.Package{}
	for _, f := range rows(out, 6) {
		res[f[0]] = pkg.Package{Name: f[0], Title: f[1], Source: pkg.Flatpak, Installed: f[2], Candidate: f[2],
			IsInstalled: true, Branch: f[3], Repo: f[4], Remote: f[4], Summary: f[5]}
	}
	return res, nil
}

func (b *Backend) Info(p pkg.Package) (*pkg.Details, error) {
	d := &pkg.Details{Package: p}
	if !p.IsInstalled {
		return d, nil
	}
	d.InstalledRepo = p.Repo
	out, err := b.Run.Output("flatpak", "list", "--system", "--app", "--columns=application,size")
	if err != nil {
		return nil, err
	}
	for _, f := range rows(out, 2) {
		if f[0] == p.Name {
			d.InstalledSize = strings.ReplaceAll(f[1], "\u00a0", " ")
		}
	}
	// The installed version is known; the newest one needs the remote's list.
	if ups, err := b.updates(); err == nil {
		for _, u := range ups {
			if u.Name == p.Name && u.To != "" {
				d.Candidate = u.To
			}
		}
	}
	return d, nil
}

func (b *Backend) Refresh() error {
	remotes, err := b.RemoteList()
	if err != nil || len(remotes) == 0 {
		return err
	}
	_, err = b.Run.Output("flatpak", "update", "--system", "--appstream", "--noninteractive")
	return err
}

func (b *Backend) updates() ([]pkg.Change, error) {
	remotes, err := b.RemoteList()
	if err != nil || len(remotes) == 0 {
		return nil, err
	}
	out, err := b.Run.Output("flatpak", "remote-ls", "--system", "--updates",
		"--columns=application,name,version,branch,origin")
	if err != nil {
		return nil, fmt.Errorf("checking for Flatpak updates: %w", err)
	}
	inst, err := b.list()
	if err != nil {
		return nil, err
	}
	var res []pkg.Change
	for _, f := range rows(out, 5) {
		res = append(res, pkg.Change{Action: pkg.Upgrade, Name: f[0], Title: f[1], Source: pkg.Flatpak,
			From: inst[f[0]].Installed, To: f[2], Repo: f[4], Remote: f[4], Branch: f[3]})
	}
	return res, nil
}

func (b *Backend) Plan(req pkg.Request) (*pkg.Plan, error) {
	plan := &pkg.Plan{Request: req, Source: pkg.Flatpak}
	change := func(a pkg.Action, p pkg.Package) pkg.Change {
		return pkg.Change{Action: a, Name: p.Name, Title: p.Title, Source: pkg.Flatpak, Repo: p.Repo,
			Requested: true, Remote: p.Remote, Branch: p.Branch}
	}
	switch req.Op {
	case pkg.OpInstall:
		for _, p := range req.Packages {
			if !p.IsInstalled {
				c := change(pkg.Install, p)
				c.To = p.Candidate
				plan.Changes = append(plan.Changes, c)
			}
		}
	case pkg.OpRemove:
		for _, p := range req.Packages {
			c := change(pkg.Remove, p)
			if req.Purge {
				c.Action = pkg.Purge
			}
			c.From = p.Installed
			plan.Changes = append(plan.Changes, c)
		}
	case pkg.OpUpdate:
		ups, err := b.updates()
		if err != nil {
			return nil, err
		}
		if len(req.Packages) == 0 {
			plan.Changes = ups
			break
		}
		for _, p := range req.Packages {
			for _, u := range ups {
				if u.Name == p.Name {
					u.Requested = true
					plan.Changes = append(plan.Changes, u)
				}
			}
		}
	case pkg.OpClean:
		// Flatpak has no dry run for this; see Unused.
	}
	return plan, nil
}

func (b *Backend) args(verb string, rest ...string) []string {
	args := []string{verb, "--system", "--assumeyes"}
	if b.Unattended {
		args = append(args, "--noninteractive")
	}
	return append(args, rest...)
}

// Apply handles apps one at a time, so one failure doesn't stop the others.
func (b *Backend) Apply(p *pkg.Plan, _ pkg.Tag) error {
	if p.Op == pkg.OpUpdate && len(p.Packages) == 0 {
		return b.Run.Attached("flatpak", b.args("update")...)
	}
	var errs []error
	for _, c := range p.Changes {
		var args []string
		switch c.Action {
		case pkg.Install:
			ref := c.Name
			if c.Branch != "" {
				ref += "//" + c.Branch
			}
			args = b.args("install", "--", c.Remote, ref)
		case pkg.Upgrade:
			args = b.args("update", "--", c.Name)
		case pkg.Remove:
			args = b.args("uninstall", "--", c.Name)
		case pkg.Purge:
			args = b.args("uninstall", "--delete-data", "--", c.Name)
		}
		if err := b.Run.Attached("flatpak", args...); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.Name, err))
			if run.Interrupted(err) {
				break
			}
		}
	}
	return errors.Join(errs...)
}

// CleanUnused removes runtimes no app needs. Flatpak can't preview this, so
// unless spkg runs unattended, Flatpak lists them and asks by itself.
func (b *Backend) CleanUnused() error {
	args := []string{"uninstall", "--system", "--unused"}
	if b.Unattended {
		args = append(args, "--assumeyes", "--noninteractive")
	}
	return b.Run.Attached("flatpak", args...)
}

// UserApps lists apps installed for one user only, which spkg doesn't manage.
func (b *Backend) UserApps() ([]string, error) {
	out, err := b.Run.Output("flatpak", "list", "--user", "--app", "--columns=application")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, l := range strings.Fields(out) {
		if ValidID(l) {
			ids = append(ids, l)
		}
	}
	return ids, nil
}

// AddFlathub sets up the Flathub remote system-wide.
func (b *Backend) AddFlathub() error {
	return b.Run.Attached("flatpak", "remote-add", "--system", "--if-not-exists", "flathub", FlathubURL)
}
