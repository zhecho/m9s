package view

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tcell "github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
	"github.com/zhecho/m9s/internal/ui"
)

// adminStub is an account whose folders can be changed. all are the server
// folders; shown are those the folder config shows (all when nil).
type adminStub struct {
	stubAccount
	delim     string
	all       []string
	shown     map[string]bool
	trashFail map[string]bool // ids MoveToTrashMany fails
	cfg       *config.Account // when set, its folder settings decide what is shown
}

func (s *adminStub) folders(names []string) []*mail.Folder {
	var out []*mail.Folder
	for _, n := range names {
		f := &mail.Folder{Name: n, Delimiter: s.delim}
		switch n {
		case "Trash":
			f.Attributes = []string{`\Trash`}
		case "Sent":
			f.Attributes = []string{`\Sent`}
		}
		out = append(out, f)
	}
	return out
}

func (s *adminStub) Folders(context.Context) ([]*mail.Folder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg != nil {
		fc := s.cfg.FolderSettings()
		return msync.ShownFolders(&fc, s.folders(s.all)), nil
	}
	var names []string
	for _, n := range s.all {
		if s.shown == nil || s.shown[n] {
			names = append(names, n)
		}
	}
	return s.folders(names), nil
}

func (s *adminStub) AllFolders() []*mail.Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.folders(s.all)
}

func (s *adminStub) IsSystemFolder(name string) bool {
	return name == "INBOX" || name == "Trash" || (name == "Sent" && len(s.AllFolders()) > 0) // by the list, as the engines
}

func (s *adminStub) CreateFolder(_ context.Context, name string) error {
	s.record("CreateFolder " + name)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all = append(s.all, name)
	return nil
}

func (s *adminStub) RenameFolder(_ context.Context, old, name string) error {
	s.record("RenameFolder " + old + " " + name)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, n := range s.all {
		if strings.HasPrefix(n, old+s.delim) {
			s.all[i] = name + strings.TrimPrefix(n, old) // subfolders come along
		}
		if n == old {
			s.all[i] = name
			if s.shown != nil && s.shown[old] {
				delete(s.shown, old) // an include entry names the old folder
			}
		}
	}
	return nil
}

func (s *adminStub) DeleteFolder(_ context.Context, name string) error {
	s.record("DeleteFolder " + name)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all = slices.DeleteFunc(s.all, func(n string) bool { return n == name })
	return nil
}

func (s *adminStub) MoveToTrashMany(_ context.Context, folder string, ids []string, progress func(int)) map[string]error {
	s.record("MoveToTrashMany " + folder + " " + strings.Join(ids, ","))
	failed := map[string]error{}
	for _, id := range ids {
		if s.trashFail[id] {
			failed[id] = errors.New("not found")
		}
	}
	progress(len(ids))
	return failed
}

var (
	_ msync.FolderAdmin = (*adminStub)(nil)
	_ msync.BulkTrasher = (*adminStub)(nil)
)

// adminApp is a wired app on stub, with a store, the Folders pane focused
// and UI updates queued for the test to run.
func adminApp(t *testing.T, stub *adminStub) (*RootApp, chan func(), *store.Store) {
	t.Helper()
	return adminAppOf(t, stub, stub)
}

// adminAppOf is adminApp with eng (which wraps stub) as the account.
func adminAppOf(t *testing.T, stub *adminStub, eng msync.Account) (*RootApp, chan func(), *store.Store) {
	t.Helper()
	if stub.delim == "" {
		stub.delim = "/"
	}
	ra := newWiredRootApp(t, "test")
	ra.engines["test"] = eng
	st := store.NewMemory()
	ra.SetStore(st)
	folders, _ := stub.Folders(context.Background())
	ra.handleEvent(msync.FoldersUpdated{AccountName: "test", Folders: folders})
	queued := make(chan func(), 64)
	ra.deliver = func(fn func()) { queued <- fn }
	ra.uiApp.SetFocus(ra.folders)
	ra.setPane(paneFolders)
	return ra, queued, st
}

// runUntil runs queued UI updates until cond holds.
func runUntil(t *testing.T, queued chan func(), what string, cond func() bool) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for !cond() {
		select {
		case fn := <-queued:
			fn()
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func flashIs(ra *RootApp, want string) func() bool {
	return func() bool { return ra.uiApp.StatusBar.FlashText() == want }
}

// replacePrompt replaces the prompt's text with text and presses Enter.
func replacePrompt(ra *RootApp, text string) {
	h := ra.prompt.InputHandler()
	for range ra.prompt.Text() {
		h(keyEv(tcell.KeyBackspace2), func(tview.Primitive) {})
	}
	for _, r := range text {
		h(runeEv(r), func(tview.Primitive) {})
	}
	h(keyEv(tcell.KeyEnter), func(tview.Primitive) {})
}

func TestFolderInput(t *testing.T) {
	for _, tt := range []struct {
		typed, delim, want string
		bad                bool
	}{
		{"Finance/Invoices", ".", "Finance.Invoices", false},
		{" a ", "/", "a", false},
		{"a//b", "/", "", true},
		{"", "/", "", true},
		{"/a", "/", "", true},
	} {
		got, err := folderInput(tt.typed, tt.delim)
		if (err != nil) != tt.bad || got != tt.want {
			t.Errorf("folderInput(%q, %q) = %q, %v", tt.typed, tt.delim, got, err)
		}
	}
}

// pickParent chooses name in the n window and presses Enter.
func pickParent(t *testing.T, ra *RootApp, name string) {
	t.Helper()
	if ra.parentPicker == nil {
		t.Fatal("the new-folder window is not open")
	}
	if !ra.parentPicker.Select(name) {
		t.Fatalf("%q not in the new-folder window: %v", name, ra.parentPicker.Items())
	}
	ra.parentPicker.InputHandler()(keyEv(tcell.KeyEnter), func(tview.Primitive) {})
}

func TestNewFolder_pickerListsAllFoldersTopFirst(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Finance", "Archive/2025"}, shown: map[string]bool{"INBOX": true}}
	ra, _, _ := adminApp(t, stub)
	sendRune(ra, 'n')
	if ra.parentPicker == nil {
		t.Fatal("n did not open the new-folder window")
	}
	want := []string{"(top level)", "Archive/2025", "Finance", "INBOX"}
	if got := ra.parentPicker.Items(); !slices.Equal(got, want) {
		t.Fatalf("items %v, want %v", got, want)
	}
	if ra.promptOpen {
		t.Fatal("the name prompt opened before a parent was chosen")
	}
}

func TestNewFolder_pickerStartsOnHighlighted(t *testing.T) {
	ra, _, _ := adminApp(t, &adminStub{all: []string{"INBOX", "Finance"}})
	ra.folders.SelectFolder("Finance")
	sendRune(ra, 'n')
	if got := ra.parentPicker.Current(); got != "Finance" {
		t.Fatalf("cursor on %q, want Finance", got)
	}
}

func TestNewFolder_pickThenName(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Finance"}}
	ra, queued, _ := adminApp(t, stub)
	sendRune(ra, 'n')
	pickParent(t, ra, "Finance")
	if !ra.promptOpen || ra.prompt.Text() != "Finance/" {
		t.Fatalf("prompt open %v, text %q; want \"Finance/\"", ra.promptOpen, ra.prompt.Text())
	}
	replacePrompt(ra, "Finance/Invoices")
	runUntil(t, queued, "created flash", flashIs(ra,
		"Created Finance/Invoices — config not updated (no config file); add it to folders.include with :config to keep it shown"))
	stub.waitCall(t, "CreateFolder Finance/Invoices")
	if f := ra.folders.SelectedFolder(); f == nil || f.Name != "Finance/Invoices" {
		t.Fatalf("highlighted %v, want Finance/Invoices", f)
	}
}

func TestNewFolder_topLevel(t *testing.T) {
	ra, _, _ := adminApp(t, &adminStub{all: []string{"INBOX", "Finance"}})
	ra.folders.SelectFolder("Finance")
	sendRune(ra, 'n')
	pickParent(t, ra, "(top level)")
	if !ra.promptOpen || ra.prompt.Text() != "" {
		t.Fatalf("prompt open %v, text %q; want empty", ra.promptOpen, ra.prompt.Text())
	}
}

func TestNewFolder_promptEscBackToPicker(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Finance"}}
	ra, _, _ := adminApp(t, stub)
	sendRune(ra, 'n')
	pickParent(t, ra, "Finance")
	ra.prompt.InputHandler()(keyEv(tcell.KeyEscape), func(tview.Primitive) {})
	if ra.promptOpen || ra.parentPicker == nil {
		t.Fatalf("esc in the name prompt: prompt open %v, window %v; want the window back", ra.promptOpen, ra.parentPicker != nil)
	}
	if got := ra.parentPicker.Current(); got != "Finance" {
		t.Fatalf("cursor on %q, want Finance", got)
	}
	ra.parentPicker.InputHandler()(keyEv(tcell.KeyEscape), func(tview.Primitive) {})
	if ra.parentPicker != nil || ra.uiApp.Pages.HasPage(pageParentPicker) {
		t.Fatal("esc did not close the new-folder window")
	}
	if ra.uiApp.GetFocus() != ra.folders {
		t.Fatalf("focus on %T, want the Folders pane", ra.uiApp.GetFocus())
	}
	for _, c := range stub.called() {
		if strings.HasPrefix(c, "CreateFolder") {
			t.Fatalf("a folder was created: %s", c)
		}
	}
}

func TestNewFolder_gmailPickerSkipsSystem(t *testing.T) {
	ra, _, _ := adminApp(t, &adminStub{all: []string{"INBOX", "Trash", "Work"}})
	ra.manager.Active().Config.Provider = "gmail"
	sendRune(ra, 'n')
	want := []string{"(top level)", "Work"}
	if got := ra.parentPicker.Items(); !slices.Equal(got, want) {
		t.Fatalf("items %v, want %v", got, want)
	}
}

func TestNewFolder_notShown(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX"}, shown: map[string]bool{"INBOX": true}}
	ra, queued, _ := adminApp(t, stub)
	sendRune(ra, 'n')
	pickParent(t, ra, "(top level)")
	replacePrompt(ra, "Projects")
	runUntil(t, queued, "not-shown flash",
		flashIs(ra, "Created Projects — not shown; add it to folders.include with :config to see it"))
}

func TestRenameFolder_openFolderReopens(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Old"}}
	ra, queued, _ := adminApp(t, stub)
	ra.currentFolder = &mail.Folder{Name: "Old", Delimiter: "/"}
	ra.folders.SelectFolder("Old")
	sendRune(ra, 'e')
	if ra.prompt.Text() != "Old" {
		t.Fatalf("prompt text %q, want the current name", ra.prompt.Text())
	}
	replacePrompt(ra, "New")
	runUntil(t, queued, "renamed flash", flashIs(ra, "Renamed Old to New"))
	if ra.currentFolder == nil || ra.currentFolder.Name != "New" {
		t.Fatalf("open folder = %v, want New", ra.currentFolder)
	}
}

func TestRenameFolder_notShown(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work"}, shown: map[string]bool{"INBOX": true, "Work": true}}
	ra, queued, _ := adminApp(t, stub)
	ra.folders.SelectFolder("Work")
	sendRune(ra, 'e')
	replacePrompt(ra, "Job")
	runUntil(t, queued, "not-shown flash", flashIs(ra, "Renamed Work to Job — update folders.include with :config"))
}

func TestRenameFolder_systemRefused(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work"}}
	ra, _, _ := adminApp(t, stub)
	ra.folders.SelectFolder("INBOX")
	sendRune(ra, 'e')
	if ra.promptOpen {
		t.Fatal("prompt opened for a system folder")
	}
	if got := ra.uiApp.StatusBar.FlashText(); got != "INBOX is a system folder" {
		t.Fatalf("flash = %q", got)
	}
}

func storeRows(t *testing.T, st *store.Store, folder string, ids ...string) {
	t.Helper()
	var envs []*mail.Envelope
	for i, id := range ids {
		envs = append(envs, &mail.Envelope{ID: id, SortKey: int64(i + 1), Subject: "m" + id})
	}
	if err := st.AddMessages("test", folder, envs); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteFolder_confirmTextGmailOverlap(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Projects"}}
	ra, _, st := adminAppOf(t, stub, &adminThreads{adminStub: stub})
	storeRows(t, st, "Projects", "1", "2", "3")
	storeRows(t, st, "INBOX", "2")
	ra.folders.SelectFolder("Projects")
	sendRune(ra, 'd')
	if want := "Delete Projects? Its 3 messages go to Trash (1 also in Inbox)."; ra.testDeleteModalText != want {
		t.Fatalf("dialog = %q, want %q", ra.testDeleteModalText, want)
	}
	if ra.testDeleteFocus != 1 {
		t.Fatal("dialog must start on Cancel")
	}
}

// adminThreads is adminStub with conversations, like Gmail.
type adminThreads struct{ *adminStub }

func (s *adminThreads) Thread(context.Context, string) ([]*mail.Message, error) { return nil, nil }
func (s *adminThreads) ModifyThread(context.Context, string, []string, []string) error {
	return nil
}
func (s *adminThreads) TrashThread(context.Context, string) error { return nil }

func TestDeleteFolder_emptyText(t *testing.T) {
	ra, _, _ := adminApp(t, &adminStub{all: []string{"INBOX", "Projects"}})
	ra.folders.SelectFolder("Projects")
	sendRune(ra, 'd')
	if want := "Delete Projects? It is empty."; ra.testDeleteModalText != want {
		t.Fatalf("dialog = %q, want %q", ra.testDeleteModalText, want)
	}
}

func TestDeleteFolder_trashesThenDeletes(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Projects"}}
	ra, queued, st := adminApp(t, stub)
	storeRows(t, st, "Projects", "1", "2")
	ra.folders.SelectFolder("Projects")
	sendRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	runUntil(t, queued, "deleted flash", flashIs(ra, "Deleted Projects"))
	calls := stub.called()
	i, j := slices.Index(calls, "MoveToTrashMany Projects 2,1"), slices.Index(calls, "DeleteFolder Projects")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("calls = %v, want the trash before the delete", calls)
	}
}

func TestDeleteFolder_partialFailureKeepsFolder(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Projects"}, trashFail: map[string]bool{"2": true}}
	ra, queued, st := adminApp(t, stub)
	storeRows(t, st, "Projects", "1", "2")
	ra.folders.SelectFolder("Projects")
	sendRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	runUntil(t, queued, "kept flash", func() bool {
		return strings.HasPrefix(ra.uiApp.StatusBar.FlashText(), "Deleted 1 of 2 messages; Projects kept: ")
	})
	if slices.Contains(stub.called(), "DeleteFolder Projects") {
		t.Fatal("folder deleted although its mail was not all moved")
	}
}

func TestDeleteFolder_subfoldersRefused(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Finance", "Finance/Invoices"}}
	ra, _, _ := adminApp(t, stub)
	ra.folders.SelectFolder("Finance")
	sendRune(ra, 'd')
	if got := ra.uiApp.StatusBar.FlashText(); got != "Finance has subfolders; delete them first" {
		t.Fatalf("flash = %q", got)
	}
}

func TestFolderKeys_outsideFoldersPaneUnchanged(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work"}}
	ra, _, _ := adminApp(t, stub)
	ra.uiApp.SetFocus(ra.maillist)
	ra.setPane(paneMailList)
	sendRune(ra, 'n')
	sendRune(ra, 'e')
	sendRune(ra, 'd')
	if ra.promptOpen || ra.uiApp.Pages.HasPage("delete-modal") {
		t.Fatal("folder keys acted outside the Folders pane")
	}
	for _, c := range stub.called() {
		if strings.Contains(c, "Folder") {
			t.Fatalf("folder call outside the Folders pane: %s", c)
		}
	}
}

func TestPrompt_initialText(t *testing.T) {
	p := ui.NewPrompt(testSkin())
	var got string
	p.Open(ui.PromptConfig{Label: "x", Initial: "a/", OnDone: func(text string, _ bool) { got = text }})
	h := p.InputHandler()
	h(runeEv('b'), func(tview.Primitive) {})
	h(keyEv(tcell.KeyEnter), func(tview.Primitive) {})
	if got != "a/b" {
		t.Fatalf("text = %q, want a/b", got)
	}
}

func keyEv(k tcell.Key) *tcell.EventKey { return tcell.NewEventKey(k, 0, tcell.ModNone) }
func runeEv(r rune) *tcell.EventKey     { return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone) }

// emittingStub announces its new folder list while the change runs, as the
// engines do (FoldersUpdated from inside RenameFolder), before the view's
// own follow-up.
type emittingStub struct {
	*adminStub
	ra *RootApp
}

func (s *emittingStub) RenameFolder(ctx context.Context, old, name string) error {
	if err := s.adminStub.RenameFolder(ctx, old, name); err != nil {
		return err
	}
	folders, _ := s.adminStub.Folders(ctx)
	s.ra.onUI(func() { s.ra.handleFolders(msync.FoldersUpdated{AccountName: "test", Folders: folders}) })
	return nil
}

// Review I2: the engines' own FoldersUpdated comes first; the open folder
// must still reopen under its new name.
func TestRenameFolder_openFolderReopensWithEngineEvent(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Old"}}
	es := &emittingStub{adminStub: stub}
	ra, queued, _ := adminAppOf(t, stub, es)
	es.ra = ra
	ra.currentFolder = &mail.Folder{Name: "Old", Delimiter: "/"}
	ra.folders.SelectFolder("Old")
	sendRune(ra, 'e')
	replacePrompt(ra, "New")
	runUntil(t, queued, "renamed flash", flashIs(ra, "Renamed Old to New"))
	if ra.currentFolder == nil || ra.currentFolder.Name != "New" {
		t.Fatalf("open folder = %v, want New", ra.currentFolder)
	}
}

// Review I4: on a "." server the config must name the folder as the server
// does, so the advice says how.
func TestNewFolder_notShownNamesConfigSpelling(t *testing.T) {
	stub := &adminStub{delim: ".", all: []string{"INBOX"}, shown: map[string]bool{"INBOX": true}}
	ra, queued, _ := adminApp(t, stub)
	sendRune(ra, 'n')
	pickParent(t, ra, "(top level)")
	replacePrompt(ra, "Finance/Invoices")
	runUntil(t, queued, "not-shown flash",
		flashIs(ra, "Created Finance/Invoices — not shown; add Finance.Invoices to folders.include with :config to see it"))
}

// existsStub refuses every name as taken, as the engines do.
type existsStub struct{ *adminStub }

func (s *existsStub) RenameFolder(_ context.Context, _, name string) error {
	return fmt.Errorf("%s: %w", name, msync.ErrFolderExists)
}

// Review I5: renaming onto a taken name names the taken one.
func TestRenameFolder_existsNamesTarget(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Work", "Job"}}
	ra, queued, _ := adminAppOf(t, stub, &existsStub{stub})
	ra.folders.SelectFolder("Work")
	sendRune(ra, 'e')
	replacePrompt(ra, "Job")
	runUntil(t, queued, "exists flash", flashIs(ra, "Job already exists"))
}

// noListStub has not loaded the server's folders (AllFolders empty).
type noListStub struct{ *adminStub }

func (s *noListStub) AllFolders() []*mail.Folder { return nil }

// Review 6 (graded Important): with the folder list not loaded, a folder
// marked special by its own attributes is still refused, and nothing is
// trashed.
func TestDeleteFolder_refusedWithoutFolderList(t *testing.T) {
	stub := &adminStub{all: []string{"INBOX", "Sent", "Work"}}
	ra, _, st := adminAppOf(t, stub, &noListStub{stub})
	storeRows(t, st, "Sent", "1")
	ra.folders.SelectFolder("Sent")
	sendRune(ra, 'd')
	if ra.uiApp.Pages.HasPage("delete-modal") {
		t.Fatal("a delete was offered for Sent")
	}
	ra.folders.SelectFolder("Work")
	sendRune(ra, 'd')
	if ra.uiApp.Pages.HasPage("delete-modal") {
		t.Fatal("a delete was offered before the folder list was loaded")
	}
}

// j/k move in the n window (and the m window, the same widget), g/G jump
// to the ends, as in the other lists.
func TestFolderPicker_jkMoves(t *testing.T) {
	ra, _, _ := adminApp(t, &adminStub{all: []string{"INBOX", "Finance", "Work"}})
	ra.folders.SelectFolder("INBOX")
	sendRune(ra, 'n')
	p := ra.parentPicker
	key := func(r rune) { p.InputHandler()(runeEv(r), func(tview.Primitive) {}) }
	key('k')
	if got := p.Current(); got != "Finance" {
		t.Fatalf("after k on INBOX: %q, want Finance", got)
	}
	key('j')
	if got := p.Current(); got != "INBOX" {
		t.Fatalf("after j: %q, want INBOX", got)
	}
	key('G')
	if got := p.Current(); got != "Work" {
		t.Fatalf("after G: %q, want Work", got)
	}
	key('g')
	if got := p.Current(); got != topLevel {
		t.Fatalf("after g: %q, want %q", got, topLevel)
	}
}
