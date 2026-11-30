package imap_test

import (
	"context"
	"slices"
	"testing"

	imapadapter "github.com/zhecho/m9s/internal/mail/imap"
)

func mailboxNames(t *testing.T, c imapadapter.Client) []string {
	t.Helper()
	fs, err := c.Folders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

func TestCreateRenameDeleteMailbox(t *testing.T) {
	c := startMemServer(t)
	ctx := context.Background()
	if err := c.CreateMailbox(ctx, "C/D"); err != nil {
		t.Fatal(err)
	}
	if names := mailboxNames(t, c); !slices.Contains(names, "C/D") {
		t.Fatalf("after create: %v", names)
	}
	if err := c.RenameMailbox(ctx, "C/D", "E"); err != nil {
		t.Fatal(err)
	}
	if names := mailboxNames(t, c); !slices.Contains(names, "E") || slices.Contains(names, "C/D") {
		t.Fatalf("after rename: %v", names)
	}
	if err := c.DeleteMailbox(ctx, "E"); err != nil {
		t.Fatal(err)
	}
	if names := mailboxNames(t, c); slices.Contains(names, "E") {
		t.Fatalf("after delete: %v", names)
	}
	if err := c.CreateMailbox(ctx, "A"); err == nil {
		t.Fatal("creating an existing mailbox must fail")
	}
}
