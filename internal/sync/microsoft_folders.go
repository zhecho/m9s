package sync

import (
	"context"
	"fmt"
	"strings"
)

// splitFolder is a folder name's parent ("" at the top) and its own
// display name ("/" inside it is shown as msSlash).
func splitFolder(name string) (parent, display string) {
	i := strings.LastIndex(name, "/")
	if i < 0 {
		return "", strings.ReplaceAll(name, msSlash, "/")
	}
	return name[:i], strings.ReplaceAll(name[i+1:], msSlash, "/")
}

// ensureFolder makes name and any missing parent level, returning its id.
func (e *MicrosoftEngine) ensureFolder(ctx context.Context, name string) (string, error) {
	parentID := ""
	for _, level := range folderLevels(name, "/") {
		if id := e.folderID(level); id != "" {
			parentID = id
			continue
		}
		_, display := splitFolder(level)
		f, err := e.api.CreateFolder(ctx, parentID, display)
		if err != nil {
			return "", err
		}
		e.mu.Lock()
		e.idOf[level], e.nameOf[f.ID] = f.ID, level
		e.mu.Unlock()
		parentID = f.ID
	}
	return parentID, nil
}

// CreateFolder makes name and any missing parent level.
func (e *MicrosoftEngine) CreateFolder(ctx context.Context, name string) error {
	if err := checkNew(e.AllFolders(), name); err != nil {
		return err
	}
	defer e.foldersChanged(ctx)
	_, err := e.ensureFolder(ctx, name)
	return err
}

// RenameFolder renames old to name: a move when the parent differs, a new
// display name when it differs. Subfolders come along on the server.
func (e *MicrosoftEngine) RenameFolder(ctx context.Context, old, name string) error {
	all := e.AllFolders()
	if err := checkChange(all, old, e.IsSystemFolder(old)); err != nil {
		return err
	}
	if err := checkNew(all, name); err != nil {
		return err
	}
	id := e.folderID(old)
	if id == "" {
		return fmt.Errorf("no folder %s", old)
	}
	oldParent, oldDisplay := splitFolder(old)
	newParent, newDisplay := splitFolder(name)
	defer e.foldersChanged(ctx)
	if newParent != oldParent {
		parentID := ""
		if newParent != "" {
			var err error
			if parentID, err = e.ensureFolder(ctx, newParent); err != nil {
				return err
			}
		}
		if err := e.api.MoveFolder(ctx, id, parentID); err != nil {
			return err
		}
	}
	if newDisplay != oldDisplay {
		if err := e.api.RenameFolder(ctx, id, newDisplay); err != nil {
			return err
		}
	}
	return e.store.RenameFolders(e.cfg.Name, renamesFor(all, old, name))
}

// DeleteFolder removes the folder name; the caller moved its mail out.
func (e *MicrosoftEngine) DeleteFolder(ctx context.Context, name string) error {
	if err := checkDelete(e.AllFolders(), name, e.IsSystemFolder(name)); err != nil {
		return err
	}
	id := e.folderID(name)
	if id == "" {
		return fmt.Errorf("no folder %s", name)
	}
	if err := e.api.DeleteFolder(ctx, id); err != nil {
		return err
	}
	defer e.foldersChanged(ctx)
	return e.store.DropFolder(e.cfg.Name, name)
}
