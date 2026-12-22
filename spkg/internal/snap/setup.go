package snap

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// snapperConfig is snapper's config for "/". Snapper only prunes: the timers
// and hooks that would make extra snapshots are off.
var snapperConfig = `# Written by spkg, which runs snapper for you. See: spkg snap
SUBVOLUME="/"
FSTYPE="btrfs"
QGROUP=""
SPACE_LIMIT="0.5"
FREE_LIMIT="0.2"
ALLOW_USERS=""
ALLOW_GROUPS=""
SYNC_ACL="no"
BACKGROUND_COMPARISON="no"
NUMBER_CLEANUP="yes"
NUMBER_MIN_AGE="0"
NUMBER_LIMIT="` + strconv.Itoa(keep) + `"
NUMBER_LIMIT_IMPORTANT="` + strconv.Itoa(keep) + `"
TIMELINE_CREATE="no"
TIMELINE_CLEANUP="no"
EMPTY_PRE_POST_CLEANUP="no"
`

// setDefaults edits /etc/default/snapper: use the root config, and turn off
// Debian's own hook, which makes a before and an after snapshot every time.
func setDefaults(text string) string {
	for _, kv := range [][2]string{{"SNAPPER_CONFIGS", "root"}, {"DISABLE_APT_SNAPSHOT", "yes"}} {
		line := fmt.Sprintf("%s=%q", kv[0], kv[1])
		re := regexp.MustCompile(`(?m)^` + kv[0] + `=.*$`)
		if re.MatchString(text) {
			text = re.ReplaceAllString(text, line)
		} else {
			text = strings.TrimRight(text, "\n") + "\n" + line + "\n"
		}
	}
	return text
}

// Setup turns snapshots on. The installer runs it inside the new system.
func (s *System) Setup() error {
	if err := s.layout(); err != nil {
		return err
	}
	text, err := os.ReadFile("/etc/default/snapper")
	if err != nil {
		return fmt.Errorf("snapper isn't installed: %w", err)
	}
	if err := os.Chmod(snapsDir, 0o750); err != nil { // old files keep old permissions
		return err
	}
	if err := os.WriteFile("/etc/default/snapper", []byte(setDefaults(string(text))), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll("/etc/snapper/configs", 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(config, []byte(snapperConfig), 0o640); err != nil {
		return err
	}
	_, err = s.Run.Output("systemctl", "disable",
		"snapper-boot.timer", "snapper-timeline.timer", "snapper-cleanup.timer", "snapperd.service")
	// Quotas are how btrfs knows a snapshot's size. Snapshots work without.
	return errors.Join(err, s.btrfs("quota", "enable", snapsDir), s.Menu())
}
