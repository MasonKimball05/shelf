package library

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"Film (1999).mkv":                 "Film (1999).mkv",
		"Καλημέρα [yMYFrEyl-WE].mp4":      "Καλημέρα [yMYFrEyl-WE].mp4",
		"../../Windows/evil.mp4":          "_.._Windows_evil.mp4",
		`C:\Users\x\evil.mp4`:             "C__Users_x_evil.mp4",
		"film.mp4:hidden.mp4":             "film.mp4_hidden.mp4",
		".hidden.mp4":                     "hidden.mp4",
		"CON.mp4":                         "_CON.mp4",
		"nul.tar.mkv":                     "_nul.tar.mkv",
		"film.mp4. . ":                    "film.mp4",
		"film . .mp4":                     "film.mp4",
		"a\x00b\n.mkv":                    "a_b_.mkv",
		strings.Repeat("é", 300) + ".mkv": strings.Repeat("é", 118) + ".mkv",
	} {
		if got, err := CleanName(in); err != nil || got != want {
			t.Errorf("CleanName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", ".", "..", ".mp4", "/", "run.exe", "shelf.json", "film", "film.mp4.exe", "bad\xff.mp4"} {
		if got, err := CleanName(in); err == nil {
			t.Errorf("CleanName(%q) = %q, want an error", in, got)
		}
	}
}

func TestReceive(t *testing.T) {
	l, dir := newLib(t)
	movies := filepath.Join(dir, "Movies")

	f, err := l.Receive("Movies", "New.mkv", strings.NewReader("film"), 4)
	if err != nil || f.Name != "New.mkv" || f.Size != 4 || f.Root != "Movies" {
		t.Fatalf("got %+v, %v", f, err)
	}
	if _, err := l.Receive("Movies", "New.en.srt", strings.NewReader("subs"), 4); err != nil {
		t.Fatal(err)
	}
	if f, _ := l.Get(f.ID); len(f.Subtitles) != 1 {
		t.Errorf("the subtitle file wasn't linked to its video: %+v", f)
	}

	if _, err := l.Receive("Movies", "New.mkv", strings.NewReader("other"), 5); !errors.Is(err, ErrExists) {
		t.Errorf("same name: got %v, want ErrExists", err)
	}
	if data, _ := os.ReadFile(filepath.Join(movies, "New.mkv")); string(data) != "film" {
		t.Errorf("the existing file was changed to %q", data)
	}

	if _, err := l.Receive("Movies", "Cut.mkv", strings.NewReader("half"), 8); !errors.Is(err, ErrPartial) {
		t.Errorf("short body: got %v, want ErrPartial", err)
	}
	if _, err := l.Receive("Nope", "A.mkv", strings.NewReader("a"), 1); err == nil {
		t.Error("an unknown root was accepted")
	}
	entries, _ := os.ReadDir(movies)
	for _, e := range entries {
		if strings.Contains(e.Name(), "Cut") || strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

func TestCleanPartials(t *testing.T) {
	l, dir := newLib(t)
	stale := filepath.Join(dir, "Movies", ".shelf-upload-123.part")
	keep := filepath.Join(dir, "Movies", "mine.part")
	os.WriteFile(stale, nil, 0o644)
	os.WriteFile(keep, nil, 0o644)
	l.CleanPartials("Movies")
	if exists(stale) || !exists(keep) {
		t.Errorf("stale removed: %v, other kept: %v", !exists(stale), exists(keep))
	}
}
