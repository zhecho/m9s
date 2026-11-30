package config

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrUnsupportedLayout is a config whose lines to change are not written in
// a layout EditText edits (flow style, anchors, multi-line values).
var ErrUnsupportedLayout = errors.New("config layout not supported here")

// configText is a config file as lines, each with its own line end, so
// lines m9s does not change are written back exactly.
type configText struct {
	lines []string // without their ends
	ends  []string // "\n", "\r\n", or "" for a last line without one
	eol   string   // the line end new lines get
}

func splitText(data []byte) *configText {
	t := &configText{eol: "\n"}
	s := string(data)
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			t.lines, t.ends = append(t.lines, s), append(t.ends, "")
			break
		}
		line, end := s[:i], "\n"
		if strings.HasSuffix(line, "\r") {
			line, end = line[:len(line)-1], "\r\n"
		}
		if len(t.lines) == 0 || t.eol == "" {
			t.eol = end
		}
		t.lines, t.ends = append(t.lines, line), append(t.ends, end)
		s = s[i+1:]
	}
	return t
}

func (t *configText) bytes() []byte {
	var b strings.Builder
	for i, l := range t.lines {
		b.WriteString(l)
		b.WriteString(t.ends[i])
	}
	return []byte(b.String())
}

// textEdit is one change to the lines: a value replaced inside a line,
// lines inserted after a line, or a range of lines deleted.
type textEdit struct {
	line     int // 0-based; for a delete, its first line
	last     int // a delete's last line
	from, to int // a replace's byte span in its line
	text     string
	insert   []string
	kind     int
}

const (
	editReplace = iota
	editDelete
	editInsert
)

func (t *configText) apply(edits []textEdit) {
	// Bottom up, so earlier line numbers stay right; at one line an
	// insert after it goes before a change of the line itself.
	slices.SortStableFunc(edits, func(a, b textEdit) int {
		if a.line != b.line {
			return b.line - a.line
		}
		return b.kind - a.kind
	})
	for _, e := range edits {
		switch e.kind {
		case editReplace:
			l := t.lines[e.line]
			t.lines[e.line] = l[:e.from] + e.text + l[e.to:]
		case editInsert:
			ends := make([]string, len(e.insert))
			for i := range ends {
				ends[i] = t.eol
			}
			if t.ends[e.line] == "" { // the file had no final line end: keep it so
				t.ends[e.line], ends[len(ends)-1] = t.eol, ""
			}
			t.lines = slices.Insert(t.lines, e.line+1, e.insert...)
			t.ends = slices.Insert(t.ends, e.line+1, ends...)
		case editDelete:
			lastEnd := t.ends[e.last]
			t.lines = slices.Delete(t.lines, e.line, e.last+1)
			t.ends = slices.Delete(t.ends, e.line, e.last+1)
			if lastEnd == "" && e.line > 0 && e.line == len(t.lines) {
				t.ends[e.line-1] = ""
			}
		}
	}
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func isContent(line string) bool {
	s := strings.TrimSpace(line)
	return s != "" && !strings.HasPrefix(s, "#")
}

// blockEnd is the last line of the block that starts at line start with
// indentation indent: the content lines after it indented further.
// Blank and comment lines between blocks are not part of either.
func (t *configText) blockEnd(start, indent int) int {
	end := start
	for j := start + 1; j < len(t.lines); j++ {
		if !isContent(t.lines[j]) {
			continue
		}
		if indentOf(t.lines[j]) <= indent {
			break
		}
		end = j
	}
	return end
}

// byteAt is the byte offset of the col-th character (0-based) of line.
func byteAt(line string, col int) int {
	r := []rune(line)
	if col > len(r) {
		col = len(r)
	}
	return len(string(r[:col]))
}

// dashOf is the line and indentation of the "-" of a block sequence item.
func (t *configText) dashOf(item *yaml.Node) (line, indent int, err error) {
	line = item.Line - 1
	if line < 0 || line >= len(t.lines) {
		return 0, 0, ErrUnsupportedLayout
	}
	prefix := strings.TrimRight(t.lines[line][:byteAt(t.lines[line], item.Column-1)], " ")
	if !strings.HasSuffix(prefix, "-") || strings.TrimSpace(prefix) != "-" {
		return 0, 0, ErrUnsupportedLayout
	}
	return line, len(prefix) - 1, nil
}

// span is the byte range of scalar n's text in its line.
func (t *configText) span(n *yaml.Node) (line, from, to int, err error) {
	line = n.Line - 1
	if n.Kind != yaml.ScalarNode || n.Anchor != "" || line < 0 || line >= len(t.lines) {
		return 0, 0, 0, ErrUnsupportedLayout
	}
	l := t.lines[line]
	from = byteAt(l, n.Column-1)
	switch n.Style {
	case yaml.DoubleQuotedStyle:
		for i := from + 1; i < len(l); i++ {
			switch l[i] {
			case '\\':
				i++
			case '"':
				return line, from, i + 1, nil
			}
		}
	case yaml.SingleQuotedStyle:
		for i := from + 1; i < len(l); i++ {
			if l[i] == '\'' {
				if i+1 < len(l) && l[i+1] == '\'' {
					i++
					continue
				}
				return line, from, i + 1, nil
			}
		}
	case 0:
		end := len(l)
		if k := strings.Index(l[from:], " #"); k >= 0 {
			end = from + k
		}
		tok := strings.TrimRight(l[from:end], " \t")
		if tok == n.Value {
			return line, from, from + len(tok), nil
		}
	}
	return 0, 0, 0, ErrUnsupportedLayout
}

// plainSafe reports a value YAML reads back as the same string unquoted.
func plainSafe(v string) bool {
	out, err := yaml.Marshal(v)
	return err == nil && string(out) == v+"\n"
}

// scalarText writes v in style, quoting it when that style cannot hold it.
func scalarText(v string, style yaml.Style) string {
	switch {
	case style == 0 && plainSafe(v):
		return v
	case style == yaml.SingleQuotedStyle && !strings.ContainsAny(v, "\n\r"):
		return "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return strconv.Quote(v)
}

func mapGet(m *yaml.Node, key string) (k, v *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func flowOrAlias(n *yaml.Node) bool {
	return n.Kind == yaml.AliasNode || n.Anchor != "" || n.Style&yaml.FlowStyle != 0
}

// findAccount is the accounts item named name (an enabled one first).
func findAccount(doc *yaml.Node, name string) (*yaml.Node, error) {
	var root *yaml.Node
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root = doc.Content[0]
	}
	_, accts := mapGet(root, "accounts")
	var disabled *yaml.Node
	if accts != nil && accts.Kind == yaml.SequenceNode {
		for _, item := range accts.Content {
			if _, n := mapGet(item, "name"); n == nil || n.Value != name {
				continue
			}
			if flowOrAlias(item) || flowOrAlias(accts) {
				return nil, ErrUnsupportedLayout
			}
			if _, en := mapGet(item, "enable"); en != nil && en.Value == "false" {
				disabled = item
				continue
			}
			return item, nil
		}
	}
	if disabled != nil {
		return disabled, nil
	}
	return nil, fmt.Errorf("account %q not in config", name)
}

// indentStep is how far the account's nested keys are indented past their
// parent, 2 when it has none.
func indentStep(acct *yaml.Node) int {
	for i := 0; i+1 < len(acct.Content); i += 2 {
		v := acct.Content[i+1]
		if v.Kind == yaml.MappingNode && len(v.Content) > 0 && !flowOrAlias(v) {
			if step := v.Content[0].Column - acct.Content[i].Column; step > 0 {
				return step
			}
		}
	}
	return 2
}

// EditText returns data with e made on the lines of e.Account's
// folders.include, folders.archive and rules' move:, every other line kept
// as it is, and a line per change for the log. Nothing matching gives data
// back and no changes.
func EditText(data []byte, e FolderEdit) ([]byte, []string, error) {
	if e.Empty() {
		return data, nil, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("parsing config: %w", err)
	}
	acct, err := findAccount(&doc, e.Account)
	if err != nil {
		return nil, nil, err
	}
	t := splitText(data)
	var edits []textEdit
	var changes []string
	replace := func(n *yaml.Node, value string) error {
		line, from, to, err := t.span(n)
		if err != nil {
			return err
		}
		edits = append(edits, textEdit{kind: editReplace, line: line, from: from, to: to, text: scalarText(value, n.Style)})
		return nil
	}
	insertAfter := func(line int, lines ...string) {
		edits = append(edits, textEdit{kind: editInsert, line: line, insert: lines})
	}
	step := indentStep(acct)
	foldersKey, folders := mapGet(acct, "folders")
	includeKey, include := mapGet(folders, "include")

	// folders.include
	var items, names []*yaml.Node
	if include != nil && include.Kind == yaml.SequenceNode {
		for _, item := range include.Content {
			_, name := mapGet(item, "name")
			items, names = append(items, item), append(names, name)
		}
	}
	touched := e.Add != ""
	for _, name := range names {
		if name == nil {
			continue
		}
		if _, renamed := e.includeTo(name.Value); renamed || slices.Contains(e.Remove, name.Value) {
			touched = true
		}
	}
	if touched && (flowOrAlias(acct) || (folders != nil && flowOrAlias(folders)) || (include != nil && flowOrAlias(include))) {
		return nil, nil, ErrUnsupportedLayout
	}
	present := false
	for i, item := range items {
		name := names[i]
		if name == nil {
			continue
		}
		if slices.Contains(e.Remove, name.Value) {
			line, indent, err := t.dashOf(item)
			if err != nil {
				return nil, nil, err
			}
			edits = append(edits, textEdit{kind: editDelete, line: line, last: t.blockEnd(line, indent)})
			changes = append(changes, "folders.include: removed "+name.Value)
			continue
		}
		value := name.Value
		if to, ok := e.includeTo(name.Value); ok {
			if err := replace(name, to); err != nil {
				return nil, nil, err
			}
			changes = append(changes, "folders.include: "+name.Value+" → "+to)
			value = to
		}
		present = present || value == e.Add
	}
	if e.Add != "" && !present {
		entry := func(indent int, style yaml.Style) string {
			return strings.Repeat(" ", indent) + "- name: " + scalarText(e.Add, style)
		}
		switch {
		case len(items) > 0:
			last := items[len(items)-1]
			line, indent, err := t.dashOf(last)
			if err != nil {
				return nil, nil, err
			}
			style := yaml.DoubleQuotedStyle
			if n := names[len(names)-1]; n != nil {
				style = n.Style
			}
			insertAfter(t.blockEnd(line, indent), entry(indent, style))
		case include != nil && isNull(include):
			insertAfter(includeKey.Line-1, entry(includeKey.Column-1+step, yaml.DoubleQuotedStyle))
		case include != nil:
			return nil, nil, ErrUnsupportedLayout
		case folders != nil && folders.Kind == yaml.MappingNode && len(folders.Content) > 0:
			keyIndent := folders.Content[0].Column - 1
			end := t.blockEnd(foldersKey.Line-1, foldersKey.Column-1)
			insertAfter(end, strings.Repeat(" ", keyIndent)+"include:", entry(keyIndent+step, yaml.DoubleQuotedStyle))
		case folders != nil && isNull(folders):
			keyIndent := foldersKey.Column - 1 + step
			insertAfter(foldersKey.Line-1, strings.Repeat(" ", keyIndent)+"include:", entry(keyIndent+step, yaml.DoubleQuotedStyle))
		case folders != nil:
			return nil, nil, ErrUnsupportedLayout
		default:
			line, indent, err := t.dashOf(acct)
			if err != nil {
				return nil, nil, err
			}
			keyIndent := acct.Column - 1
			insertAfter(t.blockEnd(line, indent),
				strings.Repeat(" ", keyIndent)+"folders:",
				strings.Repeat(" ", keyIndent+step)+"include:",
				entry(keyIndent+2*step, yaml.DoubleQuotedStyle))
		}
		changes = append(changes, "folders.include: added "+e.Add)
	}

	// rules' move:
	if _, rules := mapGet(acct, "rules"); rules != nil && rules.Kind == yaml.SequenceNode {
		for _, rule := range rules.Content {
			_, move := mapGet(rule, "move")
			if move == nil || e.Rename[move.Value] == "" {
				continue
			}
			if flowOrAlias(rules) || flowOrAlias(rule) {
				return nil, nil, ErrUnsupportedLayout
			}
			to := e.Rename[move.Value]
			if err := replace(move, to); err != nil {
				return nil, nil, err
			}
			ruleName := ""
			if _, n := mapGet(rule, "name"); n != nil {
				ruleName = n.Value
			}
			changes = append(changes, "rule "+ruleName+": move "+move.Value+" → "+to)
		}
	}

	// folders.archive
	if _, archive := mapGet(folders, "archive"); archive != nil && e.Rename[archive.Value] != "" {
		if flowOrAlias(folders) {
			return nil, nil, ErrUnsupportedLayout
		}
		to := e.Rename[archive.Value]
		if err := replace(archive, to); err != nil {
			return nil, nil, err
		}
		changes = append(changes, "folders.archive: "+archive.Value+" → "+to)
	}

	if len(edits) == 0 {
		return data, nil, nil
	}
	t.apply(edits)
	return t.bytes(), changes, nil
}
