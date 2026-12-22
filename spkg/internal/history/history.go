// Package history is spkg's transaction log. Each transaction is written when
// it starts and again when it ends, so one that was cut off is still visible.
package history

import (
	"bufio"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
)

// Status is how a transaction ended.
type Status string

const (
	Running     Status = "running"
	OK          Status = "ok"
	Partial     Status = "partial" // some packages failed
	Failed      Status = "failed"
	Interrupted Status = "interrupted"
)

// Entry is one transaction.
type Entry struct {
	ID      string       `json:"id"`
	Start   time.Time    `json:"start"`
	End     *time.Time   `json:"end,omitempty"`
	Command string       `json:"command"`      // what the user typed
	By      string       `json:"by,omitempty"` // tool that did it, when not spkg
	Reason  string       `json:"reason,omitempty"`
	Status  Status       `json:"status"`
	Changes []pkg.Change `json:"changes"`
	Errors  []string     `json:"errors,omitempty"`
	PID     int          `json:"pid,omitempty"`
}

// NewID makes a short transaction ID.
func NewID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Log is the transaction log file.
type Log struct {
	Path string
	// APTDir is where APT keeps its own log, read to show changes made
	// outside spkg.
	APTDir string
}

// Default is the user's log: ~/.local/state/spkg/history.jsonl.
func Default() (*Log, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(home, ".local/state")
	}
	return &Log{Path: filepath.Join(dir, "spkg/history.jsonl"), APTDir: "/var/log/apt"}, nil
}

// Write appends the entry's current state.
func (l *Log) Write(e Entry) error {
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

// Own reads spkg's transactions, oldest first.
func (l *Log) Own() ([]Entry, error) {
	f, err := os.Open(l.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	at := map[string]int{}
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		var e Entry
		// A line cut short by a crash is skipped, not fatal.
		if json.Unmarshal(line, &e) == nil && e.ID != "" {
			if i, ok := at[e.ID]; ok {
				out[i] = e
			} else {
				at[e.ID] = len(out)
				out = append(out, e)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	for i := range out {
		if out[i].Status == Running && !alive(out[i].PID) {
			out[i].Status = Interrupted
		}
	}
	return out, nil
}

func alive(pid int) bool {
	if pid <= 0 || errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return false
	}
	comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	return err == nil && strings.TrimSpace(string(comm)) == "spkg"
}

// All merges spkg's transactions with what APT recorded from elsewhere,
// newest first.
func (l *Log) All() ([]Entry, error) {
	out, err := l.Own()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, e := range out {
		known[e.ID] = true
	}
	files, _ := filepath.Glob(filepath.Join(l.APTDir, "history.log*"))
	for _, path := range files {
		text, err := readLog(path)
		if err != nil {
			continue
		}
		for _, e := range parseAPT(text) {
			if !known[e.ID] {
				known[e.ID] = true
				out = append(out, e)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out, nil
}

func readLog(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		if r, err = gzip.NewReader(f); err != nil {
			return "", err
		}
	}
	b, err := io.ReadAll(r)
	return string(b), err
}

var (
	spkgID  = regexp.MustCompile(`Spkg::Id=([0-9a-f]+)`)
	aptItem = regexp.MustCompile(`([^\s,]+) \(([^)]*)\)`)
)

// parseAPT reads /var/log/apt/history.log.
func parseAPT(text string) []Entry {
	var out []Entry
	for _, block := range strings.Split(text, "\n\n") {
		e := Entry{Status: OK}
		for _, line := range strings.Split(block, "\n") {
			k, v, ok := strings.Cut(line, ": ")
			if !ok {
				continue
			}
			switch k {
			case "Start-Date":
				e.Start = aptTime(v)
			case "End-Date":
				t := aptTime(v)
				e.End = &t
			case "Commandline":
				e.Command = v
				if m := spkgID.FindStringSubmatch(v); m != nil {
					e.ID = m[1]
				}
			case "Error":
				e.Status, e.Errors = Failed, []string{v}
			case "Install", "Reinstall", "Upgrade", "Downgrade", "Remove", "Purge":
				e.Changes = append(e.Changes, aptChanges(k, v)...)
			}
		}
		if e.Start.IsZero() || len(e.Changes) == 0 {
			continue
		}
		if e.End == nil {
			e.Status = Interrupted
		}
		e.By = "apt"
		switch {
		case strings.Contains(e.Command, "unattended-upgrade"):
			e.By = "unattended-upgrades"
		case strings.Contains(strings.ToLower(e.Command), "packagekit"):
			e.By = "Discover (PackageKit)"
		case e.ID != "":
			e.By = "spkg (another user)"
		}
		if e.ID == "" {
			e.ID = "apt-" + strconv.FormatInt(e.Start.Unix(), 36)
		}
		out = append(out, e)
	}
	return out
}

func aptTime(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02  15:04:05", s, time.Local)
	return t
}

func aptChanges(kind, list string) []pkg.Change {
	action := map[string]pkg.Action{"Install": pkg.Install, "Reinstall": pkg.Install, "Upgrade": pkg.Upgrade,
		"Downgrade": pkg.Upgrade, "Remove": pkg.Remove, "Purge": pkg.Purge}[kind]
	var out []pkg.Change
	for _, m := range aptItem.FindAllStringSubmatch(list, -1) {
		c := pkg.Change{Action: action, Name: m[1], Source: pkg.APT, Requested: true}
		if name, arch, ok := strings.Cut(m[1], ":"); ok && arch != "i386" {
			c.Name = name
		}
		f := strings.Split(m[2], ", ")
		switch action {
		case pkg.Install:
			c.To = f[0]
			c.Requested = len(f) < 2 || f[1] != "automatic"
		case pkg.Upgrade:
			c.From = f[0]
			if len(f) > 1 {
				c.To = f[1]
			}
		default:
			c.From = f[0]
		}
		out = append(out, c)
	}
	return out
}

// Summary puts a list of changes into a few words: "installing vlc, updating
// 42 packages". Snapshots use it as their name.
func Summary(changes []pkg.Change) string {
	groups := []struct {
		verb  string
		match func(pkg.Action) bool
		asked []string
		all   []string
	}{
		{verb: "installing", match: func(a pkg.Action) bool { return a == pkg.Install || a == pkg.Keep }},
		{verb: "updating", match: func(a pkg.Action) bool { return a == pkg.Upgrade }},
		{verb: "removing", match: pkg.Action.Removes},
	}
	var parts []string
	anyAsked := false
	for _, c := range changes {
		anyAsked = anyAsked || c.Requested
	}
	for _, g := range groups {
		for _, c := range changes {
			if !g.match(c.Action) {
				continue
			}
			name := c.Name
			if c.Title != "" {
				name = c.Title
			}
			g.all = append(g.all, name)
			if c.Requested {
				g.asked = append(g.asked, name)
			}
		}
		// Dependencies that only came along go unmentioned, except
		// removals, which always matter.
		show := g.asked
		if len(show) == 0 && (!anyAsked || g.verb == "removing") {
			show = g.all
		}
		switch {
		case len(show) == 0:
		case len(show) <= 3:
			parts = append(parts, g.verb+" "+strings.Join(show, ", "))
		default:
			parts = append(parts, fmt.Sprintf("%s %d packages", g.verb, len(show)))
		}
	}
	return strings.Join(parts, ", ")
}
