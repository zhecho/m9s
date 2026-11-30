package view

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
	"github.com/zhecho/m9s/internal/ui"
)

const folderConfigYAML = `accounts:
  - name: test
    imap:
      host: imap.x.io
    folders:
      include:
        - name: Work
        # shown folders
        - name: Work/2025
        - name: Old
    rules:
      - name: newsletters
        when:
          - any: x
        move: Work/2025
      - name: olds
        when:
          - any: y
        move: Old
`

// folderConfigApp is adminAppOf with a config file: the account's folder
// settings and rules come from yaml, and stub shows what they show.
func folderConfigApp(t *testing.T, stub *adminStub, eng msync.Account, yaml string, others ...string) (*RootApp, chan func(), string) {
	t.Helper()
	if eng == nil {
		eng = stub
	}
	cfg, err := config.LoadFromBytes([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if stub.delim == "" {
		stub.delim = "/"
	}
	ra := newWiredRootApp(t, append([]string{"test"}, others...)...)
	acct := ra.manager.Active()
	acct.Config.SetFolderSettings(cfg.Accounts[0].Folders)
	acct.Config.Rules = cfg.Accounts[0].Rules
	stub.cfg = acct.Config
	ra.engines["test"] = eng
	for _, name := range others {
		ra.engines[name] = &adminStub{delim: "/", all: []string{"INBOX"}}
	}
	ra.SetStore(store.NewMemory())
	ra.SetConfigPath(path)
	folders, _ := stub.Folders(context.Background())
	ra.handleEvent(msync.FoldersUpdated{AccountName: "test", Folders: folders})
	queued := make(chan func(), 64)
	ra.deliver = func(fn func()) { queued <- fn }
	ra.uiApp.SetFocus(ra.folders)
	ra.setPane(paneFolders)
	return ra, queued, path
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func paneHas(ra *RootApp, name string) bool {
	_, ok := ra.folders.folderMap[name]
	return ok
}

func createFolder(t *testing.T, ra *RootApp, name string) {
	t.Helper()
	sendRune(ra, 'n')
	pickParent(t, ra, topLevel)
	replacePrompt(ra, name)
}

func TestFolderConfig_createAddsAndShows(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, path := folderConfigApp(t, stub, nil, folderConfigYAML)
	createFolder(t, ra, "Finance")
	runUntil(t, queued, "created flash", flashIs(ra, "Created Finance"))
	if !strings.Contains(fileText(t, path), "        - name: Old\n        - name: Finance\n    rules:") {
		t.Fatalf("file:\n%s", fileText(t, path))
	}
	if !paneHas(ra, "Finance") {
		t.Fatal("Finance not in the Folders pane")
	}
	if !slices.ContainsFunc(ui.AppLog.Entries(), func(e ui.Entry) bool {
		return strings.Contains(e.Msg, "[test] config updated: folders.include: added Finance")
	}) {
		t.Fatal("the config change is not in the log")
	}
}

func TestFolderConfig_createShownAnywayNotAdded(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, path := folderConfigApp(t, stub, nil, folderConfigYAML)
	createFolder(t, ra, "Archive")
	runUntil(t, queued, "created flash", flashIs(ra, "Created Archive"))
	if got := fileText(t, path); got != folderConfigYAML {
		t.Fatalf("file changed:\n%s", got)
	}
}

// seenStub remembers the folder list as it was when CreateFolder ended, as
// the engines' own FoldersUpdated after a change carries it.
type seenStub struct {
	*adminStub
	seen []*mail.Folder
}

func (s *seenStub) CreateFolder(ctx context.Context, name string) error {
	err := s.adminStub.CreateFolder(ctx, name)
	s.seen, _ = s.adminStub.Folders(ctx)
	return err
}

func TestFolderConfig_engineEventAfterRefreshStillShows(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	eng := &seenStub{adminStub: stub}
	ra, queued, _ := folderConfigApp(t, stub, eng, folderConfigYAML)
	createFolder(t, ra, "Finance")
	runUntil(t, queued, "created flash", flashIs(ra, "Created Finance"))
	ra.handleEvent(msync.FoldersUpdated{AccountName: "test", Folders: eng.seen})
	if !paneHas(ra, "Finance") {
		t.Fatal("the engine's own folder list, from during the create, hid Finance")
	}
}

func TestFolderConfig_renameUpdatesIncludeAndRules(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, path := folderConfigApp(t, stub, nil, folderConfigYAML)
	ra.folders.SelectFolder("Work")
	sendRune(ra, 'e')
	replacePrompt(ra, "Job")
	runUntil(t, queued, "renamed flash", flashIs(ra, "Renamed Work to Job"))
	got := fileText(t, path)
	for _, want := range []string{"- name: Job\n", "- name: Job/2025\n", "move: Job/2025\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("file lacks %q:\n%s", want, got)
		}
	}
	if names := ra.rules.RulesMovingTo("test", "Job/2025"); !slices.Equal(names, []string{"newsletters"}) {
		t.Fatalf("rules moving to Job/2025: %v", names)
	}
	if !paneHas(ra, "Job") || !paneHas(ra, "Job/2025") {
		t.Fatal("renamed folders not shown")
	}
}

func TestFolderConfig_renameDotDelimiter(t *testing.T) {
	yaml := `accounts:
  - name: test
    imap:
      host: imap.x.io
    folders:
      include:
        - name: Work
        - name: Work.2025
    rules:
      - name: newsletters
        when:
          - any: x
        move: Work/2025
`
	stub := &adminStub{delim: ".", all: []string{"INBOX", "Work", "Work.2025"}}
	ra, queued, path := folderConfigApp(t, stub, nil, yaml)
	ra.folders.SelectFolder("Work")
	sendRune(ra, 'e')
	replacePrompt(ra, "Job")
	runUntil(t, queued, "renamed flash", flashIs(ra, "Renamed Work to Job"))
	got := fileText(t, path)
	for _, want := range []string{"- name: Job\n", "- name: Job.2025\n", "move: Job/2025\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("file lacks %q:\n%s", want, got)
		}
	}
}

// refuseRename is a server that refuses every rename.
type refuseRename struct{ *adminStub }

func (s *refuseRename) RenameFolder(context.Context, string, string) error {
	return errors.New("server says no")
}

func TestFolderConfig_renameFailsReverts(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, path := folderConfigApp(t, stub, &refuseRename{stub}, folderConfigYAML)
	ra.folders.SelectFolder("Work")
	sendRune(ra, 'e')
	replacePrompt(ra, "Job")
	runUntil(t, queued, "refusal flash", func() bool { return strings.Contains(ra.uiApp.StatusBar.FlashText(), "server says no") })
	acct := ra.manager.Active()
	if inc := acct.Config.FolderSettings().Include; len(inc) != 3 || inc[0].Name != "Work" || inc[1].Name != "Work/2025" {
		t.Fatalf("include %v, want back to Work, Work/2025, Old", inc)
	}
	if acct.Config.Rules[0].Move != "Work/2025" {
		t.Fatalf("rule moved to %q", acct.Config.Rules[0].Move)
	}
	if got := fileText(t, path); got != folderConfigYAML {
		t.Fatalf("file changed:\n%s", got)
	}
}

func TestFolderConfig_deleteRemovesEntry(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, path := folderConfigApp(t, stub, nil, folderConfigYAML)
	ra.folders.SelectFolder("Old")
	sendRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	runUntil(t, queued, "rules notice", flashIs(ra, "rules olds still move to Old — update them with :config"))
	got := fileText(t, path)
	if strings.Contains(got, "- name: Old") {
		t.Fatalf("include entry kept:\n%s", got)
	}
	if !strings.Contains(got, "move: Old\n") {
		t.Fatalf("the rule was changed:\n%s", got)
	}
}

func TestFolderConfig_noConfigFile(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, _ := folderConfigApp(t, stub, nil, folderConfigYAML)
	ra.SetConfigPath("")
	createFolder(t, ra, "Finance")
	runUntil(t, queued, "created flash",
		flashIs(ra, "Created Finance — config not updated (no config file); add it to folders.include with :config to keep it shown"))
}

func TestFolderConfig_unsupportedLayout(t *testing.T) {
	yaml := "accounts:\n  - name: test\n    imap:\n      host: imap.x.io\n    folders:\n      include: [{name: Work}]\n"
	stub := &adminStub{all: []string{"INBOX", "Work"}}
	ra, queued, path := folderConfigApp(t, stub, nil, yaml)
	createFolder(t, ra, "Finance")
	runUntil(t, queued, "created flash",
		flashIs(ra, "Created Finance — config not updated (config layout not supported here); add it to folders.include with :config to keep it shown"))
	if got := fileText(t, path); got != yaml {
		t.Fatalf("file changed:\n%s", got)
	}
}

const leafYAML = `accounts:
  - name: test
    imap:
      host: imap.x.io
    folders:
      include:
        - name: Invoices
        - name: Finance
    rules:
      - name: n
        when:
          - any: x
        move: Invoices
`

// Review I3: an entry naming the folder by its last level is renamed too,
// and a rule's move: of that name is not (it means a top-level folder).
func TestFolderConfig_renameLastLevelEntry(t *testing.T) {
	stub := &adminStub{delim: ".", all: []string{"INBOX", "Finance", "Finance.Invoices"}}
	ra, queued, path := folderConfigApp(t, stub, nil, leafYAML)
	ra.folders.SelectFolder("Finance.Invoices")
	sendRune(ra, 'e')
	replacePrompt(ra, "Finance/Bills")
	runUntil(t, queued, "renamed flash", flashIs(ra, "Renamed Finance/Invoices to Finance/Bills"))
	got := fileText(t, path)
	if !strings.Contains(got, "- name: Bills\n") || !strings.Contains(got, "move: Invoices\n") {
		t.Fatalf("file:\n%s", got)
	}
}

// Review I3: deleting a folder named in include by its last level removes
// that entry; one another folder shares is left.
func TestFolderConfig_deleteLastLevelEntry(t *testing.T) {
	stub := &adminStub{delim: ".", all: []string{"INBOX", "Finance", "Finance.Invoices"}}
	ra, queued, path := folderConfigApp(t, stub, nil, leafYAML)
	ra.folders.SelectFolder("Finance.Invoices")
	sendRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	runUntil(t, queued, "deleted flash", flashIs(ra, "Deleted Finance/Invoices"))
	if got := fileText(t, path); strings.Contains(got, "- name: Invoices") {
		t.Fatalf("last-level entry kept:\n%s", got)
	}
}

func TestFolderConfig_sharedLastLevelEntryLeft(t *testing.T) {
	stub := &adminStub{delim: ".", all: []string{"INBOX", "Finance", "Finance.Invoices", "Old.Invoices"}}
	ra, queued, path := folderConfigApp(t, stub, nil, leafYAML)
	ra.folders.SelectFolder("Finance.Invoices")
	sendRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	runUntil(t, queued, "deleted flash", flashIs(ra, "Deleted Finance/Invoices"))
	if got := fileText(t, path); !strings.Contains(got, "- name: Invoices\n") {
		t.Fatalf("an entry another folder also matches was removed:\n%s", got)
	}
}

// Review minor 5, re-graded: the account is the one n was pressed on, even
// if another becomes active while the window is open.
func TestNewFolder_accountFixedAtN(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Work/2025", "Old"}}
	ra, queued, path := folderConfigApp(t, stub, nil, folderConfigYAML, "other")
	var other *mail.Account
	for _, a := range ra.manager.All() {
		if a.Name == "other" {
			other = a
		}
	}
	sendRune(ra, 'n')
	ra.manager.SetActive("other")
	pickParent(t, ra, topLevel)
	replacePrompt(ra, "Finance")
	stub.waitCall(t, "CreateFolder Finance")
	runUntil(t, queued, "created flash", flashIs(ra, "Created Finance"))
	if !strings.Contains(fileText(t, path), "- name: Finance\n") {
		t.Fatal("the config of the account n was pressed on was not updated")
	}
	if len(other.Config.FolderSettings().Include) != 0 {
		t.Fatal("the other account's settings were changed")
	}
}
