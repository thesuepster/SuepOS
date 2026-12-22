package run

import (
	"fmt"
	"strings"
)

// Fake answers commands from a table, for tests. Keys are full command lines;
// a key ending in * matches any command that starts with the part before it.
type Fake struct {
	Answers map[string]string
	Errors  map[string]error
	Missing map[string]bool
	// Calls records every command, in order. Attached ones start with "! ".
	Calls []string
	// OnAttached lets a test change Answers when a command "runs".
	OnAttached func(line string)
}

func (f *Fake) Has(name string) bool { return !f.Missing[name] }

func lookup[T any](m map[string]T, line string) (T, bool) {
	if v, ok := m[line]; ok {
		return v, true
	}
	best := -1
	var out T
	for k, v := range m {
		if p, ok := strings.CutSuffix(k, "*"); ok && strings.HasPrefix(line, p) && len(p) > best {
			best, out = len(p), v
		}
	}
	return out, best >= 0
}

func (f *Fake) Output(name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.Calls = append(f.Calls, line)
	out, ok := lookup(f.Answers, line)
	err, bad := lookup(f.Errors, line)
	if !ok && !bad {
		return "", &Error{Command: name, Code: 127, Stderr: fmt.Sprintf("E: fake has no answer for %q", line)}
	}
	return out, err
}

func (f *Fake) Attached(name string, args ...string) error {
	line := strings.Join(append([]string{name}, args...), " ")
	f.Calls = append(f.Calls, "! "+line)
	if f.OnAttached != nil {
		f.OnAttached(line)
	}
	err, _ := lookup(f.Errors, line)
	return err
}
