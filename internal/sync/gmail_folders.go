package sync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/mail/gmail"
)

// folderLabel is the label of folder name, shown or not; "" when none.
func (e *GmailEngine) folderLabel(name string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.allLabels[name]
}

// CreateFolder makes the label name and any missing parent level.
func (e *GmailEngine) CreateFolder(ctx context.Context, name string) error {
	all := e.AllFolders()
	if err := checkNew(all, name); err != nil {
		return err
	}
	defer e.foldersChanged(ctx)
	for _, level := range folderLevels(name, "/") {
		if findFolder(all, level) != nil {
			continue
		}
		if _, err := e.api.CreateLabel(ctx, level); err != nil {
			return err
		}
	}
	return nil
}

// RenameFolder renames the label old and every old/… label, parent first.
// When one fails, the error names those already renamed; they are moved in
// the store too.
func (e *GmailEngine) RenameFolder(ctx context.Context, old, name string) error {
	all := e.AllFolders()
	if err := checkChange(all, old, e.IsSystemFolder(old)); err != nil {
		return err
	}
	if err := checkNew(all, name); err != nil {
		return err
	}
	renames := renamesFor(all, old, name)
	order := make([]string, 0, len(renames))
	for from := range renames {
		order = append(order, from)
	}
	slices.SortFunc(order, func(a, b string) int { // parents before children
		if d := strings.Count(a, "/") - strings.Count(b, "/"); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	defer e.foldersChanged(ctx)
	done := map[string]string{}
	var renamed []string
	for _, from := range order {
		id := e.folderLabel(from)
		if id == "" {
			continue
		}
		if err := e.api.RenameLabel(ctx, id, renames[from]); err != nil {
			_ = e.store.RenameFolders(e.cfg.Name, done)
			if len(renamed) == 0 {
				return err
			}
			return fmt.Errorf("renamed %s; %s failed: %w", strings.Join(renamed, ", "), from, err)
		}
		done[from] = renames[from]
		renamed = append(renamed, from)
	}
	return e.store.RenameFolders(e.cfg.Name, done)
}

// DeleteFolder removes the label name; the caller moved its mail out.
func (e *GmailEngine) DeleteFolder(ctx context.Context, name string) error {
	if err := checkDelete(e.AllFolders(), name, e.IsSystemFolder(name)); err != nil {
		return err
	}
	id := e.folderLabel(name)
	if id == "" {
		return fmt.Errorf("no folder %s", name)
	}
	if err := e.api.DeleteLabel(ctx, id); err != nil {
		return err
	}
	defer e.foldersChanged(ctx)
	return e.store.DropFolder(e.cfg.Name, name)
}

// MoveToTrashMany moves messages to the Trash in batches of
// gmail.BatchModifyMax, each message alone (not its conversation). A batch
// Gmail refuses for its ids (one deleted meanwhile) is done one by one.
func (e *GmailEngine) MoveToTrashMany(ctx context.Context, folder string, ids []string, progress func(n int)) map[string]error {
	defer kick(e.pollKick)
	failed := make(map[string]error)
	for part := range slices.Chunk(ids, gmail.BatchModifyMax) {
		err := e.api.BatchModify(ctx, part, []string{"TRASH"}, nil)
		var ae *gmail.APIError
		switch {
		case err == nil:
			envs := e.store.EnvelopesByID(e.cfg.Name, part)
			for _, env := range envs {
				if env.ThreadID != "" {
					e.dropAllMail(env.ThreadID)
				}
			}
			list := make([]*mail.Envelope, 0, len(envs))
			for _, env := range envs {
				list = append(list, env)
			}
			_ = e.trashedLocally(list) // should the store fail, the poll this kicks shows it
			progress(len(part))
		case ctx.Err() == nil && errors.As(err, &ae) && (ae.Code == http.StatusBadRequest || ae.Code == http.StatusNotFound):
			for _, id := range part {
				if err := e.MoveToTrash(ctx, folder, id); err != nil {
					failed[id] = err
				}
				progress(1)
			}
		default:
			for _, id := range part {
				failed[id] = err
			}
			progress(len(part))
		}
	}
	return failed
}
