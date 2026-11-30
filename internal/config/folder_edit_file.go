package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
)

// editText is EditText; tests replace it to see a bad edit refused.
var editText = EditText

// editFileMu keeps two folder changes from interleaving their
// read-edit-write of the config file.
var editFileMu sync.Mutex

// EditFile makes e in the config file at path (a symlink is followed) and
// returns a line per change. The new text is written only if it loads and
// decodes to the old config with e applied, and it replaces the file at
// once (a temp file renamed over it, the file's permissions kept). No
// change writes nothing.
func EditFile(path string, e FolderEdit) ([]string, error) {
	return editFile(path, e.Account, func(data []byte) ([]byte, []string, error) { return editText(data, e) }, e.Apply)
}

// editRulesText is EditRulesText; tests replace it to see a bad edit refused.
var editRulesText = EditRulesText

// EditRulesFile makes e in the config file at path, checked and written as
// EditFile does.
func EditRulesFile(path string, e RuleEdit) ([]string, error) {
	return editFile(path, e.Account, func(data []byte) ([]byte, []string, error) { return editRulesText(data, e) }, e.Apply)
}

// editFile is the read–edit–check–replace of the config file at path: edit
// makes the new text, apply makes the same change on account's decoded
// config, and the new text is written only if it decodes to that.
func editFile(path, account string, edit func([]byte) ([]byte, []string, error), apply func(*Account)) ([]string, error) {
	if path == "" {
		return nil, errors.New("no config file")
	}
	editFileMu.Lock()
	defer editFileMu.Unlock()
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, err
	}
	out, changes, err := edit(data)
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 || bytes.Equal(out, data) {
		return nil, nil
	}
	before, err := LoadFromBytes(data)
	if err != nil {
		return nil, fmt.Errorf("config check failed: %w", err)
	}
	after, err := LoadFromBytes(out)
	if err != nil {
		return nil, fmt.Errorf("config check failed: %w", err)
	}
	for i := range before.Accounts {
		if before.Accounts[i].Name == account {
			apply(&before.Accounts[i])
			break
		}
	}
	if !reflect.DeepEqual(before, after) {
		return nil, errors.New("config check failed")
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if err := replaceFile(target, out, info.Mode().Perm()); err != nil {
		return nil, err
	}
	return changes, nil
}

// replaceFile writes data to a temp file next to target and renames it over
// target, so target is never half-written.
func replaceFile(target string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".m9s-config-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, target)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}
