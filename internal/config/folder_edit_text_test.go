package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/zhecho/m9s/internal/config"
)

func TestEditText(t *testing.T) {
	rename := map[string]string{"Work": "Job", "Work/2025": "Job/2025"}
	cases := []struct {
		name        string
		in, want    string
		edit        config.FolderEdit
		wantChanges []string
		wantErr     error
	}{
		{
			name: "add after last entry, comment kept after it",
			in: `accounts:
  - name: test
    folders:
      include:
        - name: "Work"
        # keep this comment
      exclude:
        - Spam
`,
			edit: config.FolderEdit{Add: "Finance"},
			want: `accounts:
  - name: test
    folders:
      include:
        - name: "Work"
        - name: "Finance"
        # keep this comment
      exclude:
        - Spam
`,
			wantChanges: []string{"folders.include: added Finance"},
		},
		{
			name: "add include to folders without one",
			in: `accounts:
  - name: test
    folders:
      badge_poll: 60s
  - name: other
`,
			edit: config.FolderEdit{Add: "Finance"},
			want: `accounts:
  - name: test
    folders:
      badge_poll: 60s
      include:
        - name: "Finance"
  - name: other
`,
			wantChanges: []string{"folders.include: added Finance"},
		},
		{
			name: "add folders to an account without one, 4-space indent",
			in: `accounts:
    - name: test
      imap:
          host: imap.x.io
ui:
    theme: x
`,
			edit: config.FolderEdit{Add: "Finance"},
			want: `accounts:
    - name: test
      imap:
          host: imap.x.io
      folders:
          include:
              - name: "Finance"
ui:
    theme: x
`,
			wantChanges: []string{"folders.include: added Finance"},
		},
		{
			name: "add keeps plain style",
			in: `accounts:
  - name: test
    folders:
      include:
        - name: Work
`,
			edit: config.FolderEdit{Add: "Finance"},
			want: `accounts:
  - name: test
    folders:
      include:
        - name: Work
        - name: Finance
`,
			wantChanges: []string{"folders.include: added Finance"},
		},
		{
			name: "add to include that is already there is nothing",
			in: `accounts:
  - name: test
    folders:
      include:
        - name: Work
`,
			edit: config.FolderEdit{Add: "Work"},
			want: `accounts:
  - name: test
    folders:
      include:
        - name: Work
`,
		},
		{
			name: "rename include, rule move and archive, styles and comments kept",
			in: `accounts:
  - name: test
    folders:
      archive: Work/2025
      include:
        - name: Work # my work
        - name: 'Work/2025'
    rules:
      - name: newsletters
        when:
          - headers: [From]
            regex: 'x'
        move: "Work/2025"
`,
			edit: config.FolderEdit{Rename: rename},
			want: `accounts:
  - name: test
    folders:
      archive: Job/2025
      include:
        - name: Job # my work
        - name: 'Job/2025'
    rules:
      - name: newsletters
        when:
          - headers: [From]
            regex: 'x'
        move: "Job/2025"
`,
			wantChanges: []string{
				"folders.include: Work → Job",
				"folders.include: Work/2025 → Job/2025",
				"rule newsletters: move Work/2025 → Job/2025",
				"folders.archive: Work/2025 → Job/2025",
			},
		},
		{
			name: "remove an entry with its own keys",
			in: `accounts:
  - name: test
    folders:
      include:
        - name: Work
        - name: Projects
          badge_poll: 30s
        - name: Other
`,
			edit: config.FolderEdit{Remove: []string{"Projects"}},
			want: `accounts:
  - name: test
    folders:
      include:
        - name: Work
        - name: Other
`,
			wantChanges: []string{"folders.include: removed Projects"},
		},
		{
			name:        "CRLF line ends",
			in:          "accounts:\r\n  - name: test\r\n    folders:\r\n      include:\r\n        - name: Work\r\n",
			edit:        config.FolderEdit{Add: "Finance"},
			want:        "accounts:\r\n  - name: test\r\n    folders:\r\n      include:\r\n        - name: Work\r\n        - name: Finance\r\n",
			wantChanges: []string{"folders.include: added Finance"},
		},
		{
			name: "only the named account changes, a disabled one before it stays",
			in: `accounts:
  - name: old
    enable: false
    folders:
      include:
        - name: Work
  - name: test
    folders:
      include:
        - name: Work
`,
			edit: config.FolderEdit{Rename: rename},
			want: `accounts:
  - name: old
    enable: false
    folders:
      include:
        - name: Work
  - name: test
    folders:
      include:
        - name: Job
`,
			wantChanges: []string{"folders.include: Work → Job"},
		},
		{
			name: "flow style include is not edited",
			in: `accounts:
  - name: test
    folders:
      include: [{name: Work}]
`,
			edit:    config.FolderEdit{Add: "Finance"},
			wantErr: config.ErrUnsupportedLayout,
		},
		{
			name: "nothing matches: same text, no changes",
			in: `accounts:
  - name: test
    folders:
      include:
        - name: Other # x
`,
			edit: config.FolderEdit{Rename: rename},
			want: `accounts:
  - name: test
    folders:
      include:
        - name: Other # x
`,
		},
		{
			name:        "dot delimiter: server names in include, slash form in rules",
			in:          "accounts:\n  - name: test\n    folders:\n      include:\n        - name: Work.2025\n    rules:\n      - name: n\n        when:\n          - any: x\n        move: Work/2025\n",
			edit:        config.FolderEdit{Rename: map[string]string{"Work": "Job", "Work.2025": "Job.2025", "Work/2025": "Job/2025"}},
			want:        "accounts:\n  - name: test\n    folders:\n      include:\n        - name: Job.2025\n    rules:\n      - name: n\n        when:\n          - any: x\n        move: Job/2025\n",
			wantChanges: []string{"folders.include: Work.2025 → Job.2025", "rule n: move Work/2025 → Job/2025"},
		},
		{
			name: "a name that needs quotes is quoted",
			in: `accounts:
  - name: test
    folders:
      include:
        - name: Work
`,
			edit: config.FolderEdit{Rename: map[string]string{"Work": "Job: #1"}},
			want: `accounts:
  - name: test
    folders:
      include:
        - name: "Job: #1"
`,
			wantChanges: []string{"folders.include: Work → Job: #1"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := c.edit
			e.Account = "test"
			out, changes, err := config.EditText([]byte(c.in), e)
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("err %v, want %v", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("EditText: %v", err)
			}
			if string(out) != c.want {
				t.Fatalf("got:\n%s\nwant:\n%s", out, c.want)
			}
			if strings.Join(changes, "|") != strings.Join(c.wantChanges, "|") {
				t.Fatalf("changes %q, want %q", changes, c.wantChanges)
			}
		})
	}
}

func TestEditText_unknownAccount(t *testing.T) {
	_, _, err := config.EditText([]byte("accounts:\n  - name: a\n"), config.FolderEdit{Account: "b", Add: "X"})
	if err == nil || !strings.Contains(err.Error(), `account "b" not in config`) {
		t.Fatalf("err %v", err)
	}
}
