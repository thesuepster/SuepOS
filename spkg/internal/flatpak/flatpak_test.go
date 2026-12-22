package flatpak

import (
	"strings"
	"testing"

	"github.com/thesuepster/SuepOS/spkg/internal/pkg"
	"github.com/thesuepster/SuepOS/spkg/internal/run"
)

func fake() *run.Fake {
	return &run.Fake{Answers: map[string]string{
		"flatpak search*": "org.videolan.VLC\tVLC\t3.0.21\tbeta\tflathub-beta\tMedia player\n" +
			"org.videolan.VLC\tVLC\t3.0.20\tstable\tflathub,other\tMedia player\n" +
			"com.spotify.Client\tSpotify\t1.2\tstable\tflathub\tOnline music\n",
		"flatpak list*": "com.gone.App\tGone\t1\tstable\tflathub\tNo longer on Flathub\n",
	}}
}

func TestSearchPrefersStable(t *testing.T) {
	got, err := (&Backend{Run: fake()}).Search([]string{"vlc"})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Candidate != "3.0.20" || got[0].Remote != "flathub" || got[0].Branch != "stable" {
		t.Errorf("got %+v", got[0])
	}
}

func TestSearchSeveralWords(t *testing.T) {
	f := fake()
	got, _ := (&Backend{Run: f}).Search([]string{"online", "spotify"})
	if len(got) != 1 || got[0].Name != "com.spotify.Client" {
		t.Errorf("got %+v", got)
	}
	if !strings.HasSuffix(f.Calls[0], "-- spotify") {
		t.Errorf("flatpak only understands one word, got %q", f.Calls[0])
	}
}

func TestNoMatches(t *testing.T) {
	if got := parseSearch("No matches found\n"); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestFind(t *testing.T) {
	b := &Backend{Run: fake()}
	for name, want := range map[string]string{
		"spotify": "com.spotify.Client", "org.videolan.VLC": "org.videolan.VLC", "vlc": "org.videolan.VLC",
		"com.gone.App": "com.gone.App", "spot": "",
	} {
		got, err := b.Find(name)
		id := ""
		if len(got) == 1 {
			id = got[0].Name
		}
		if err != nil || id != want {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestAlwaysSystemWide(t *testing.T) {
	f := fake()
	b := &Backend{Run: f, Unattended: true}
	for _, a := range []pkg.Action{pkg.Install, pkg.Upgrade, pkg.Remove, pkg.Purge} {
		p := &pkg.Plan{Request: pkg.Request{Op: pkg.OpInstall}, Changes: []pkg.Change{{Action: a, Name: "a.b.C", Remote: "flathub", Branch: "stable"}}}
		if err := b.Apply(p, pkg.Tag{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range f.Calls {
		if !strings.Contains(c, "--system") || strings.Contains(c, "sudo") {
			t.Errorf("not system-wide as a normal user: %q", c)
		}
	}
	if f.Calls[0] != "! flatpak install --system --assumeyes --noninteractive -- flathub a.b.C//stable" {
		t.Errorf("got %q", f.Calls[0])
	}
}
