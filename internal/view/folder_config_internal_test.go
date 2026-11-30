package view

import (
	"maps"
	"testing"

	"github.com/zhecho/m9s/internal/mail"
)

// Review I1: a top-level folder moved into a parent on a "." server keeps
// the server's name in the map; its "/" form is the same key.
func TestRenameMap_dotTopLevelIntoParent(t *testing.T) {
	all := []*mail.Folder{{Name: "Work", Delimiter: "."}, {Name: "Archive", Delimiter: "."}}
	got := renameMap(all, "Work", "Archive.Work", ".")
	want := map[string]string{"Work": "Archive.Work"}
	if !maps.Equal(got, want) {
		t.Fatalf("renameMap = %v, want %v", got, want)
	}
}
