// Package snap keeps SuepOS's system snapshots: one before every change, few
// enough to read, and a way back to any of them.
//
// Snapper is the engine that creates, prunes and deletes them. This package
// adds what makes them tidy (names, one per change, pins) and does the
// rollback, which needs the layout the installer sets up: the system in the
// btrfs subvolume @, its snapshots next to it in @snapshots.
//
// Everything here runs as root in a small helper, /usr/libexec/spkg/snapshot.
// spkg itself runs as the user and only uses the types at the top.
package snap

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Helper is the root half of spkg's snapshot support.
const Helper = "/usr/libexec/spkg/snapshot"

// What a snapshot was made for.
const (
	Change = "change" // right before packages changed
	Undo   = "undo"   // right before an undo, so that can be undone too
	Weekly = "weekly"
	Manual = "manual" // made with `spkg snap new`
)

// Snapshot is one saved state of the system.
type Snapshot struct {
	Num    int       `json:"number"`
	Date   time.Time `json:"date"`
	Reason string    `json:"reason"`
	Kind   string    `json:"kind,omitempty"` // empty when made with snapper itself
	Pinned bool      `json:"pinned"`
	Size   *int64    `json:"size,omitempty"` // bytes that only this snapshot still holds
	ID     string    `json:"id,omitempty"`   // the change in `spkg history` it was made for

	run string // the program run it was made for, outside spkg
}

// State is everything there is to know about the snapshots.
type State struct {
	Ready     bool       `json:"ready"`
	Why       string     `json:"why,omitempty"` // when not ready
	Snapshots []Snapshot `json:"snapshots"`     // oldest first
	// Booted is the snapshot this session was started from, 0 normally.
	Booted int `json:"booted,omitempty"`
	// Undone lists what earlier undos skipped back over.
	Undone []Span `json:"undone,omitempty"`
}

// Span is one undo: the system went back to snapshot To, and Saved holds
// what it was like until then.
type Span struct {
	To    int `json:"to"`
	Saved int `json:"saved"`
}

// Find returns the snapshot with this number.
func (s State) Find(n int) *Snapshot {
	for i := range s.Snapshots {
		if s.Snapshots[i].Num == n {
			return &s.Snapshots[i]
		}
	}
	return nil
}

// For returns the snapshot made for a change in spkg's history.
func (s State) For(id string) *Snapshot {
	for i := range s.Snapshots {
		if id != "" && s.Snapshots[i].ID == id {
			return &s.Snapshots[i]
		}
	}
	return nil
}

// InEffect says whether what came after snapshot n is part of the running
// system, rather than something an undo already took back.
func (s State) InEffect(n int) bool {
	for _, u := range s.Undone {
		if u.To <= n && n <= u.Saved {
			return false
		}
	}
	return true
}

// Changes lists the snapshots `spkg undo` can step back through, newest first.
func (s State) Changes() []Snapshot {
	var out []Snapshot
	for i := len(s.Snapshots) - 1; i >= 0; i-- {
		if x := s.Snapshots[i]; x.Kind == Change && s.InEffect(x.Num) {
			out = append(out, x)
		}
	}
	return out
}

// Booted returns the number of the snapshot this session runs from. The boot
// menu puts it on the kernel command line. root is "/" except in tests.
func Booted(root string) int {
	line, _ := os.ReadFile(filepath.Join(root, "proc/cmdline"))
	for _, w := range strings.Fields(string(line)) {
		if v, ok := strings.CutPrefix(w, "spkg.snapshot="); ok {
			n, _ := strconv.Atoi(v)
			return n
		}
	}
	return 0
}

const pendingFile = "run/spkg/undo-pending"

// Pending returns the undo that is waiting for a restart, if there is one.
func Pending(root string) *Span {
	text, _ := os.ReadFile(filepath.Join(root, pendingFile))
	if s := parseSpans(string(text)); len(s) > 0 {
		return &s[0]
	}
	return nil
}

func parseSpans(text string) []Span {
	var out []Span
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		to, err1 := strconv.Atoi(f[0])
		saved, err2 := strconv.Atoi(f[1])
		if err1 == nil && err2 == nil {
			out = append(out, Span{to, saved})
		}
	}
	return out
}

// info is snapper's info.xml.
type info struct {
	XMLName     xml.Name   `xml:"snapshot"`
	Type        string     `xml:"type"`
	Num         int        `xml:"num"`
	Date        string     `xml:"date"` // UTC
	Description string     `xml:"description,omitempty"`
	Cleanup     string     `xml:"cleanup,omitempty"`
	Userdata    []userdata `xml:"userdata"`
}

type userdata struct {
	Key   string `xml:"key"`
	Value string `xml:"value"`
}

const infoDate = "2006-01-02 15:04:05"

func parseInfo(b []byte) (Snapshot, error) {
	var x info
	if err := xml.Unmarshal(b, &x); err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Num: x.Num, Reason: x.Description}
	s.Date, _ = time.Parse(infoDate, x.Date)
	for _, u := range x.Userdata {
		switch u.Key {
		case "kind":
			s.Kind = u.Value
		case "pinned":
			s.Pinned = u.Value == "yes"
		case "spkg":
			s.ID = u.Value
		case "run":
			s.run = u.Value
		}
	}
	return s, nil
}

var numbered = regexp.MustCompile(`^[1-9][0-9]*$`)

// read lists the snapshots in a directory like /.snapshots.
func read(dir string) ([]Snapshot, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []Snapshot{}
	for _, e := range entries {
		if !numbered.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "info.xml"))
		if err != nil {
			continue // being made or deleted right now
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "snapshot")); err != nil {
			continue
		}
		if s, err := parseInfo(b); err == nil {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Num < out[j].Num })
	return out, nil
}
