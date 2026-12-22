package snap

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
)

// system is what one copy of the system has installed.
type system struct {
	versions  map[string]string
	automatic map[string]bool
	flatpaks  map[string]string // app to commit
}

func (s *System) inspect(root string) (system, error) {
	x := system{map[string]string{}, map[string]bool{}, map[string]string{}}
	out, err := s.Run.Output("dpkg-query", "--admindir="+filepath.Join(root, "var/lib/dpkg"),
		"-W", `-f=${binary:Package}\t${db:Status-Abbrev}\t${Version}\n`)
	if err != nil {
		return x, err
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) == 3 && len(f[1]) > 1 && !strings.ContainsRune("nc", rune(f[1][1])) {
			x.versions[shortName(f[0])] = f[2]
		}
	}
	auto, _ := os.ReadFile(filepath.Join(root, "var/lib/apt/extended_states"))
	x.automatic = parseAutomatic(string(auto))
	apps, _ := filepath.Glob(filepath.Join(root, "var/lib/flatpak/app/*"))
	for _, a := range apps {
		if commit, err := os.Readlink(filepath.Join(a, "current/active")); err == nil {
			x.flatpaks[filepath.Base(a)] = commit
		}
	}
	return x, nil
}

func shortName(n string) string {
	return strings.TrimSuffix(n, ":amd64")
}

func parseAutomatic(text string) map[string]bool {
	out := map[string]bool{}
	for _, block := range strings.Split(text, "\n\n") {
		name, auto := "", false
		for _, line := range strings.Split(block, "\n") {
			if v, ok := strings.CutPrefix(line, "Package: "); ok {
				name = v
			}
			auto = auto || line == "Auto-Installed: 1"
		}
		if auto {
			out[name] = true
		}
	}
	return out
}

// Changes lists what going back to snapshot n does to the installed packages.
func (s *System) Changes(n int) ([]pkg.Change, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := s.find(n); err != nil {
		return nil, err
	}
	current := "/"
	if Booted("/") > 0 { // the system to replace isn't the one running
		top, done, err := s.openTop()
		if err != nil {
			return nil, err
		}
		defer done()
		current = filepath.Join(top, rootName)
	}
	now, err := s.inspect(current)
	if err != nil {
		return nil, err
	}
	then, err := s.inspect(filepath.Join(snapsDir, strconv.Itoa(n), "snapshot"))
	if err != nil {
		return nil, err
	}
	return compare(now, then), nil
}

func compare(now, then system) []pkg.Change {
	out := []pkg.Change{}
	add := func(src pkg.Source, now, then map[string]string, asked func(string) bool, versions bool) {
		for name, v := range now {
			w, there := then[name]
			c := pkg.Change{Action: pkg.Upgrade, Name: name, Source: src, From: v, To: w, Requested: asked(name)}
			if !there {
				c.Action = pkg.Remove
			}
			if !versions {
				c.From, c.To = "", ""
			}
			if !there || v != w {
				out = append(out, c)
			}
		}
		for name, w := range then {
			if _, there := now[name]; !there {
				c := pkg.Change{Action: pkg.Install, Name: name, Source: src, To: w, Requested: asked(name)}
				if !versions {
					c.To = ""
				}
				out = append(out, c)
			}
		}
	}
	add(pkg.APT, now.versions, then.versions, func(n string) bool { return !now.automatic[n] && !then.automatic[n] }, true)
	add(pkg.Flatpak, now.flatpaks, then.flatpaks, func(string) bool { return true }, false)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requested != out[j].Requested {
			return out[i].Requested
		}
		return out[i].Name < out[j].Name
	})
	return out
}
