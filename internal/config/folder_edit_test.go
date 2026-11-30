package config_test

import (
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/config"
)

func includeNames(a *config.Account) []string {
	var out []string
	for _, e := range a.Folders.Include {
		out = append(out, e.Name)
	}
	return out
}

func sameNames(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestFolderEditApply_add(t *testing.T) {
	a := &config.Account{}
	config.FolderEdit{Add: "Finance"}.Apply(a)
	if got := includeNames(a); !sameNames(got, []string{"Finance"}) {
		t.Fatalf("include %v, want [Finance]", got)
	}
	config.FolderEdit{Add: "Finance"}.Apply(a)
	if got := includeNames(a); len(got) != 1 {
		t.Fatalf("include %v: an entry already naming it must not be added again", got)
	}
}

func TestFolderEditApply_rename(t *testing.T) {
	a := &config.Account{
		Folders: config.FolderConfig{
			Include: []config.FolderEntry{{Name: "Work", BadgePoll: config.Duration(30 * time.Second)}, {Name: "Work/2025"}, {Name: "Other"}},
			Archive: "Work/2025",
		},
		Rules: []config.Rule{{Name: "n", Move: "Work/2025"}, {Name: "d", Delete: true}},
	}
	config.FolderEdit{Rename: map[string]string{"Work": "Job", "Work/2025": "Job/2025"}}.Apply(a)
	if got := includeNames(a); !sameNames(got, []string{"Job", "Job/2025", "Other"}) {
		t.Fatalf("include %v, want [Job Job/2025 Other]", got)
	}
	if a.Folders.Include[0].BadgePoll != config.Duration(30*time.Second) {
		t.Fatalf("badge_poll lost: %v", a.Folders.Include[0].BadgePoll)
	}
	if a.Rules[0].Move != "Job/2025" || a.Rules[1].Move != "" || !a.Rules[1].Delete {
		t.Fatalf("rules %+v", a.Rules)
	}
	if a.Folders.Archive != "Job/2025" {
		t.Fatalf("archive %q, want Job/2025", a.Folders.Archive)
	}
}

func TestFolderEditApply_remove(t *testing.T) {
	a := &config.Account{Folders: config.FolderConfig{Include: []config.FolderEntry{{Name: "Projects"}, {Name: "Work"}}}}
	config.FolderEdit{Remove: []string{"Projects"}}.Apply(a)
	if got := includeNames(a); !sameNames(got, []string{"Work"}) {
		t.Fatalf("include %v, want [Work]", got)
	}
}

func TestFolderEditApply_doesNotAlias(t *testing.T) {
	orig := config.Account{
		Folders: config.FolderConfig{Include: []config.FolderEntry{{Name: "Work"}, {Name: "Projects"}}},
		Rules:   []config.Rule{{Name: "n", Move: "Work"}},
	}
	cp := orig
	config.FolderEdit{Rename: map[string]string{"Work": "Job"}, Remove: []string{"Projects"}}.Apply(&cp)
	if got := includeNames(&orig); !sameNames(got, []string{"Work", "Projects"}) {
		t.Fatalf("original include changed: %v", got)
	}
	if orig.Rules[0].Move != "Work" {
		t.Fatalf("original rule changed: %q", orig.Rules[0].Move)
	}
}

func TestFolderEditEmpty(t *testing.T) {
	if !(config.FolderEdit{Account: "x"}).Empty() {
		t.Fatal("an edit with no change must be Empty")
	}
	if (config.FolderEdit{Add: "A"}).Empty() {
		t.Fatal("an add is not Empty")
	}
}

// Review I2: include: [] decodes as an empty list, not nil; an edit that
// leaves include alone must keep it so.
func TestFolderEditApply_emptyIncludeKept(t *testing.T) {
	a := &config.Account{
		Folders: config.FolderConfig{Include: []config.FolderEntry{}},
		Rules:   []config.Rule{{Name: "n", Move: "Work"}},
	}
	config.FolderEdit{Rename: map[string]string{"Work": "Job"}}.Apply(a)
	if a.Folders.Include == nil {
		t.Fatal("include: [] became nil")
	}
}

// Review I3: entries written with the last level only are edited by
// RenameInclude, which never touches rules or folders.archive.
func TestFolderEditApply_renameInclude(t *testing.T) {
	a := &config.Account{
		Folders: config.FolderConfig{Include: []config.FolderEntry{{Name: "Invoices"}}, Archive: "Invoices"},
		Rules:   []config.Rule{{Name: "n", Move: "Invoices"}},
	}
	config.FolderEdit{RenameInclude: map[string]string{"Invoices": "Bills"}}.Apply(a)
	if got := includeNames(a); !sameNames(got, []string{"Bills"}) {
		t.Fatalf("include %v, want [Bills]", got)
	}
	if a.Rules[0].Move != "Invoices" || a.Folders.Archive != "Invoices" {
		t.Fatalf("RenameInclude reached rules or archive: %q %q", a.Rules[0].Move, a.Folders.Archive)
	}
}
