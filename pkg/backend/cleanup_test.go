package backend

import (
	"path/filepath"
	"testing"
)

const cutoff int64 = 1000

type seed struct{ link, pub string }

var seeds = []seed{
	{"https://old.example/a", "999"},             // too old
	{"https://keep.example/a", "1500"},           // kept
	{"https://slack.engineering/p1", "1600"},     // removed by prefix
	{"https://slack.engineering.fake/p", "1700"}, // not a prefix match of "https://slack.engineering/"
}

var prefixes = []string{"https://slack.engineering/"}

func wantLinks() map[string]bool {
	return map[string]bool{
		"https://keep.example/a":           true,
		"https://slack.engineering.fake/p": true,
	}
}

func TestFsCleanup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "position.yaml")
	for _, s := range seeds {
		if _, err := FsDataWriting(path, "t", s.link, s.pub); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := FsCleanup(path, cutoff, prefixes)
	if err != nil || removed != 2 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	data, _ := verifyYaml(path)
	want := wantLinks()
	if len(data.Positions) != len(want) {
		t.Fatalf("got %+v", data.Positions)
	}
	for _, p := range data.Positions {
		if !want[p.Link] {
			t.Fatalf("unexpected %s", p.Link)
		}
	}
}

func TestFsDataWritingDedupAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "position.yaml")

	if exists, err := FsDataWriting(path, "t", "https://a.example/1", "1500"); err != nil || exists {
		t.Fatalf("first write exists=%v err=%v", exists, err)
	}
	if exists, err := FsDataWriting(path, "t", "https://a.example/1", "1500"); err != nil || !exists {
		t.Fatalf("second write exists=%v err=%v", exists, err)
	}
	if _, err := FsDataWriting(path, "t", "https://a.example/2", "not-a-number"); err == nil {
		t.Fatal("want error for non-numeric pubDate")
	}
	data, _ := verifyYaml(path)
	if len(data.Positions) != 1 {
		t.Fatalf("positions = %+v", data.Positions)
	}
}

func TestSQLiteWritingDedup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	if exists, err := SQLiteWriting(path, "t", "https://a.example/1", "1500"); err != nil || exists {
		t.Fatalf("first write exists=%v err=%v", exists, err)
	}
	if exists, err := SQLiteWriting(path, "t", "https://a.example/1", "1500"); err != nil || !exists {
		t.Fatalf("second write exists=%v err=%v", exists, err)
	}
}

func TestSQLiteCleanup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	for _, s := range seeds {
		if _, err := SQLiteWriting(path, "t", s.link, s.pub); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := SQLiteCleanup(path, cutoff, prefixes)
	if err != nil || removed != 2 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	// re-run is a no-op (idempotent)
	if n, err := SQLiteCleanup(path, cutoff, prefixes); err != nil || n != 0 {
		t.Fatalf("second run removed=%d err=%v", n, err)
	}
}
