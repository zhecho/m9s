package view

import (
	"slices"
	"strings"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	msync "github.com/zhecho/m9s/internal/sync"
	"github.com/zhecho/m9s/internal/ui"
)

// renameMap maps old and each subfolder of it to their names under name:
// by the server's names, and with "/" between levels too when the server
// uses another delimiter (a rule may write either).
func renameMap(all []*mail.Folder, old, name, delim string) map[string]string {
	if delim == "" {
		delim = "/"
	}
	out := map[string]string{}
	add := func(from, to string) {
		out[from] = to
		// The "/" form, when it is another key: a top-level name is the
		// same in both and keeps the server's form of its new name.
		if slash := strings.ReplaceAll(from, delim, "/"); slash != from {
			out[slash] = strings.ReplaceAll(to, delim, "/")
		}
	}
	add(old, name)
	for _, f := range all {
		if strings.HasPrefix(f.Name, old+delim) {
			add(f.Name, name+strings.TrimPrefix(f.Name, old))
		}
	}
	return out
}

// leafOf is a folder name's last level.
func leafOf(name, delim string) string {
	if delim == "" {
		return name
	}
	parts := strings.Split(name, delim)
	return parts[len(parts)-1]
}

// leafOwners counts the folders of all whose last level is leaf.
func leafOwners(all []*mail.Folder, leaf, delim string) int {
	n := 0
	for _, f := range all {
		if leafOf(f.Name, delim) == leaf {
			n++
		}
	}
	return n
}

// leafRenames maps the last level of old and each subfolder of it to their
// new last level, for include entries written that way: only for a nested
// folder whose last level changes and is its own before and after, so the
// entry never means another folder.
func leafRenames(all []*mail.Folder, old, name, delim string) map[string]string {
	if delim == "" {
		delim = "/"
	}
	out := map[string]string{}
	for from, to := range renameMap(all, old, name, delim) {
		if !slices.ContainsFunc(all, func(f *mail.Folder) bool { return f.Name == from }) || !strings.Contains(from, delim) {
			continue // a "/" form, or a top-level name (renamed as it is)
		}
		lf, lt := leafOf(from, delim), leafOf(to, delim)
		if lf != lt && leafOwners(all, lf, delim) == 1 && leafOwners(all, lt, delim) == 0 {
			out[lf] = lt
		}
	}
	return out
}

// removeNames are the include names that mean f: its own, and its last
// level when no other folder has it.
func removeNames(all []*mail.Folder, f *mail.Folder) []string {
	names := []string{f.Name}
	if f.Delimiter != "" && strings.Contains(f.Name, f.Delimiter) {
		if leaf := leafOf(f.Name, f.Delimiter); leafOwners(all, leaf, f.Delimiter) == 1 {
			names = append(names, leaf)
		}
	}
	return names
}

// addEdit is the config edit for a created folder: it goes in
// folders.include unless the folder config shows it anyway.
func addEdit(acct *mail.Account, fa msync.FolderAdmin, name, delim string) config.FolderEdit {
	e := config.FolderEdit{Account: acct.Name}
	if acct.Config == nil {
		return e
	}
	fc := acct.Config.FolderSettings()
	all := append(slices.Clone(fa.AllFolders()), &mail.Folder{Name: name, Delimiter: delim})
	if slices.ContainsFunc(msync.ShownFolders(&fc, all), func(f *mail.Folder) bool { return f.Name == name }) {
		return e
	}
	e.Add = name
	return e
}

// stageFolderEdit makes e on acct's running folder settings at once, so
// the folder lists the engines send from now on already follow it; undo
// puts them back. changed is false when e changes nothing there. Safe off
// the UI goroutine: it does not touch the rules.
func (ra *RootApp) stageFolderEdit(acct *mail.Account, e config.FolderEdit) (undo func(), changed bool) {
	if acct.Config == nil || e.Empty() {
		return func() {}, false
	}
	old := acct.Config.FolderSettings()
	next := config.Account{Folders: old}
	e.Apply(&next)
	if slices.Equal(old.Include, next.Folders.Include) && old.Archive == next.Folders.Archive {
		return func() {}, false
	}
	acct.Config.SetFolderSettings(next.Folders)
	return func() { acct.Config.SetFolderSettings(old) }, true
}

// rulesEditChanges reports whether e changes a rule of acct (UI goroutine).
func rulesEditChanges(acct *mail.Account, e config.FolderEdit) bool {
	if acct.Config == nil || len(e.Rename) == 0 {
		return false
	}
	for _, r := range acct.Config.Rules {
		if _, ok := e.Rename[r.Move]; ok && r.Move != "" {
			return true
		}
	}
	return false
}

// applyRulesEdit makes e on acct's rules and gives the rules runner the
// new ones (UI goroutine).
func (ra *RootApp) applyRulesEdit(acct *mail.Account, eng msync.Account, e config.FolderEdit) {
	next := config.Account{Rules: acct.Config.Rules}
	e.Apply(&next)
	acct.Config.Rules = next.Rules
	ra.rulesRunner(acct, eng)
}

// saveFolderEdit writes e to the config file and logs what changed.
func (ra *RootApp) saveFolderEdit(acct *mail.Account, e config.FolderEdit) error {
	changes, err := config.EditFile(ra.configPath, e)
	if err != nil {
		ui.AppLog.Error("[%s] config not updated: %v", acct.Name, err)
		return err
	}
	if len(changes) > 0 {
		ui.AppLog.Info("[%s] config updated: %s", acct.Name, strings.Join(changes, "; "))
	}
	return nil
}
