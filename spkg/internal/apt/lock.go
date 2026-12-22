package apt

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

func sorted(s []string) []string { sort.Strings(s); return s }

// Holder is the process that has APT or dpkg locked.
type Holder struct {
	PID  int
	Name string
}

var lockFiles = []string{
	"var/lib/dpkg/lock-frontend",
	"var/lib/dpkg/lock",
	"var/lib/apt/lists/lock",
	"var/cache/apt/archives/lock",
}

// LockHolder finds who holds a package lock, or nil. A normal user can't open
// the lock files, so this matches their inodes against /proc/locks, which
// anyone can read.
//
// Only inode numbers are compared: on btrfs the device number in /proc/locks
// is not the one stat reports. To rule out a chance match in another
// filesystem, the holder must also be running as root.
func LockHolder(root string) *Holder {
	inodes := map[uint64]bool{}
	for _, f := range lockFiles {
		if st, err := os.Stat(filepath.Join(root, f)); err == nil {
			if s, ok := st.Sys().(*syscall.Stat_t); ok {
				inodes[s.Ino] = true
			}
		}
	}
	f, err := os.Open(filepath.Join(root, "proc/locks"))
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		pid, ino, ok := parseLock(sc.Text())
		if !ok || !inodes[ino] {
			continue
		}
		proc := filepath.Join(root, "proc", strconv.Itoa(pid))
		st, err := os.Stat(proc)
		if err != nil {
			continue
		}
		if s, ok := st.Sys().(*syscall.Stat_t); ok && s.Uid != 0 && root == "/" {
			continue
		}
		return &Holder{PID: pid, Name: procName(proc)}
	}
	return nil
}

// parseLock reads "1: POSIX  ADVISORY  WRITE 1234 08:01:5678 0 EOF".
func parseLock(line string) (pid int, inode uint64, ok bool) {
	f := strings.Fields(line)
	if len(f) < 6 || f[1] == "->" || f[3] != "WRITE" {
		return 0, 0, false
	}
	pid, err := strconv.Atoi(f[4])
	if err != nil || pid <= 0 {
		return 0, 0, false
	}
	inode, err = strconv.ParseUint(f[5][strings.LastIndex(f[5], ":")+1:], 10, 64)
	return pid, inode, err == nil
}

func procName(proc string) string {
	comm, _ := os.ReadFile(filepath.Join(proc, "comm"))
	name := strings.TrimSpace(string(comm))
	// Python tools such as unattended-upgrades are known by their script.
	if cmd, err := os.ReadFile(filepath.Join(proc, "cmdline")); err == nil {
		args := strings.Split(string(cmd), "\x00")
		if strings.HasPrefix(filepath.Base(args[0]), "python") {
			for _, a := range args[1:] {
				if a != "" && a[0] != '-' {
					return filepath.Base(a)
				}
			}
		}
	}
	if name == "" {
		return "another program"
	}
	return name
}
