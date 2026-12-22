package apt

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
)

// Everything here parses dpkg-query, apt-cache and apt-get. Unlike `apt`,
// their output is meant for scripts and stays stable.

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(:[a-z0-9-]+)?$`)

// ValidName reports whether s could be a Debian package name. Everything that
// reaches an apt command line has passed this, so no input can turn into an
// option or a pattern.
func ValidName(s string) bool { return nameRE.MatchString(s) }

const installedFormat = `${Package}\t${Architecture}\t${db:Status-Abbrev}\t${Version}\t${Essential}\t${Protected}\t${binary:Summary}\n`

type installed struct {
	name      string // qualified with :arch when foreign
	status    string // dpkg's two-letter state, e.g. "ii" or "rc"
	version   string
	essential bool
	summary   string
}

func (b *Backend) nativeArch() string {
	if b.arch == "" {
		out, err := b.Run.Output("dpkg", "--print-architecture")
		if err != nil {
			return "amd64"
		}
		b.arch = strings.TrimSpace(out)
	}
	return b.arch
}

// database reads the whole dpkg database in one query.
func (b *Backend) database() (map[string]installed, error) {
	out, err := b.Run.Output("dpkg-query", "-W", "-f="+installedFormat)
	if err != nil {
		return nil, fmt.Errorf("reading the dpkg database: %w", err)
	}
	native := b.nativeArch()
	db := map[string]installed{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 7 {
			continue
		}
		name := f[0]
		if f[1] != native && f[1] != "all" {
			name += ":" + f[1]
		}
		db[name] = installed{
			name:      name,
			status:    strings.TrimSpace(f[2]),
			version:   f[3],
			essential: f[4] == "yes" || f[5] == "yes",
			summary:   f[6],
		}
	}
	return db, nil
}

// ok means fully installed: the current state is "i", whatever the user
// selected for later ("ii" normally, "hi" when held).
func (i installed) ok() bool { return len(i.status) == 2 && i.status[1] == 'i' }

// configLeft means removed, with its config files still there.
func (i installed) configLeft() bool { return len(i.status) >= 2 && i.status[1] == 'c' }

type version struct {
	version string
	origins []string // "URL suite/component arch Packages"
}

type policy struct {
	installed, candidate string
	versions             []version
}

func (p policy) originsOf(v string) []string {
	for _, x := range p.versions {
		if x.version == v {
			return x.origins
		}
	}
	return nil
}

// policies asks for any number of packages in one go. Unknown names are
// simply missing from the result.
func (b *Backend) policies(names []string) (map[string]policy, error) {
	if len(names) == 0 {
		return map[string]policy{}, nil
	}
	out, err := b.Run.Output("apt-cache", append([]string{"policy", "--"}, names...)...)
	if err != nil {
		return nil, fmt.Errorf("asking APT for versions: %w", err)
	}
	return parsePolicies(out), nil
}

func parsePolicies(out string) map[string]policy {
	none := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "(none)" {
			return ""
		}
		return s
	}
	res := map[string]policy{}
	name := ""
	var cur policy
	flush := func() {
		if name != "" {
			res[name] = cur
		}
	}
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		switch {
		case line == "" || trim == "Version table:":
		case line[0] != ' ':
			flush()
			name, cur = strings.TrimSuffix(line, ":"), policy{}
		case strings.HasPrefix(line, "  Installed:"):
			cur.installed = none(trim[len("Installed:"):])
		case strings.HasPrefix(line, "  Candidate:"):
			cur.candidate = none(trim[len("Candidate:"):])
		case strings.HasPrefix(line, " *** ") || (strings.HasPrefix(line, "     ") && len(line) > 5 && line[5] != ' '):
			if f := strings.Fields(strings.TrimPrefix(trim, "*** ")); len(f) > 0 {
				cur.versions = append(cur.versions, version{version: f[0]})
			}
		case strings.HasPrefix(line, "        "):
			// "500 http://deb.debian.org/debian trixie/main amd64 Packages"
			if _, origin, ok := strings.Cut(trim, " "); ok && len(cur.versions) > 0 {
				v := &cur.versions[len(cur.versions)-1]
				v.origins = append(v.origins, origin)
			}
		}
	}
	flush()
	return res
}

// repoNames maps each origin line of `apt-cache policy` to a readable name.
func (b *Backend) repoNames() map[string]string {
	if b.repos == nil {
		b.repos = map[string]string{}
		if out, err := b.Run.Output("apt-cache", "policy"); err == nil {
			b.repos = parseRepos(out)
		}
	}
	return b.repos
}

func parseRepos(out string) map[string]string {
	repos := map[string]string{}
	origin := ""
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(line, "Pinned packages:") {
			break
		}
		if rel, ok := strings.CutPrefix(trim, "release "); ok && origin != "" {
			f := map[string]string{}
			for _, kv := range strings.Split(rel, ",") {
				if k, v, ok := strings.Cut(kv, "="); ok {
					f[k] = v
				}
			}
			repos[origin] = repoLabel(f, origin)
			origin = ""
			continue
		}
		if prio, rest, ok := strings.Cut(trim, " "); ok {
			if _, err := strconv.Atoi(prio); err == nil {
				origin = rest
			}
		}
	}
	return repos
}

func repoLabel(f map[string]string, origin string) string {
	suite := f["n"]
	if suite == "" {
		suite = f["a"]
	}
	if strings.HasPrefix(f["o"], "Debian") {
		for _, kind := range []string{"security", "updates", "backports"} {
			if strings.Contains(suite, "-"+kind) {
				return "Debian " + kind
			}
		}
		if c := f["c"]; c != "" && c != "main" {
			return "Debian " + c
		}
		return "Debian"
	}
	for _, k := range []string{"l", "o"} {
		if f[k] != "" {
			return f[k]
		}
	}
	return repoFallback(origin)
}

// repoFallback names a repo without Release metadata after its host.
func repoFallback(origin string) string {
	url, _, _ := strings.Cut(origin, " ")
	if _, rest, ok := strings.Cut(url, "://"); ok {
		if host, _, _ := strings.Cut(rest, "/"); host != "" {
			return host
		}
	}
	return url
}

func (b *Backend) repoOf(origins []string) string {
	for _, o := range origins {
		if strings.HasPrefix(o, "/var/lib/dpkg/status") {
			continue
		}
		if n := b.repoNames()[o]; n != "" {
			return n
		}
		return repoFallback(o)
	}
	return ""
}

// parseSearch reads `apt-cache search` output: "name - summary".
func parseSearch(out string) []pkg.Package {
	var res []pkg.Package
	for _, line := range strings.Split(out, "\n") {
		name, sum, ok := strings.Cut(line, " - ")
		if !ok || !ValidName(name) {
			continue
		}
		res = append(res, pkg.Package{Name: name, Source: pkg.APT, Summary: sum})
	}
	return res
}

// stanza reads one deb822 paragraph, joining continuation lines.
func stanza(out string) map[string]string {
	f := map[string]string{}
	key := ""
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			if len(f) > 0 {
				break
			}
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if key != "" {
				f[key] += "\n" + line
			}
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			key = k
			f[key] = strings.TrimSpace(v)
		}
	}
	return f
}

// description drops the summary line and undoes Debian's formatting.
func description(s string) string {
	_, body, _ := strings.Cut(s, "\n")
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		l = strings.TrimPrefix(l, " ")
		if l == "." {
			l = ""
		}
		lines[i] = l
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

var (
	instRE = regexp.MustCompile(`^Inst (\S+)(?: \[([^\]]+)\])? \((\S+) ?([^\[]*)`)
	remvRE = regexp.MustCompile(`^(Remv|Purg) (\S+)(?: \[([^\]]+)\])?`)
)

// parseSimulation turns the Inst/Remv/Purg lines of `apt-get -s` into changes.
func parseSimulation(out string) []pkg.Change {
	var res []pkg.Change
	at := map[string]int{}
	add := func(c pkg.Change) {
		// A package that is removed on the way to a new version is
		// listed twice; what counts is that it ends up installed.
		if i, dup := at[c.Name]; dup {
			if !c.Action.Removes() || c.Action == pkg.Purge {
				if c.From == "" {
					c.From = res[i].From
				}
				if c.Action == pkg.Install && c.From != "" {
					c.Action = pkg.Upgrade
				}
				res[i] = c
			}
			return
		}
		at[c.Name] = len(res)
		res = append(res, c)
	}
	for _, line := range strings.Split(out, "\n") {
		if m := instRE.FindStringSubmatch(line); m != nil {
			c := pkg.Change{Action: pkg.Install, Name: m[1], Source: pkg.APT, From: m[2], To: m[3], Repo: simRepo(m[4])}
			if c.From != "" {
				c.Action = pkg.Upgrade
			}
			add(c)
		} else if m := remvRE.FindStringSubmatch(line); m != nil {
			c := pkg.Change{Action: pkg.Remove, Name: m[2], Source: pkg.APT, From: m[3]}
			if m[1] == "Purg" {
				c.Action = pkg.Purge
			}
			add(c)
		}
	}
	return res
}

// simRepo reads "Debian:13.2/stable, Debian-Security:13/stable-security ".
func simRepo(s string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(s), ",")
	label, rest, _ := strings.Cut(first, ":")
	switch {
	case label == "Debian-Security":
		return "Debian security"
	case strings.HasPrefix(label, "Debian"):
		for _, kind := range []string{"security", "updates", "backports"} {
			if strings.HasSuffix(rest, "-"+kind) {
				return "Debian " + kind
			}
		}
		return "Debian"
	}
	return label
}
