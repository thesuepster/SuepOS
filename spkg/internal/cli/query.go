package cli

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/thesuepster/SuepOS/spkg/internal/history"
	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/ui"
)

const searchLimit = 20

// find searches every backend at once. One that fails becomes a warning and
// doesn't hide the other's results.
func (a *app) find(terms []string, limit int) (hits []pkg.Package, total int, warnings []string) {
	backends := a.backends()
	found := make([][]pkg.Package, len(backends))
	errs := make([]error, len(backends))
	var wg sync.WaitGroup
	for i, b := range backends {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found[i], errs[i] = b.Search(terms)
		}()
	}
	wg.Wait()
	for i, b := range backends {
		if errs[i] != nil {
			warnings = append(warnings, fmt.Sprintf("%s search failed: %v", sourceName(b.Source()), errs[i]))
		}
		hits = append(hits, found[i]...)
	}
	hits = pkg.Rank(hits, terms)
	total = len(hits)
	if limit > 0 && total > limit {
		hits = hits[:limit]
	}
	// Versions and installed state: one query per backend, for only the
	// packages that will be shown.
	for _, b := range backends {
		var idx []int
		var part []pkg.Package
		for i, p := range hits {
			if p.Source == b.Source() {
				idx, part = append(idx, i), append(part, p)
			}
		}
		if len(part) == 0 {
			continue
		}
		if err := b.Fill(part); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", sourceName(b.Source()), err))
		}
		for j, i := range idx {
			hits[i] = part[j]
		}
	}
	return hits, total, warnings
}

func (a *app) search() int {
	limit := searchLimit
	if a.all {
		limit = 0
	}
	hits, total, warnings := a.find(a.names, limit)
	code := exitOK
	if total == 0 {
		code = exitFailed
	}
	if a.json {
		if hits == nil {
			hits = []pkg.Package{}
		}
		a.emit(map[string]any{"schema": Schema, "packages": hits, "total": total, "warnings": append([]string{}, warnings...)})
		return code
	}
	query := strings.Join(a.names, " ")
	if total == 0 {
		a.out.Fail(fmt.Sprintf("Nothing found for %q", query))
	} else {
		rows := make([][]ui.Cell, len(hits))
		for i, p := range hits {
			rows[i] = hitRow(p)
		}
		a.out.Panel(fmt.Sprintf("SEARCH %s", query), a.out.Table(rows))
		if total > len(hits) {
			a.out.Note(fmt.Sprintf("Best %d of %d matches. See the rest with: spkg search --all %s", len(hits), total, query))
		}
	}
	for _, w := range warnings {
		a.out.Warn(w)
	}
	return code
}

func hitRow(p pkg.Package) []ui.Cell {
	mark, ver := ui.Cell{Text: " "}, ui.Cell{Text: p.Candidate}
	if p.IsInstalled {
		mark = ui.Cell{Text: "✓", Style: ui.Good}
		ver.Text = p.Installed
		if p.Candidate != "" && p.Candidate != p.Installed {
			mark = ui.Cell{Text: "↑", Style: ui.Accent}
			ver.Text = p.Installed + " → " + p.Candidate
		}
	}
	sum := p.Summary
	if p.Title != "" && !strings.EqualFold(p.Title, p.Name) {
		sum = p.Title + ": " + sum
	}
	return []ui.Cell{mark, {Text: p.Name, Style: ui.Bright}, ver, {Text: repoName(p), Style: ui.Accent}, {Text: sum, Style: ui.Dim}}
}

func repoName(p pkg.Package) string {
	if p.Source == pkg.Flatpak {
		if p.Repo == "" || p.Repo == "flathub" {
			return "Flathub"
		}
		return "Flatpak " + p.Repo
	}
	return firstOf(p.Repo, "local")
}

func (a *app) info() int {
	code := exitOK
	all := []*pkg.Details{}
	for _, name := range a.names {
		want, source := splitSource(name, a.source)
		var found []pkg.Package
		for _, b := range a.backends() {
			if source != "" && b.Source() != source {
				continue
			}
			hits, err := b.Find(want)
			if err != nil {
				a.out.Warn(fmt.Sprintf("%s: %v", sourceName(b.Source()), err))
				continue
			}
			for _, p := range hits {
				if !p.Virtual {
					found = append(found, p)
				}
			}
		}
		if len(found) == 0 {
			a.out.Fail(fmt.Sprintf("There is no package called %q. Try: spkg search %s", want, want))
			code = exitFailed
			continue
		}
		for i, p := range found {
			// Both sources can have it: show the native package in full
			// and mention the others, unless one of those is installed.
			if !a.json && i > 0 && !p.IsInstalled {
				a.out.Note(fmt.Sprintf("Also on %s as %s: spkg info flatpak:%s", repoName(p), p.Name, p.Name))
				continue
			}
			d, err := a.backend(p.Source).Info(p)
			if err != nil {
				a.out.Fail(fmt.Sprintf("%s: %v", p.Name, err))
				code = exitFailed
				continue
			}
			all = append(all, d)
			if !a.json {
				a.showInfo(d)
			}
		}
	}
	if a.json {
		a.emit(map[string]any{"schema": Schema, "packages": all})
	}
	return code
}

func (a *app) showInfo(d *pkg.Details) {
	var rows [][]ui.Cell
	add := func(k, v string, s ui.Style) {
		if v != "" {
			rows = append(rows, []ui.Cell{{Text: k, Style: ui.Dim}, {Text: v, Style: s}})
		}
	}
	add("Name", d.Title, ui.Bright)
	add("Package", d.Name, ui.Bright)
	if d.IsInstalled {
		state := "yes"
		if d.Automatic {
			state = "yes, as a dependency"
		}
		if d.Held {
			state += ", held at this version"
		}
		add("Installed", state, ui.Good)
		add("Version", d.Installed, "")
		if d.Candidate != "" && d.Candidate != d.Installed {
			add("Update", d.Candidate+" from "+repoName(d.Package), ui.Accent)
		}
	} else {
		add("Installed", "no", "")
		add("Version", d.Candidate, "")
	}
	from := repoName(d.Package)
	if d.Source == pkg.APT && d.IsInstalled {
		from = d.InstalledRepo
	}
	add("From", from, ui.Accent)
	add("Size", d.InstalledSize, "")
	add("Section", d.Section, "")
	add("Website", d.Homepage, "")
	lines := a.out.Table(rows)
	lines = append(lines, "")
	lines = append(lines, a.out.Wrap(d.Summary)...)
	if d.Description != "" {
		lines = append(lines, "")
		lines = append(lines, a.out.Wrap(d.Description)...)
	}
	a.out.Panel("INFO", lines)
}

const historyLimit = 20

func (a *app) history() int {
	entries, err := a.log.All()
	if err != nil {
		a.out.Fail(fmt.Sprintf("Couldn't read the history: %v", err))
		return exitFailed
	}
	if len(a.names) > 0 {
		var pick []history.Entry
		for _, e := range entries {
			for _, id := range a.names {
				if e.ID == id {
					pick = append(pick, e)
				}
			}
		}
		if len(pick) == 0 {
			a.out.Fail(fmt.Sprintf("There is no history entry %s. List them with: spkg history --all", strings.Join(a.names, ", ")))
			return exitFailed
		}
		if a.json {
			a.emit(map[string]any{"schema": Schema, "history": pick})
			return exitOK
		}
		for _, e := range pick {
			a.showEntry(e)
		}
		return exitOK
	}
	total := len(entries)
	if !a.all && total > historyLimit {
		entries = entries[:historyLimit]
	}
	if a.json {
		if entries == nil {
			entries = []history.Entry{}
		}
		a.emit(map[string]any{"schema": Schema, "history": entries, "total": total})
		return exitOK
	}
	if total == 0 {
		a.out.Note("Nothing here yet. Everything spkg installs, updates or removes will be listed.")
		return exitOK
	}
	var rows [][]ui.Cell
	for _, e := range entries {
		mark, style := statusMark(e.Status)
		by := ""
		if e.By != "" {
			by = "by " + e.By
		}
		rows = append(rows, []ui.Cell{{Text: mark, Style: style}, {Text: when(e.Start), Style: ui.Dim},
			{Text: e.ID, Style: ui.Accent}, {Text: firstOf(history.Summary(e.Changes), "nothing changed: "+e.Command)}, {Text: by, Style: ui.Dim}})
	}
	a.out.Panel("HISTORY", a.out.Table(rows))
	if total > len(entries) {
		a.out.Note(fmt.Sprintf("Latest %d of %d. See all with: spkg history --all", len(entries), total))
	}
	a.out.Note("Details of one: spkg history " + entries[0].ID)
	return exitOK
}

func when(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

func statusMark(s history.Status) (string, ui.Style) {
	switch s {
	case history.OK:
		return "✓", ui.Good
	case history.Running:
		return "…", ui.Accent
	case history.Partial:
		return "!", ui.Accent
	}
	return "✗", ui.Bad
}

func (a *app) showEntry(e history.Entry) {
	_, style := statusMark(e.Status)
	lines := a.out.Table([][]ui.Cell{
		{{Text: "When", Style: ui.Dim}, {Text: when(e.Start)}},
		{{Text: "Result", Style: ui.Dim}, {Text: string(e.Status), Style: style}},
		{{Text: "Command", Style: ui.Dim}, {Text: e.Command}},
	})
	if len(e.Changes) > 0 {
		lines = append(lines, "")
		lines = append(lines, a.changeTable(e.Changes)...)
	}
	for _, msg := range e.Errors {
		lines = append(lines, "")
		lines = append(lines, a.out.Wrap("✗ "+msg)...)
	}
	a.out.Panel("HISTORY "+e.ID, lines)
}
