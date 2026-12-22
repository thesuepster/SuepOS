// Command snapshot is the part of spkg's snapshot support that needs root. It
// is installed as /usr/libexec/spkg/snapshot and run by spkg (through sudo),
// by APT, by systemd and by the installer. People use `spkg snap` and
// `spkg undo`.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/thesuepster/SuepOS/spkg/internal/run"
	"github.com/thesuepster/SuepOS/spkg/internal/snap"
)

func main() {
	if err := do(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func do(args []string) error {
	if len(args) == 0 {
		return errors.New("this is spkg's helper. Use: spkg snap, spkg undo")
	}
	if os.Geteuid() != 0 {
		return errors.New("needs root")
	}
	s := &snap.System{Run: run.System{}}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "list" && len(args) == 0:
		st, err := s.State(true)
		return show(st, err)
	case cmd == "create" && len(args) == 2: // change ID, reason
		return show(s.Before(args[0], args[1]))
	case cmd == "new" && len(args) == 1: // reason
		return show(s.New(args[0]))
	case cmd == "hook" && len(args) == 0:
		s.Hook(os.Stdin, os.Stdout)
		return nil
	case cmd == "weekly" && len(args) == 0:
		return s.Week()
	case cmd == "finish" && len(args) == 0:
		return s.Finish()
	case cmd == "menu" && len(args) == 0:
		return s.Menu()
	case cmd == "setup" && len(args) == 0:
		return s.Setup()
	}
	if len(args) != 1 {
		return fmt.Errorf("wrong usage: %s", cmd)
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 {
		return fmt.Errorf("%q isn't a snapshot number", args[0])
	}
	switch cmd {
	case "changes":
		return show(s.Changes(n))
	case "pin", "unpin":
		return s.Pin(n, cmd == "pin")
	case "delete":
		return s.Delete(n)
	case "rollback":
		_, err := s.Rollback(n)
		return err
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func show(v any, err error) error {
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(v)
}
