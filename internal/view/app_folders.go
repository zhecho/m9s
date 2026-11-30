package view

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
	"github.com/zhecho/m9s/internal/ui"
)

// folderInput turns a typed folder name ("/" between levels) into the
// account's own name (its delimiter between levels). Blank levels are
// refused.
func folderInput(typed, delim string) (string, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", errors.New("no folder name")
	}
	parts := strings.Split(typed, "/")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
		if parts[i] == "" {
			return "", fmt.Errorf("%q has an empty level", typed)
		}
	}
	if delim == "" {
		delim = "/"
	}
	return strings.Join(parts, delim), nil
}

// slashName is a folder name as typed: "/" between levels.
func slashName(f *mail.Folder) string {
	if f.Delimiter == "" || f.Delimiter == "/" {
		return f.Name
	}
	return strings.ReplaceAll(f.Name, f.Delimiter, "/")
}

// folderAdmin returns the active account when its folders can be changed;
// otherwise it says so and ok is false.
func (ra *RootApp) folderAdmin() (acct *mail.Account, eng msync.Account, fa msync.FolderAdmin, ok bool) {
	acct = ra.manager.Active()
	if acct == nil {
		return nil, nil, nil, false
	}
	eng = ra.engines[acct.Name]
	if fa, ok = eng.(msync.FolderAdmin); !ok {
		ra.uiApp.StatusBar.Info("Folders can't be changed on this account")
		return nil, nil, nil, false
	}
	return acct, eng, fa, true
}

// accountDelimiter is the hierarchy delimiter of the active account's
// folders, "/" when none is known.
func (ra *RootApp) accountDelimiter(fa msync.FolderAdmin) string {
	for _, f := range fa.AllFolders() {
		if f.Delimiter != "" {
			return f.Delimiter
		}
	}
	return "/"
}

// systemFolder reports a folder that is never renamed or deleted: by the
// account's own test, or by the folder's own special-use attributes.
func systemFolder(fa msync.FolderAdmin, f *mail.Folder) bool {
	return fa.IsSystemFolder(f.Name) || msync.SystemFolder(f)
}

// foldersKnown says so and is false while the server's folder list is not
// loaded: without it, which folders exist and which are special is a guess.
func (ra *RootApp) foldersKnown(fa msync.FolderAdmin) bool {
	if len(fa.AllFolders()) == 0 {
		ra.uiApp.StatusBar.Info("The folder list is not loaded yet; try again in a moment")
		return false
	}
	return true
}

// includeAs is how the advice names a folder for folders.include: "it" when
// the config spells it as typed, else its name on the server.
func includeAs(name, typed string) string {
	if name == typed {
		return "it"
	}
	return name
}

// folderError is the bottom-row text for a refused folder change.
func folderError(name string, err error) string {
	switch {
	case errors.Is(err, msync.ErrSystemFolder):
		return name + " is a system folder"
	case errors.Is(err, msync.ErrFolderExists):
		return name + " already exists"
	case errors.Is(err, msync.ErrHasSubfolders):
		return name + " has subfolders; delete them first"
	case errors.Is(err, msync.ErrFolderNotEmpty):
		return name + " still holds mail on the server that m9s has not copied yet; try again in a while"
	}
	return err.Error()
}

// newFolder handles n in the Folders pane: a window of every folder asks
// where the new one goes, starting on the highlighted folder.
func (ra *RootApp) newFolder() {
	acct, eng, fa, ok := ra.folderAdmin()
	if !ok || !ra.foldersKnown(fa) {
		return
	}
	current := ""
	if f := ra.folders.SelectedFolder(); f != nil {
		current = slashName(f)
	}
	ra.openParentPicker(acct, eng, fa, current)
}

// openParentPicker opens the n window with the cursor on current. The
// account is the one n was pressed on, whatever is active when it closes.
func (ra *RootApp) openParentPicker(acct *mail.Account, eng msync.Account, fa msync.FolderAdmin, current string) {
	gmail := acct.Config != nil && acct.Config.IsGmail()
	var parents []string
	for _, f := range fa.AllFolders() {
		if gmail && systemFolder(fa, f) {
			continue // Gmail's own labels hold no labels of yours
		}
		parents = append(parents, slashName(f))
	}
	closePicker := func() {
		ra.uiApp.Pages.RemovePage(pageParentPicker)
		ra.parentPicker = nil
	}
	ra.parentPicker = NewParentPicker(ra.uiApp.Skin, parents, current, func(parent string) {
		closePicker()
		ra.askFolderName(acct, eng, fa, parent)
	}, func() {
		closePicker()
		ra.uiApp.SetFocus(ra.folders)
	})
	ra.uiApp.Pages.AddPage(pageParentPicker, ra.parentPicker, true, true)
	ra.uiApp.SetFocus(ra.parentPicker)
}

// askFolderName asks for the new folder's name under parent ("" for the
// top level) and creates it; esc goes back to the window.
func (ra *RootApp) askFolderName(acct *mail.Account, eng msync.Account, fa msync.FolderAdmin, parent string) {
	initial := ""
	if parent != "" {
		initial = parent + "/"
	}
	ra.openPrompt(false, ui.PromptConfig{
		Label:   "new folder",
		Initial: initial,
		OnDone: func(text string, accepted bool) {
			ra.closePrompt(ra.folders)
			if !accepted {
				current := parent
				if current == "" {
					current = topLevel
				}
				ra.openParentPicker(acct, eng, fa, current)
				return
			}
			delim := ra.accountDelimiter(fa)
			name, err := folderInput(text, delim)
			if err != nil {
				ra.uiApp.StatusBar.Error(err.Error())
				return
			}
			shown := strings.TrimSpace(text)
			ra.changeFolders(acct, eng, "creating "+shown+"…", "", name, addEdit(acct, fa, name, delim),
				func(ctx context.Context) error { return fa.CreateFolder(ctx, name) },
				func(visible bool, cfgErr error) string {
					switch {
					case !visible:
						return "Created " + shown + " — not shown; add " + includeAs(name, shown) +
							" to folders.include with :config to see it"
					case cfgErr != nil:
						return "Created " + shown + " — config not updated (" + cfgErr.Error() +
							"); add it to folders.include with :config to keep it shown"
					}
					return "Created " + shown
				}, func(err error) string { return folderError(shown, err) },
				func() { ra.kickRules(acct.Name) }) // a rule waiting for this folder comes back on
		},
	})
}

// renameFolder handles e on a folder in the Folders pane.
func (ra *RootApp) renameFolder() {
	f := ra.folders.SelectedFolder()
	if f == nil {
		return
	}
	acct, eng, fa, ok := ra.folderAdmin()
	if !ok || !ra.foldersKnown(fa) {
		return
	}
	old := slashName(f)
	if systemFolder(fa, f) {
		ra.uiApp.StatusBar.Info(old + " is a system folder")
		return
	}
	ra.openPrompt(false, ui.PromptConfig{
		Label:   "rename folder",
		Initial: old,
		OnDone: func(text string, accepted bool) {
			ra.closePrompt(ra.folders)
			if !accepted || strings.TrimSpace(text) == old {
				return
			}
			delim := ra.accountDelimiter(fa)
			name, err := folderInput(text, delim)
			if err != nil {
				ra.uiApp.StatusBar.Error(err.Error())
				return
			}
			shown := strings.TrimSpace(text)
			all := fa.AllFolders()
			edit := config.FolderEdit{Account: acct.Name, Rename: renameMap(all, f.Name, name, delim),
				RenameInclude: leafRenames(all, f.Name, name, delim)}
			ra.changeFolders(acct, eng, "renaming "+old+"…", f.Name, name, edit,
				func(ctx context.Context) error { return fa.RenameFolder(ctx, f.Name, name) },
				func(visible bool, cfgErr error) string {
					if cfgErr != nil {
						return "Renamed " + old + " to " + shown + " — config not updated (" + cfgErr.Error() +
							"); update folders.include and rules with :config"
					}
					if !visible {
						if name != shown {
							return "Renamed " + old + " to " + shown + " — update folders.include (as " + name + ") with :config"
						}
						return "Renamed " + old + " to " + shown + " — update folders.include with :config"
					}
					return "Renamed " + old + " to " + shown
				}, func(err error) string {
					if errors.Is(err, msync.ErrFolderExists) {
						return folderError(shown, err)
					}
					return folderError(old, err)
				}, func() {
					if notice := ra.rulesNotice(acct.Name, f); notice != "" {
						ra.uiApp.StatusBar.Error(notice) // also logs
					}
					ra.kickRules(acct.Name)
				})
		},
	})
}

// changeFolders runs change off the UI goroutine under a busy task, lists
// the folders again and shows the result: done tells whether target is
// among the shown folders and why the config was not updated; fail words
// an error. A folder renamed from old that is open follows it to target at
// once, so the folder list the account announces during the change reopens
// it there. edit (none when Empty) is made on the running folder settings
// before the change, so those lists already follow it, and undone if the
// change fails; after the change it is written to the config file and made
// on the rules.
func (ra *RootApp) changeFolders(acct *mail.Account, eng msync.Account, label, old, target string, edit config.FolderEdit,
	change func(context.Context) error, done func(visible bool, cfgErr error) string, fail func(error) string, after func()) {
	followed := old != "" && ra.currentFolder != nil && ra.currentFolder.Name == old && ra.isActiveAccount(acct.Name)
	var was *mail.Folder
	if followed {
		was = ra.currentFolder
		ra.currentFolder = &mail.Folder{Name: target, Delimiter: was.Delimiter}
	}
	undo, foldersChange := ra.stageFolderEdit(acct, edit)
	rulesChange := rulesEditChanges(acct, edit)
	t := ra.task(label)
	go func() {
		defer t.Done()
		ctx := context.Background()
		err := change(ctx)
		var cfgErr error
		switch {
		case err != nil:
			undo()
		case foldersChange || rulesChange:
			cfgErr = ra.saveFolderEdit(acct, edit)
		}
		folders, _ := eng.Folders(ctx)
		t.Done()
		ra.onUI(func() {
			if err != nil {
				if followed && ra.currentFolder != nil && ra.currentFolder.Name == target {
					ra.currentFolder = was // the rename did not happen
				}
				ra.uiApp.StatusBar.Error(fail(err)) // also logs
				return
			}
			if rulesChange {
				ra.applyRulesEdit(acct, eng, edit)
			}
			ra.handleFolders(msync.FoldersUpdated{AccountName: acct.Name, Folders: folders})
			visible := false
			for _, f := range folders {
				visible = visible || f.Name == target
			}
			if visible {
				ra.folders.SelectFolder(target)
			}
			ra.uiApp.StatusBar.Info(done(visible, cfgErr))
			if after != nil {
				after()
			}
		})
	}()
}

// deleteFolder handles d on a folder in the Folders pane: after a
// confirmation its mail goes to Trash, then the folder is deleted.
func (ra *RootApp) deleteFolder() {
	f := ra.folders.SelectedFolder()
	if f == nil {
		return
	}
	acct, eng, fa, ok := ra.folderAdmin()
	if !ok || !ra.foldersKnown(fa) {
		return
	}
	name := slashName(f)
	if systemFolder(fa, f) {
		ra.uiApp.StatusBar.Info(name + " is a system folder")
		return
	}
	for _, other := range fa.AllFolders() {
		if f.Delimiter != "" && strings.HasPrefix(other.Name, f.Name+f.Delimiter) {
			ra.uiApp.StatusBar.Info(name + " has subfolders; delete them first")
			return
		}
	}
	envs, _, _ := ra.store.Page(acct.Name, f.Name, store.ListQuery{})
	question := "Delete " + name + "? It is empty."
	if n := len(envs); n > 0 {
		what := "messages"
		if n == 1 {
			what = "message"
		}
		question = fmt.Sprintf("Delete %s? Its %s %s go to Trash.", name, thousands(n), what)
		if _, threads := eng.(msync.Threads); threads {
			if k := ra.store.CountAlsoIn(acct.Name, f.Name, "INBOX"); k > 0 {
				question = fmt.Sprintf("Delete %s? Its %s %s go to Trash (%s also in Inbox).", name, thousands(n), what, thousands(k))
			}
		}
	}
	ra.showDeleteDialog(question,
		[]ui.DialogButton{{Label: "Delete", Danger: true}, {Label: "Cancel"}},
		1, // Cancel: a stray Enter must not delete the folder
		func(label string) {
			if label == "Delete" {
				ra.deleteFolderNow(acct, eng, fa, f, name, envs)
			}
		})
}

// deleteFolderNow moves envs (the folder's mail) to Trash, then deletes
// the folder, unless some could not be moved.
func (ra *RootApp) deleteFolderNow(acct *mail.Account, eng msync.Account, fa msync.FolderAdmin, f *mail.Folder, name string, envs []*mail.Envelope) {
	if ra.bulkBusy {
		ra.uiApp.StatusBar.Info("Still working on the last action; try again when it is done")
		return
	}
	ra.bulkBusy = true
	remove := removeNames(fa.AllFolders(), f)
	t := ra.task("deleting " + name + "…")
	go func() {
		defer t.Done()
		ctx := context.Background()
		ids := make([]string, len(envs))
		for i, env := range envs {
			ids[i] = env.ID
		}
		reached := 0
		progress := func(n int) {
			reached += n
			t.Set(fmt.Sprintf("deleting %s… %s of %s messages", name, thousands(reached), thousands(len(ids))))
		}
		failed := map[string]error{}
		if bulk, ok := eng.(msync.BulkTrasher); ok && len(ids) > 0 {
			failed = bulk.MoveToTrashMany(ctx, f.Name, ids, progress)
		} else {
			for _, id := range ids {
				if err := eng.MoveToTrash(ctx, f.Name, id); err != nil {
					failed[id] = err
				}
				progress(1)
			}
		}
		var err, cfgErr error
		if len(failed) == 0 {
			err = fa.DeleteFolder(ctx, f.Name)
		}
		if err == nil && len(failed) == 0 {
			edit := config.FolderEdit{Account: acct.Name, Remove: remove}
			if _, changed := ra.stageFolderEdit(acct, edit); changed {
				cfgErr = ra.saveFolderEdit(acct, edit)
			}
		}
		folders, _ := eng.Folders(ctx)
		go eng.RefreshBadge(context.Background(), eng.TrashFolderName())
		t.Done()
		ra.onUI(func() {
			ra.bulkBusy = false
			ra.handleFolders(msync.FoldersUpdated{AccountName: acct.Name, Folders: folders})
			switch {
			case len(failed) > 0:
				var first error
				for _, e := range failed {
					first = e
					break
				}
				text := fmt.Sprintf("Deleted %s of %s messages; %s kept: %s",
					thousands(len(ids)-len(failed)), thousands(len(ids)), name, failureText(first))
				ui.AppLog.Error("[%s] %s", acct.Name, text)
				ra.uiApp.StatusBar.Error(text)
			case err != nil:
				ui.AppLog.Error("[%s] delete %s failed: %v", acct.Name, name, err)
				ra.uiApp.StatusBar.Error(folderError(name, err))
			default:
				if cfgErr != nil {
					ra.uiApp.StatusBar.Info("Deleted " + name + " — config not updated (" + cfgErr.Error() +
						"); remove it from folders.include with :config")
				} else {
					ra.uiApp.StatusBar.Info("Deleted " + name)
				}
				if notice := ra.rulesNotice(acct.Name, f); notice != "" {
					ra.uiApp.StatusBar.Error(notice) // also logs
				}
			}
		})
	}()
}

// kickRules runs the account's rules soon: a folder they wait for may be
// there now.
func (ra *RootApp) kickRules(account string) {
	if ra.rules != nil {
		ra.rules.Kick(account)
	}
}
