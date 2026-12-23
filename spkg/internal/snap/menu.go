package snap

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The boot menu's list of snapshots lives in @snapshots itself, outside the
// system it can bring back, so an undo never leaves an outdated list behind.
const menuFile = "grub-snapshots.cfg"

var (
	linuxLine  = regexp.MustCompile(`(?m)^\s*linux\s+(\S+)\s+(.*)$`)
	initrdLine = regexp.MustCompile(`(?m)^\s*initrd\s+(.*)$`)
	rootSubvol = regexp.MustCompile(`\brootflags=subvol=\S+`)
)

// menuEntry makes the boot menu entry for one snapshot. It starts the kernel
// saved in the snapshot, with the options its own boot menu had.
func menuEntry(s Snapshot, grubCfg string) (string, error) {
	linux := linuxLine.FindStringSubmatch(grubCfg)
	initrd := initrdLine.FindStringSubmatch(grubCfg)
	if linux == nil || initrd == nil {
		return "", fmt.Errorf("no kernel in its boot menu")
	}
	kernel, options := linux[1], strings.TrimSpace(linux[2])
	const from = "/" + rootName + "/"
	to := fmt.Sprintf("/%s/%d/snapshot/", snapsName, s.Num)
	if !strings.HasPrefix(kernel, from) || !rootSubvol.MatchString(options) {
		return "", fmt.Errorf("its kernel isn't in %s", rootName)
	}
	options = rootSubvol.ReplaceAllLiteralString(options, "rootflags=subvol="+strings.Trim(to, "/"))
	options += fmt.Sprintf(" spkg.snapshot=%d", s.Num)
	var images []string
	for _, i := range strings.Fields(initrd[1]) {
		images = append(images, strings.Replace(i, from, to, 1))
	}
	return fmt.Sprintf(`menuentry '%s' --class suepos --id 'spkg-snapshot-%d' {
	load_video
	insmod gzio
	insmod btrfs
	echo 'Starting snapshot %d...'
	linux %s %s
	initrd %s
}
`, menuTitle(s), s.Num, s.Num, strings.Replace(kernel, from, to, 1), options, strings.Join(images, " ")), nil
}

func menuTitle(s Snapshot) string {
	t := fmt.Sprintf("%-4d %s  %s", s.Num, s.Date.Local().Format("2 Jan 15:04"), s.Reason)
	t = strings.Map(func(r rune) rune {
		switch {
		case r == '\'':
			return -1
		case r < ' ' || r > '~': // GRUB's text mode has little else
			return '?'
		}
		return r
	}, t)
	if len(t) > 74 {
		t = t[:71] + "..."
	}
	return t
}

// writeMenu lists the snapshots for the boot menu, newest first.
func writeMenu(dir string, snaps []Snapshot) error {
	var b strings.Builder
	for i := len(snaps) - 1; i >= 0; i-- {
		root := filepath.Join(dir, fmt.Sprint(snaps[i].Num), "snapshot")
		cfg, err := os.ReadFile(filepath.Join(root, "boot/grub/grub.cfg"))
		if err != nil {
			continue
		}
		if e, err := menuEntry(snaps[i], string(cfg)); err == nil {
			b.WriteString(e)
		}
	}
	path := filepath.Join(dir, menuFile)
	if err := os.WriteFile(path+".new", []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
