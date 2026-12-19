package pluginstate

import (
	"os"
	"path/filepath"
	"testing"
)

type run struct {
	Key  string `json:"key"`
	Done bool   `json:"done,omitempty"`
}

// The file name is the SHA-256 of the key: sites already hold runs under
// these names, so it never changes.
func TestPathIsTheHashOfTheKey(t *testing.T) {
	s := Runs[run]{Dir: "/state"}
	want := "/state/2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae.json"
	if got := s.Path("foo"); got != want {
		t.Fatalf("Path(foo) = %s, want %s", got, want)
	}
}

func TestARunComesBack(t *testing.T) {
	s := Runs[run]{Dir: t.TempDir()}
	if r, err := s.Load("k1"); err != nil || r != nil {
		t.Fatalf("Load of an unknown key = %v, %v; want nil, nil", r, err)
	}
	if err := s.Save("k1", &run{Key: "k1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("k1", &run{Key: "k1", Done: true}); err != nil {
		t.Fatal(err)
	}
	r, err := s.Load("k1")
	if err != nil || r == nil || !r.Done {
		t.Fatalf("Load = %+v, %v; want the last run saved", r, err)
	}
	raw, err := os.ReadFile(s.Path("k1"))
	if err != nil || string(raw) != `{"key":"k1","done":true}` {
		t.Fatalf("file = %q, %v", raw, err)
	}
	// Only the run's file is left: no temporary file stays behind.
	entries, err := os.ReadDir(s.Dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(s.Path("k1")) {
		t.Fatalf("state directory = %v, %v", entries, err)
	}
}

func TestNoDirectoryIsAnError(t *testing.T) {
	s := Runs[run]{}
	if _, err := s.Load("k1"); err == nil {
		t.Fatal("Load without a directory succeeded")
	}
	if err := s.Save("k1", &run{}); err == nil {
		t.Fatal("Save without a directory succeeded")
	}
}
