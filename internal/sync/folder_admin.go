package sync

import (
	"fmt"
	"slices"
	"strings"

	"github.com/zhecho/m9s/internal/mail"
)

// systemAttrs are the special-use attributes of folders that are never
// renamed or deleted.
var systemAttrs = []string{`\Sent`, `\Drafts`, `\Trash`, `\Junk`, `\Archive`, `\All`, `\Flagged`}

// SystemFolder reports INBOX, All Mail and every special-use folder (by its
// attributes): folders never renamed or deleted.
func SystemFolder(f *mail.Folder) bool { return isSystemFolder(f) }

// isSystemFolder reports INBOX, All Mail and every special-use folder.
func isSystemFolder(f *mail.Folder) bool {
	if strings.EqualFold(f.Name, "INBOX") || f.Name == GmailAllMail {
		return true
	}
	for _, a := range f.Attributes {
		if slices.ContainsFunc(systemAttrs, func(s string) bool { return strings.EqualFold(s, a) }) {
			return true
		}
	}
	return false
}

// systemIn reports whether name is a system folder of all; INBOX and All
// Mail are system folders even when not listed.
func systemIn(all []*mail.Folder, name string) bool {
	if f := findFolder(all, name); f != nil {
		return isSystemFolder(f)
	}
	return isSystemFolder(&mail.Folder{Name: name})
}

func findFolder(all []*mail.Folder, name string) *mail.Folder {
	for _, f := range all {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// subfoldersOf are the folders of all below name, at any depth.
func subfoldersOf(all []*mail.Folder, name string) []*mail.Folder {
	var out []*mail.Folder
	for _, f := range all {
		if f.Delimiter != "" && strings.HasPrefix(f.Name, name+f.Delimiter) {
			out = append(out, f)
		}
	}
	return out
}

// folderLevels are name and each parent level, outermost first:
// "a/b/c" → "a", "a/b", "a/b/c".
func folderLevels(name, delim string) []string {
	if delim == "" {
		return []string{name}
	}
	parts := strings.Split(name, delim)
	out := make([]string, len(parts))
	for i := range parts {
		out[i] = strings.Join(parts[:i+1], delim)
	}
	return out
}

// renamesFor maps old and every subfolder of it to their names under name.
func renamesFor(all []*mail.Folder, old, name string) map[string]string {
	out := map[string]string{old: name}
	for _, f := range subfoldersOf(all, old) {
		out[f.Name] = name + strings.TrimPrefix(f.Name, old)
	}
	return out
}

// checkNew refuses a name already on the server.
func checkNew(all []*mail.Folder, name string) error {
	if name == "" {
		return fmt.Errorf("no folder name")
	}
	if findFolder(all, name) != nil {
		return fmt.Errorf("%s: %w", name, ErrFolderExists)
	}
	return nil
}

// checkChange refuses to rename or delete a folder not on the server or a
// system folder (system: the account's own test).
func checkChange(all []*mail.Folder, name string, system bool) error {
	if system {
		return fmt.Errorf("%s: %w", name, ErrSystemFolder)
	}
	if findFolder(all, name) == nil {
		return fmt.Errorf("no folder %s", name)
	}
	return nil
}

// checkDelete is checkChange, and refuses a folder with subfolders.
func checkDelete(all []*mail.Folder, name string, system bool) error {
	if err := checkChange(all, name, system); err != nil {
		return err
	}
	if len(subfoldersOf(all, name)) > 0 {
		return fmt.Errorf("%s: %w", name, ErrHasSubfolders)
	}
	return nil
}

// cloneFolders copies fs so callers can change what they get.
func cloneFolders(fs []*mail.Folder) []*mail.Folder {
	out := make([]*mail.Folder, len(fs))
	for i, f := range fs {
		cp := *f
		cp.Status = nil
		out[i] = &cp
	}
	return out
}
