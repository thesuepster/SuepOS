// Package run starts the external tools spkg coordinates.
package run

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// Runner starts commands. Tests swap in a fake.
type Runner interface {
	// Output runs a query and returns its stdout. A non-zero exit gives an
	// *Error, with whatever was printed still returned.
	Output(name string, args ...string) (string, error)
	// Attached runs a command on the user's terminal.
	Attached(name string, args ...string) error
	// Has reports whether a tool is installed.
	Has(name string) bool
}

// Error is a command that ran and failed, or could not be started.
type Error struct {
	Command string
	Code    int // -1 if it never ran or was killed by a signal
	Stderr  string
	Signal  bool // stopped by a signal, such as Ctrl+C
	Err     error
}

func (e *Error) Error() string {
	if msg := Complaint(e.Stderr); msg != "" {
		return msg
	}
	if e.Signal {
		return e.Command + " was interrupted"
	}
	if e.Code >= 0 {
		return fmt.Sprintf("%s failed (exit code %d)", e.Command, e.Code)
	}
	return fmt.Sprintf("%s: %v", e.Command, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// Complaint picks the error lines out of a tool's stderr and drops APT's and
// Flatpak's prefixes. Without any, it returns the last line.
func Complaint(stderr string) string {
	var errs []string
	last := ""
	for _, l := range strings.Split(stderr, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		last = l
		for _, p := range []string{"E: ", "error: ", "Error: "} {
			if strings.HasPrefix(l, p) {
				errs = append(errs, strings.TrimPrefix(l, p))
			}
		}
	}
	if len(errs) > 0 {
		return strings.Join(errs, "\n")
	}
	return last
}

// Interrupted reports whether err came from a command stopped by a signal.
func Interrupted(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Signal || e.Code == 130)
}

// System runs real commands.
type System struct {
	// Out receives the stdout of attached commands. JSON mode points it at
	// stderr so the JSON on stdout stays clean.
	Out io.Writer
}

func (s System) Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (s System) Output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	// Fixed, untranslated output is the only kind worth parsing.
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "LANGUAGE=")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.String(), wrap(name, errb.String(), err)
}

func (s System) Attached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if s.Out != nil {
		cmd.Stdout = s.Out
	}
	// Ctrl+C reaches the child directly. spkg itself stays alive so it can
	// record how things ended. (Notify, not Ignore: a child would inherit
	// an ignored signal.)
	ch := make(chan os.Signal, 4)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(ch)
	return wrap(name, "", cmd.Run())
}

func wrap(name, stderr string, err error) error {
	if err == nil {
		return nil
	}
	e := &Error{Command: name, Code: -1, Stderr: stderr, Err: err}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		e.Code = ee.ExitCode()
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			e.Signal = true
		}
	}
	return e
}
