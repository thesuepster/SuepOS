package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/apt"
	"github.com/thesuepster/SuepOS/spkg/internal/ui"
)

// check is one line of the doctor's report.
type check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, info, warn or fail
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"` // what the user can do

	repair func() error // what --fix does
}

func (a *app) doctor() int {
	checks := a.examine()
	if a.fix {
		fixed := false
		for _, c := range checks {
			if c.repair == nil {
				continue
			}
			a.out.Header("Fixing: " + c.Name)
			if !a.yes && !a.json && !a.confirm(c.Detail+". Fix it?", true) {
				continue
			}
			fixed = true
			if err := c.repair(); err != nil {
				a.out.Fail(err.Error())
			}
		}
		if fixed {
			checks = a.examine()
		}
	}
	code := exitOK
	fixable := false
	for _, c := range checks {
		if c.Status == "fail" {
			code = exitFailed
		}
		fixable = fixable || c.repair != nil
	}
	if a.json {
		a.emit(map[string]any{"schema": Schema, "ok": code == exitOK, "checks": checks})
		return code
	}
	marks := map[string]ui.Cell{
		"ok": {Text: "✓", Style: ui.Good}, "info": {Text: "·", Style: ui.Dim},
		"warn": {Text: "!", Style: ui.Amber}, "fail": {Text: "✗", Style: ui.Bad},
	}
	var rows [][]ui.Cell
	for _, c := range checks {
		rows = append(rows, []ui.Cell{marks[c.Status], {Text: c.Name, Style: ui.Bright}, {Text: c.Detail}})
	}
	a.out.Panel("DOCTOR", a.out.Table(rows))
	for _, c := range checks {
		if c.Fix != "" {
			a.out.Note(c.Name + ": " + c.Fix)
		}
	}
	if fixable && !a.fix {
		a.out.Warn("spkg can repair some of this: spkg doctor --fix")
	}
	return code
}

func (a *app) examine() []check {
	var out []check
	add := func(name, status, detail, fix string) { out = append(out, check{name, status, detail, fix, nil}) }

	if !a.apt.Available() {
		add("APT", "fail", "apt-get or dpkg-query is missing", "")
		return out
	}
	holder := apt.LockHolder(a.root)
	if holder != nil {
		add("Lock", "info", fmt.Sprintf("%s (process %d) is using APT right now", holder.Name, holder.PID), "")
	} else {
		add("Lock", "ok", "free", "")
	}

	// While something else is installing, half-finished packages are normal.
	if holder == nil {
		why, err := a.apt.Interrupted(a.root)
		switch {
		case err != nil:
			add("Packages", "fail", err.Error(), "")
		case why != "":
			out = append(out, check{"Packages", "fail", why, "", a.apt.Repair})
		default:
			if _, err := a.apt.Run.Output("apt-get", "-q", "-o", "Debug::NoLocking=1", "check"); err != nil {
				out = append(out, check{"Packages", "fail", "some dependencies are missing or broken", "", a.apt.Repair})
			} else {
				add("Packages", "ok", "all fully installed, dependencies complete", "")
			}
		}
	}

	if held, err := a.apt.Run.Output("apt-mark", "showhold"); err == nil {
		if h := strings.Fields(held); len(h) > 0 {
			add("Held back", "warn", strings.Join(h, ", "), "these never update until you run: sudo apt-mark unhold "+strings.Join(h, " "))
		} else {
			add("Held back", "ok", "none", "")
		}
	}

	switch age, ok := apt.ListsAge(a.root); {
	case !ok:
		out = append(out, check{"Package lists", "warn", "never downloaded", "", a.apt.Refresh})
	case age > staleLists:
		out = append(out, check{"Package lists", "warn", "last refreshed " + ago(age) + " ago", "", a.apt.Refresh})
	default:
		add("Package lists", "ok", "refreshed "+ago(age)+" ago", "")
	}

	out = append(out, a.repoChecks()...)
	out = append(out, a.flatpakChecks()...)

	for _, dir := range []string{"/", "/var"} {
		var st syscall.Statfs_t
		if syscall.Statfs(dir, &st) != nil {
			continue
		}
		free := float64(st.Bavail) * float64(st.Bsize) / 1e9
		switch {
		case free < 0.5:
			add("Disk space", "fail", fmt.Sprintf("only %.1f GB free on %s", free, dir), "make room, then try again. spkg clean may help")
		case free < 3:
			add("Disk space", "warn", fmt.Sprintf("%.1f GB free on %s", free, dir), "")
		case dir == "/":
			add("Disk space", "ok", fmt.Sprintf("%.0f GB free", free), "")
		}
	}

	if entries, err := a.log.Own(); err != nil {
		add("History", "warn", err.Error(), "")
	} else if n := len(entries); n > 0 && entries[n-1].Status == "interrupted" {
		add("History", "warn", "the last transaction was interrupted", "see: spkg history "+entries[n-1].ID)
	} else {
		add("History", "ok", plural(n, "transaction")+" recorded", "")
	}

	if a.apt.Run.Has("snapper") {
		add("Snapshots", "ok", "snapper is installed", "")
	} else {
		add("Snapshots", "info", "not set up yet, so changes can't be undone", "")
	}
	if _, err := os.Stat("/run/reboot-required"); err == nil {
		add("Restart", "info", "an update takes effect after a restart", "")
	}
	return out
}

var updateURI = regexp.MustCompile(`(?m)^'([^']+)/InRelease'`)

// repoChecks tries every configured repo, whether or not its lists were ever
// downloaded.
func (a *app) repoChecks() []check {
	out, err := a.apt.Run.Output("apt-get", "-o", "Debug::NoLocking=1", "--print-uris", "update")
	if err != nil {
		return []check{{Name: "Repos", Status: "fail", Detail: err.Error(), Fix: "look in /etc/apt/sources.list.d"}}
	}
	var urls []string
	seen := map[string]bool{}
	for _, m := range updateURI.FindAllStringSubmatch(out, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			urls = append(urls, m[1])
		}
	}
	if len(urls) == 0 {
		return []check{{Name: "Repos", Status: "fail", Detail: "no APT repos are configured", Fix: "look in /etc/apt/sources.list.d"}}
	}
	return a.reach("Repo", urls, func(u string) []string { return []string{u + "/InRelease", u + "/Release"} })
}

// reach checks URLs side by side. Each counts as fine if any of its files is
// there.
func (a *app) reach(kind string, urls []string, files func(string) []string) []check {
	out := make([]check, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			label := shortURL(u)
			var err error
			for _, f := range files(u) {
				if err = head(f); err == nil {
					out[i] = check{Name: kind, Status: "ok", Detail: label}
					return
				}
			}
			out[i] = check{Name: kind, Status: "fail", Detail: label + ": " + err.Error(), Fix: "check your internet connection, or the address of " + label}
		}()
	}
	wg.Wait()
	return out
}

func shortURL(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	return p.Host + strings.Replace(p.Path, "/dists/", " ", 1)
}

func head(u string) error {
	if path, ok := strings.CutPrefix(u, "file:"); ok {
		_, err := os.Stat("/" + strings.TrimLeft(path, "/"))
		return err
	}
	if !strings.HasPrefix(u, "http") {
		return nil // cdrom and the like: nothing to reach
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("no answer")
		}
		if e, ok := err.(*url.Error); ok {
			err = e.Err
		}
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("answered %s", resp.Status)
	}
	return nil
}

func (a *app) flatpakChecks() []check {
	if !a.flatpak.Available() {
		return []check{{Name: "Flatpak", Status: "warn", Detail: "not installed", Fix: "add it with: spkg install flatpak"}}
	}
	var out []check
	text, err := a.flatpak.Run.Output("flatpak", "remotes", "--system", "--columns=name,url")
	if err != nil {
		return []check{{Name: "Flatpak", Status: "fail", Detail: err.Error()}}
	}
	hub := false
	var urls []string
	for _, line := range strings.Split(text, "\n") {
		if name, u, ok := strings.Cut(line, "\t"); ok {
			hub = hub || name == "flathub"
			urls = append(urls, strings.TrimRight(strings.TrimSpace(u), "/"))
		}
	}
	out = append(out, a.reach("Flatpak", urls, func(u string) []string { return []string{u + "/summary", u + "/config"} })...)
	if !hub {
		out = append(out, check{"Flathub", "warn", "not set up, so Flatpak apps can't be found", "", a.flatpak.AddFlathub})
	}
	if apps, err := a.flatpak.UserApps(); err == nil && len(apps) > 0 {
		out = append(out, check{Name: "Flatpak", Status: "warn", Detail: "installed for your user only: " + strings.Join(apps, ", "),
			Fix: "spkg only manages system-wide apps. Reinstall these with spkg, then run: flatpak uninstall --user <app>"})
	}
	return out
}
