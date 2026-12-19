package durable

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// record lists the syncs and renames under root in order. A file's entry
// carries the content it had when it was synced.
func record(t *testing.T, root string) *[]string {
	t.Helper()
	steps := &[]string{}
	rel := func(path string) string {
		r, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	oldSync, oldRename := syncFile, rename
	t.Cleanup(func() { syncFile, rename = oldSync, oldRename })
	syncFile = func(f *os.File) error {
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if info.IsDir() {
			*steps = append(*steps, "dir "+rel(f.Name()))
		} else {
			content, err := os.ReadFile(f.Name())
			if err != nil {
				return err
			}
			*steps = append(*steps, "content "+rel(f.Name())+"="+string(content))
		}
		return oldSync(f)
	}
	rename = func(from, to string) error {
		*steps = append(*steps, "rename "+rel(to))
		return oldRename(from, to)
	}
	return steps
}

func wantSteps(t *testing.T, got *[]string, want ...string) {
	t.Helper()
	if !slices.Equal(*got, want) {
		t.Fatalf("steps\n got %q\nwant %q", *got, want)
	}
}

func TestWriteSyncsContentThenRenamesThenSyncsTheDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "key")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Left behind by a run that was cut short, readable by all.
	if err := os.WriteFile(path+".next", []byte("torn"), 0o644); err != nil {
		t.Fatal(err)
	}
	steps := record(t, root)
	if err := Write(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, steps, "content key.next=new", "rename key", "dir .")
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("content %q", b)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode())
	}
	if _, err := os.Lstat(path + ".next"); !os.IsNotExist(err) {
		t.Fatalf("the staged file stayed: %v", err)
	}
}

func TestWriteSyncsTheDirectoriesItMakes(t *testing.T) {
	root := t.TempDir()
	steps := record(t, root)
	if err := Write(filepath.Join(root, "a", "b", "key"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, steps, "dir a", "dir .", "content a/b/key.next=new", "rename a/b/key", "dir a/b")
}

func TestCommitRenamesTheSetBeforeItSyncsDirectories(t *testing.T) {
	root := t.TempDir()
	steps := record(t, root)
	key, cert := filepath.Join(root, "key"), filepath.Join(root, "cert")
	for _, path := range []string{key, cert} {
		if err := Stage(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Commit(key, cert); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, steps, "content key.next=x", "content cert.next=x", "rename key", "rename cert", "dir .", "dir .")
}

func TestRenameSyncsTheDirectoryAfter(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "upload"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	steps := record(t, root)
	if err := Rename(filepath.Join(root, "upload"), filepath.Join(root, "release")); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, steps, "rename release", "dir .")
}

func TestWriteKeepsTheOldFileWhenTheSyncFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := syncFile
	t.Cleanup(func() { syncFile = old })
	syncFile = func(*os.File) error { return os.ErrInvalid }
	if err := Write(path, []byte("new"), 0o600); err == nil {
		t.Fatal("a failed sync must be an error")
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Fatalf("content %q", b)
	}
}
