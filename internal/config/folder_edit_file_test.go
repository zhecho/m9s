package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/config"
)

const editFileConfig = `accounts:
  - name: test
    imap:
      host: imap.x.io
    folders:
      include:
        - name: Work
`

func writeConfig(t *testing.T, dir string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(editFileConfig), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEditFile_writesAndKeepsMode(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, 0o600)
	changes, err := config.EditFile(path, config.FolderEdit{Account: "test", Add: "Finance"})
	if err != nil {
		t.Fatalf("EditFile: %v", err)
	}
	if len(changes) != 1 || changes[0] != "folders.include: added Finance" {
		t.Fatalf("changes %q", changes)
	}
	data, _ := os.ReadFile(path)
	if !strings.HasSuffix(string(data), "        - name: Work\n        - name: Finance\n") {
		t.Fatalf("file:\n%s", data)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("files left in the config dir: %v", entries)
	}
}

func TestEditFile_followsSymlink(t *testing.T) {
	real := writeConfig(t, t.TempDir(), 0o644)
	link := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := config.EditFile(link, config.FolderEdit{Account: "test", Add: "Finance"}); err != nil {
		t.Fatalf("EditFile: %v", err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link is no longer a link: %v %v", info, err)
	}
	if data, _ := os.ReadFile(real); !strings.Contains(string(data), "- name: Finance") {
		t.Fatalf("the real file was not edited:\n%s", data)
	}
}

func TestEditFile_noChangeNoWrite(t *testing.T) {
	path := writeConfig(t, t.TempDir(), 0o644)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	changes, err := config.EditFile(path, config.FolderEdit{Account: "test", Rename: map[string]string{"Other": "X"}})
	if err != nil || changes != nil {
		t.Fatalf("changes %q, err %v", changes, err)
	}
	if info, _ := os.Stat(path); !info.ModTime().Equal(old) {
		t.Fatalf("file written: mtime %v, want %v", info.ModTime(), old)
	}
}

func TestEditFile_noPath(t *testing.T) {
	if _, err := config.EditFile("", config.FolderEdit{Account: "test", Add: "X"}); err == nil || err.Error() != "no config file" {
		t.Fatalf("err %v, want \"no config file\"", err)
	}
}

// Review I2: include: [] with a rule moving to the renamed folder is saved.
func TestEditFile_emptyIncludeRuleRename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	yaml := "accounts:\n  - name: test\n    folders:\n      include: []\n    rules:\n      - name: n\n        when:\n          - any: x\n        move: Work\n"
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.EditFile(path, config.FolderEdit{Account: "test", Rename: map[string]string{"Work": "Job"}}); err != nil {
		t.Fatalf("EditFile: %v", err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "move: Job\n") {
		t.Fatalf("file:\n%s", data)
	}
}
