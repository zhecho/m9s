package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEditFile_checkFailsNothingWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	orig := []byte("accounts:\n  - name: test\n    folders:\n      badge_poll: 60s\n      include:\n        - name: Work\n")
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	real := editText
	t.Cleanup(func() { editText = real })
	editText = func(data []byte, e FolderEdit) ([]byte, []string, error) {
		out, changes, err := real(data, e)
		return bytes.Replace(out, []byte("60s"), []byte("90s"), 1), changes, err
	}
	_, err := EditFile(path, FolderEdit{Account: "test", Add: "Finance"})
	if err == nil || err.Error() != "config check failed" {
		t.Fatalf("err %v, want \"config check failed\"", err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, orig) {
		t.Fatalf("file changed:\n%s", data)
	}
}
