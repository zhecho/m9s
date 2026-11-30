package config

import "slices"

// FolderEdit is one folder change made in m9s, as it touches an account's
// config: folders.include, folders.archive and the rules' move:.
type FolderEdit struct {
	Account string            // the account's name:
	Add     string            // folders.include gains "- name: Add" unless an entry already names it
	Rename  map[string]string // include names, rule move: values and folders.archive equal to a key become its value
	// RenameInclude renames include entries only: those written with the
	// folder's last level (Invoices for Finance/Invoices), which a rule's
	// move: or folders.archive would not mean.
	RenameInclude map[string]string
	Remove        []string // include entries whose name is one of these go
}

// includeTo is the new name of an include entry called name, if e renames it.
func (e FolderEdit) includeTo(name string) (string, bool) {
	if to, ok := e.Rename[name]; ok {
		return to, true
	}
	to, ok := e.RenameInclude[name]
	return to, ok
}

// Empty reports an edit that changes nothing.
func (e FolderEdit) Empty() bool {
	return e.Add == "" && len(e.Rename) == 0 && len(e.RenameInclude) == 0 && len(e.Remove) == 0
}

// Apply makes e on a: its Folders.Include, Folders.Archive and its rules'
// Move. The slices are new: a copy of an account shares nothing with it.
func (e FolderEdit) Apply(a *Account) {
	include := make([]FolderEntry, 0, len(a.Folders.Include)+1)
	removed := false
	for _, entry := range a.Folders.Include {
		if slices.Contains(e.Remove, entry.Name) {
			removed = true
			continue
		}
		if to, ok := e.includeTo(entry.Name); ok {
			entry.Name = to
		}
		include = append(include, entry)
	}
	if e.Add != "" && !slices.ContainsFunc(include, func(f FolderEntry) bool { return f.Name == e.Add }) {
		include = append(include, FolderEntry{Name: e.Add})
	}
	if len(include) == 0 && (a.Folders.Include == nil || removed) {
		include = nil // as include: decodes, left empty or never there; include: [] stays []
	}
	a.Folders.Include = include
	a.Folders.Exclude = slices.Clone(a.Folders.Exclude)
	if to, ok := e.Rename[a.Folders.Archive]; ok && a.Folders.Archive != "" {
		a.Folders.Archive = to
	}
	rules := slices.Clone(a.Rules)
	for i := range rules {
		if to, ok := e.Rename[rules[i].Move]; ok && rules[i].Move != "" {
			rules[i].Move = to
		}
	}
	a.Rules = rules
}
