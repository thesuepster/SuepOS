// Package pkg holds the types every spkg backend shares.
package pkg

import (
	"errors"
	"sort"
	"strings"
)

// Source says which engine a package belongs to.
type Source string

const (
	APT     Source = "apt"
	Flatpak Source = "flatpak"
)

// Package is one package as seen by one source.
type Package struct {
	Name      string `json:"name"`            // Debian package name or Flatpak application ID
	Title     string `json:"title,omitempty"` // human name, when the source has one
	Source    Source `json:"source"`
	Installed string `json:"installed,omitempty"` // installed version; see IsInstalled
	Candidate string `json:"candidate,omitempty"` // version an install or update would give
	Repo      string `json:"repo,omitempty"`      // who provides the candidate
	Summary   string `json:"summary,omitempty"`

	IsInstalled bool `json:"is_installed"` // Flatpaks can be installed without a version

	Remote string `json:"-"` // Flatpak remote to install from
	Branch string `json:"-"` // Flatpak branch
	// Virtual is set for a Debian name that exists only because other
	// packages provide it.
	Virtual bool `json:"-"`
}

// Details is everything `spkg info` shows.
type Details struct {
	Package
	Description   string `json:"description,omitempty"`
	Homepage      string `json:"homepage,omitempty"`
	Section       string `json:"section,omitempty"`
	InstalledSize string `json:"installed_size,omitempty"`
	InstalledRepo string `json:"installed_repo,omitempty"`
	Automatic     bool   `json:"automatic,omitempty"` // installed only as a dependency
	Held          bool   `json:"held,omitempty"`
}

// Action is what happens to one package in a transaction.
type Action string

const (
	Install Action = "install"
	Upgrade Action = "upgrade"
	Remove  Action = "remove"
	Purge   Action = "purge"
	// Keep marks a dependency as wanted for its own sake; no files change.
	Keep Action = "keep"
)

// Removes reports whether the action takes a package off the system.
func (a Action) Removes() bool { return a == Remove || a == Purge }

// Change is one package's part in a transaction.
type Change struct {
	Action    Action `json:"action"`
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	Source    Source `json:"source"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Repo      string `json:"repo,omitempty"`
	Requested bool   `json:"requested"` // named by the user, not pulled in

	Remote string `json:"-"`
	Branch string `json:"-"`
}

// Op is the kind of transaction.
type Op string

const (
	OpInstall Op = "install"
	OpRemove  Op = "remove"
	OpUpdate  Op = "update"
	OpClean   Op = "clean"
)

// Request asks a backend to plan a transaction.
type Request struct {
	Op       Op
	Packages []Package // empty for OpClean, and for OpUpdate of everything
	Purge    bool      // remove config files (APT) or app data (Flatpak) too
	Full     bool      // OpUpdate: allow removals (apt full-upgrade)
}

// Plan is a transaction worked out but not yet carried out.
type Plan struct {
	Request
	Source  Source
	Changes []Change
}

// Empty reports whether carrying out the plan would do nothing.
func (p *Plan) Empty() bool { return p == nil || len(p.Changes) == 0 }

// Removals lists the packages the plan takes off the system.
func (p *Plan) Removals() []Change {
	var out []Change
	if p == nil {
		return nil
	}
	for _, c := range p.Changes {
		if c.Action.Removes() {
			out = append(out, c)
		}
	}
	return out
}

// ExtraRemovals lists removals nobody asked for by name.
func (p *Plan) ExtraRemovals() []Change {
	var out []Change
	for _, c := range p.Removals() {
		if !c.Requested {
			out = append(out, c)
		}
	}
	return out
}

// Tag identifies a transaction to the engine carrying it out. APT passes it
// on to its own log and hooks.
type Tag struct {
	ID     string
	Reason string
}

// Backend is one package engine.
type Backend interface {
	Source() Source
	// Available reports whether the engine is present on this system.
	Available() bool
	// Search finds packages matching every term, in names or descriptions.
	Search(terms []string) ([]Package, error)
	// Fill adds versions, repo and installed state to search results that
	// were too expensive to look up for every hit.
	Fill(pkgs []Package) error
	// Find looks a name up exactly. More than one result means the name is
	// ambiguous within this source.
	Find(name string) ([]Package, error)
	// Installed lists what is installed, keyed by name.
	Installed() (map[string]Package, error)
	// Info describes one package found by Find.
	Info(p Package) (*Details, error)
	// Refresh downloads fresh package lists.
	Refresh() error
	// Plan works out a transaction without changing anything.
	Plan(req Request) (*Plan, error)
	// Apply carries a plan out.
	Apply(p *Plan, tag Tag) error
}

// ErrProtected is returned when a request would break the system.
var ErrProtected = errors.New("protected package")

// Match says how well a package fits the search terms; lower is better.
func Match(p Package, terms []string) int {
	q := strings.ToLower(strings.Join(terms, " "))
	name, title := strings.ToLower(p.Name), strings.ToLower(p.Title)
	last := name
	if p.Source == Flatpak {
		last = name[strings.LastIndex(name, ".")+1:]
	}
	switch {
	case name == q || title == q || last == q:
		return 0
	case strings.HasPrefix(name, q) || strings.HasPrefix(title, q) || strings.HasPrefix(last, q):
		return 1
	case strings.Contains(name, q) || strings.Contains(title, q):
		return 2
	case strings.Contains(strings.ToLower(p.Summary), q):
		return 3
	}
	return 4
}

// Rank removes duplicate (name, source) pairs and sorts the best matches
// first. On a tie, the native package comes before the Flatpak.
func Rank(pkgs []Package, terms []string) []Package {
	type key struct {
		name string
		src  Source
	}
	seen := map[key]bool{}
	out := make([]Package, 0, len(pkgs))
	for _, p := range pkgs {
		k := key{p.Name, p.Source}
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ma, mb := Match(a, terms), Match(b, terms); ma != mb {
			return ma < mb
		}
		if a.Source != b.Source {
			return a.Source == APT
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}
