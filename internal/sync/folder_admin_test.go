package sync_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/mail/gmail/gmailtest"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// adminEngine is an IMAP engine over a mock whose folders use delim, with
// a store; Folders has been read once.
func adminEngine(t *testing.T, delim string, names ...string) (*msync.Engine, *mockClient, *store.Store, chan msync.Event) {
	t.Helper()
	var folders []*mail.Folder
	for _, n := range names {
		f := &mail.Folder{Name: n, Delimiter: delim}
		if n == "Trash" {
			f.Attributes = []string{`\Trash`}
		}
		folders = append(folders, f)
	}
	mc := newMock(folders)
	acct := newTestAccount("test")
	events := make(chan msync.Event, 64)
	eng := msync.NewEngineWithClients(acct, events, mc, mc)
	st := store.NewMemory()
	eng.SetStore(st)
	if _, err := eng.Folders(context.Background()); err != nil {
		t.Fatal(err)
	}
	return eng, mc, st, events
}

func foldersEmitted(events chan msync.Event) bool {
	for {
		select {
		case ev := <-events:
			if _, ok := ev.(msync.FoldersUpdated); ok {
				return true
			}
		default:
			return false
		}
	}
}

func TestIMAPFolderAdmin_createWithDotDelimiter(t *testing.T) {
	eng, mc, _, events := adminEngine(t, ".", "INBOX", "Trash")
	if err := eng.CreateFolder(context.Background(), "Finance.Invoices"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"create Finance", "create Finance.Invoices"}; !slices.Equal(mc.adminCalls, want) {
		t.Fatalf("calls = %v, want %v", mc.adminCalls, want)
	}
	if !slices.Contains(folderNamesOf(eng.AllFolders()), "Finance.Invoices") {
		t.Fatalf("AllFolders = %v", folderNamesOf(eng.AllFolders()))
	}
	if !foldersEmitted(events) {
		t.Fatal("no FoldersUpdated after the change")
	}
}

func TestIMAPFolderAdmin_systemRefused(t *testing.T) {
	eng, mc, _, _ := adminEngine(t, "/", "INBOX", "Trash", "Work")
	for _, name := range []string{"INBOX", "Trash"} {
		if err := eng.RenameFolder(context.Background(), name, "X"); !errors.Is(err, msync.ErrSystemFolder) {
			t.Errorf("rename %s: err = %v, want ErrSystemFolder", name, err)
		}
		if err := eng.DeleteFolder(context.Background(), name); !errors.Is(err, msync.ErrSystemFolder) {
			t.Errorf("delete %s: err = %v, want ErrSystemFolder", name, err)
		}
	}
	if !eng.IsSystemFolder("INBOX") || eng.IsSystemFolder("Work") {
		t.Fatal("IsSystemFolder wrong")
	}
	if len(mc.adminCalls) != 0 {
		t.Fatalf("server was asked: %v", mc.adminCalls)
	}
}

func TestIMAPFolderAdmin_renameMovesStore(t *testing.T) {
	eng, _, st, _ := adminEngine(t, "/", "INBOX", "Old", "Old/Sub")
	_ = st.AddMessages("test", "Old", []*mail.Envelope{{ID: "1", SortKey: 1}})
	_ = st.AddMessages("test", "Old/Sub", []*mail.Envelope{{ID: "2", SortKey: 2}})
	if err := eng.RenameFolder(context.Background(), "Old", "New"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"New", "New/Sub"} {
		if got, _ := st.Envelopes("test", f); len(got) != 1 {
			t.Errorf("%s = %d rows, want 1", f, len(got))
		}
	}
	if names := folderNamesOf(eng.AllFolders()); !slices.Contains(names, "New/Sub") || slices.Contains(names, "Old") {
		t.Fatalf("AllFolders = %v", names)
	}
}

func TestFolderAdmin_existsRefused(t *testing.T) {
	eng, _, _, _ := adminEngine(t, "/", "INBOX", "Projects") // Projects is not shown: not auto-detected, not included
	if slices.Contains(folderNamesOf(mustFolders(t, eng)), "Projects") {
		t.Fatal("test setup: Projects should be hidden")
	}
	if err := eng.CreateFolder(context.Background(), "Projects"); !errors.Is(err, msync.ErrFolderExists) {
		t.Fatalf("err = %v, want ErrFolderExists", err)
	}
	if err := eng.RenameFolder(context.Background(), "INBOX/x", "Projects"); err == nil {
		t.Fatal("rename of an unknown folder must fail")
	}
}

func mustFolders(t *testing.T, eng msync.Account) []*mail.Folder {
	t.Helper()
	fs, err := eng.Folders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestFolderAdmin_deleteWithChildrenRefused(t *testing.T) {
	eng, mc, st, _ := adminEngine(t, "/", "INBOX", "A", "A/x")
	if err := eng.DeleteFolder(context.Background(), "A"); !errors.Is(err, msync.ErrHasSubfolders) {
		t.Fatalf("err = %v, want ErrHasSubfolders", err)
	}
	_ = st.AddMessages("test", "A/x", []*mail.Envelope{{ID: "1", SortKey: 1}})
	if err := eng.DeleteFolder(context.Background(), "A/x"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mc.adminCalls, "delete A/x") {
		t.Fatalf("calls = %v", mc.adminCalls)
	}
	if _, ok := st.Envelopes("test", "A/x"); ok {
		t.Fatal("A/x still stored")
	}
}

func TestGmailFolderAdmin_createRenameParentAndDelete(t *testing.T) {
	h := newGmail(t, func(f *gmailtest.Fake) { f.AddLabel("Label_A", "A"); f.AddLabel("Label_Ax", "A/x") })
	h.synced()
	ctx := context.Background()
	if err := h.eng.CreateFolder(ctx, "Finance/Invoices"); err != nil {
		t.Fatal(err)
	}
	names := folderNamesOf(h.eng.AllFolders())
	if !slices.Contains(names, "Finance") || !slices.Contains(names, "Finance/Invoices") {
		t.Fatalf("after create: %v", names)
	}
	if err := h.eng.RenameFolder(ctx, "A", "B"); err != nil {
		t.Fatal(err)
	}
	names = folderNamesOf(h.eng.AllFolders())
	if !slices.Contains(names, "B") || !slices.Contains(names, "B/x") || slices.Contains(names, "A/x") {
		t.Fatalf("after rename: %v", names)
	}
	if err := h.eng.DeleteFolder(ctx, "Finance/Invoices"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(folderNamesOf(h.eng.AllFolders()), "Finance/Invoices") {
		t.Fatal("deleted label still listed")
	}
	if !h.eng.IsSystemFolder("INBOX") || !h.eng.IsSystemFolder("Trash") || !h.eng.IsSystemFolder(msync.GmailAllMail) {
		t.Fatal("system folders not recognised")
	}
}

func TestGmailFolderAdmin_renamePartialFailureNamesDone(t *testing.T) {
	h := newGmail(t, func(f *gmailtest.Fake) {
		f.AddLabel("Label_A", "A")
		f.AddLabel("Label_Ax", "A/x")
		f.AddLabel("Label_Ay", "A/y")
	})
	h.synced()
	h.f.Queue("/gmail/v1/users/me/labels/Label_Ay", http.StatusBadRequest, `{"error":{"code":400,"message":"bad"}}`)
	err := h.eng.RenameFolder(context.Background(), "A", "B")
	if err == nil || !strings.Contains(err.Error(), "renamed A, A/x") {
		t.Fatalf("err = %v, want it to name what was renamed", err)
	}
}

func TestGmailMoveToTrashMany_batches(t *testing.T) {
	var a, b string
	h := newGmail(t, func(f *gmailtest.Fake) {
		a = f.AddMessage(gmailtest.Message{LabelIDs: []string{"Label_1"}, Raw: gRaw("a", "a@x")})
		b = f.AddMessage(gmailtest.Message{LabelIDs: []string{"Label_1"}, Raw: gRaw("b", "b@x")})
	})
	h.synced()
	var bulk msync.BulkTrasher = h.eng
	reached := 0
	failed := bulk.MoveToTrashMany(context.Background(), "Work", []string{a, b}, func(n int) { reached += n })
	if len(failed) != 0 || reached != 2 {
		t.Fatalf("failed %v, reached %d", failed, reached)
	}
	batches := 0
	for _, r := range h.f.Requests() {
		if strings.HasSuffix(r.Path, "/messages/batchModify") && strings.Contains(r.Body, "TRASH") {
			batches++
		}
	}
	if batches != 1 {
		t.Fatalf("batchModify calls = %d, want 1", batches)
	}
	if got := h.ids("Work"); len(got) != 0 {
		t.Fatalf("Work still holds %v", got)
	}
}

func TestMicrosoftFolderAdmin_createChildRenameAndMove(t *testing.T) {
	h := newMicrosoft(t, nil)
	h.synced()
	ctx := context.Background()
	if err := h.eng.CreateFolder(ctx, "Finance/Invoices"); err != nil {
		t.Fatal(err)
	}
	if names := folderNamesOf(h.eng.AllFolders()); !slices.Contains(names, "Finance/Invoices") {
		t.Fatalf("after create: %v", names)
	}
	if err := h.eng.RenameFolder(ctx, "Finance/Invoices", "Bills"); err != nil { // other parent: a move, then a rename
		t.Fatal(err)
	}
	names := folderNamesOf(h.eng.AllFolders())
	if !slices.Contains(names, "Bills") || slices.Contains(names, "Finance/Invoices") {
		t.Fatalf("after rename: %v", names)
	}
	if err := h.eng.CreateFolder(ctx, "Bills"); !errors.Is(err, msync.ErrFolderExists) {
		t.Fatalf("err = %v, want ErrFolderExists", err)
	}
	if err := h.eng.DeleteFolder(ctx, "Bills"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(folderNamesOf(h.eng.AllFolders()), "Bills") {
		t.Fatal("deleted folder still listed")
	}
}

// Review C1: the server, not the local copy, says whether an IMAP folder
// is empty; DELETE would erase what it still holds.
func TestIMAPFolderAdmin_deleteRefusedWhileServerHoldsMail(t *testing.T) {
	eng, mc, _, _ := adminEngine(t, "/", "INBOX", "Archive2019")
	mc.statusResp = map[string]*mail.MailboxStatus{"Archive2019": {Messages: 3}}
	err := eng.DeleteFolder(context.Background(), "Archive2019")
	if !errors.Is(err, msync.ErrFolderNotEmpty) {
		t.Fatalf("err = %v, want ErrFolderNotEmpty", err)
	}
	if slices.Contains(mc.adminCalls, "delete Archive2019") {
		t.Fatal("DELETE sent while the server still holds mail")
	}
}

// Review I3: folders m9s finds by name (no special-use attributes) are
// system folders too.
func TestIMAPFolderAdmin_nameFoundSpecialFoldersProtected(t *testing.T) {
	eng, mc, _, _ := adminEngine(t, "/", "INBOX", "Deleted Items", "Sent Messages", "Drafts", "Archive")
	for _, name := range []string{eng.TrashFolderName(), eng.SentFolderName(), eng.DraftsFolderName(), eng.ArchiveFolderName()} {
		if name == "" {
			t.Fatal("test setup: a special folder was not found by name")
		}
		if !eng.IsSystemFolder(name) {
			t.Errorf("%s is not a system folder", name)
		}
		if err := eng.DeleteFolder(context.Background(), name); !errors.Is(err, msync.ErrSystemFolder) {
			t.Errorf("delete %s: err = %v", name, err)
		}
	}
	if len(mc.adminCalls) != 0 {
		t.Fatalf("server was asked: %v", mc.adminCalls)
	}
}
