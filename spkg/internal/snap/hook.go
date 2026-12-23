package snap

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/thesuepster/SuepOS/spkg/internal/history"
	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
)

// aptRun is what APT tells a Pre-Install-Pkgs hook (protocol version 3).
type aptRun struct {
	id, reason string // from spkg
	changes    []pkg.Change
}

var validID = regexp.MustCompile(`^[0-9a-f]{1,32}$`)

func parseHook(text string) aptRun {
	var r aptRun
	conf, list, _ := strings.Cut(text, "\n\n")
	for _, line := range strings.Split(conf, "\n") {
		k, v, _ := strings.Cut(line, "=")
		if u, err := url.PathUnescape(v); err == nil {
			v = u
		}
		switch k {
		case "Spkg::Id":
			if validID.MatchString(v) {
				r.id = v
			}
		case "Spkg::Reason":
			r.reason = v
		}
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(list, "\n") {
		// name version arch multi-arch direction version arch multi-arch action
		f := strings.SplitN(line, " ", 9)
		if len(f) != 9 || f[8] == "**CONFIGURE**" || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		c := pkg.Change{Action: pkg.Upgrade, Name: f[0], Source: pkg.APT, From: f[1], To: f[5]}
		switch {
		case f[8] == "**REMOVE**" || f[5] == "-":
			c.Action, c.To = pkg.Remove, ""
		case f[1] == "-":
			c.Action, c.From = pkg.Install, ""
		}
		r.changes = append(r.changes, c)
	}
	return r
}

// process is one step up the tree from the hook.
type process struct {
	pid   int
	start string // start time, so a reused PID isn't mistaken for the same run
	args  []string
}

func parents(root string, pid int) []process {
	var out []process
	for pid > 1 && len(out) < 32 {
		dir := filepath.Join(root, "proc", strconv.Itoa(pid))
		stat, err := os.ReadFile(filepath.Join(dir, "stat"))
		if err != nil {
			break
		}
		// "123 (some name) S 1 ...": the name can hold anything, so
		// count from its closing bracket.
		f := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(f) < 20 {
			break
		}
		cmd, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		out = append(out, process{pid, f[19], strings.Split(strings.TrimRight(string(cmd), "\x00"), "\x00")})
		pid, _ = strconv.Atoi(f[1])
	}
	return out
}

var shells = map[string]bool{"sh": true, "dash": true, "bash": true}

// caller identifies the program run behind a hook. unattended-upgrades calls
// dpkg many times in one run, and that should still give one snapshot.
func caller(chain []process) (key string, unattended bool) {
	id := func(p process) string { return fmt.Sprintf("%d-%s", p.pid, p.start) }
	for _, p := range chain {
		for i, a := range p.args {
			if i < 3 && strings.HasPrefix(filepath.Base(a), "unattended-upgrade") {
				key, unattended = id(p), true // the outermost one wins
			}
		}
	}
	if unattended {
		return key, true
	}
	for _, p := range chain {
		if !shells[filepath.Base(p.args[0])] {
			return id(p), false
		}
	}
	return "", false
}

func hookReason(r aptRun, unattended bool) string {
	switch {
	case unattended:
		return "Before: automatic updates"
	case r.reason != "":
		return r.reason
	case len(r.changes) == 0:
		return "Before: finishing an interrupted change"
	}
	return "Before: " + history.Summary(r.changes)
}
