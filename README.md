# m9s

![main screen](screenshots/screenshot_main.jpg)

![passwords at startup](screenshots/screenshot_login.jpg)

![help](screenshots/screenshot_help.jpg)

A terminal-based email client with a three-pane TUI and local draft storage.
Each account uses one of three providers:

| Provider | `provider:` | Talks to | Sign-in |
|----------|-------------|----------|---------|
| IMAP/SMTP | `imap` (default) | any IMAP and SMTP server | password (env, KeePassXC, command, config or Keychain) — see [IMAP/SMTP accounts](#imapsmtp-accounts) |
| Gmail | `gmail` | the Gmail REST API | OAuth, secrets in KeePassXC — see [Gmail (API)](#gmail-api) |
| Microsoft 365 / Outlook.com | `microsoft` | Microsoft Graph | OAuth, token in KeePassXC — see [Microsoft 365 / Outlook.com (Graph API)](#microsoft-365--outlookcom-graph-api) |

Accounts of all three kinds can be configured side by side and switched
with `[` / `]`.

## Contents

- [Screen](#screen)
  - [Connection status](#connection-status)
  - [The log, and one m9s at a time](#the-log-and-one-m9s-at-a-time)
- [Installation](#installation)
  - [From source](#from-source)
  - [Version](#version)
- [Configuration](#configuration)
  - [Config file and `m9s check`](#config-file-and-m9s-check)
  - [Turning an account off](#turning-an-account-off)
  - [Editing the config from m9s](#editing-the-config-from-m9s)
  - [Settings for every account](#settings-for-every-account)
  - [Themes](#themes)
  - [KeePassXC setup](#keepassxc-setup)
  - [Passwords at startup](#passwords-at-startup)
- [IMAP/SMTP accounts](#imapsmtp-accounts)
  - [Setup (one time)](#setup-one-time)
  - [Config](#config)
  - [Credentials](#credentials)
  - [Signing in](#signing-in)
  - [Using IMAP in m9s](#using-imap-in-m9s)
- [Gmail (API)](#gmail-api)
  - [Setup (one time)](#setup-one-time-1)
  - [Config](#config-1)
  - [Credentials](#credentials-1)
  - [Signing in](#signing-in-1)
  - [Using Gmail in m9s](#using-gmail-in-m9s)
- [Microsoft 365 / Outlook.com (Graph API)](#microsoft-365--outlookcom-graph-api)
  - [Setup (one time)](#setup-one-time-2)
  - [Config](#config-2)
  - [Credentials](#credentials-2)
  - [Signing in](#signing-in-2)
  - [Using Outlook in m9s](#using-outlook-in-m9s)
- [Keybindings](#keybindings)
  - [Keys](#keys)
  - [Move, archive, star, forward](#move-archive-star-forward)
  - [Managing folders](#managing-folders)
  - [Selecting several messages](#selecting-several-messages)
  - [Deleting in Deleted Items](#deleting-in-deleted-items)
  - [`:` command prompt](#-command-prompt)
  - [`/` filter](#-filter)
  - [`\` server search](#-server-search)
  - [Mail list order](#mail-list-order)
  - [Reading a message in the browser](#reading-a-message-in-the-browser)
  - [Attachments](#attachments)
  - [New message: the To: question](#new-message-the-to-question)
  - [Custom keybindings](#custom-keybindings)
- [Mail rules](#mail-rules)
- [CLI Commands](#cli-commands)
  - [`m9s check`](#m9s-check)
  - [`m9s login` / `m9s logout`](#m9s-login--m9s-logout)
  - [`m9s send`](#m9s-send)
- [Local Draft Storage](#local-draft-storage)
- [Open issues](#open-issues)
- [Roadmap](#roadmap)
- [License](#license)

## Screen

```text
Account:  personal            <j/k> Navigate     </> Filter   <r> Reply           __  __  ___
User:     you@example.com     <g/G> Top/Bottom   <?> Help     <R> Reply all      |  \/  |/ _ \ ___
Folder:   INBOX               <tab> Next pane    <q> Quit     <d> Delete         | |\/| | (_) / __|
Unread:   3 of 128            <[ ]> Account                   <u> Unread         | |  | |\__, \__ \
Status:   ● connected         <:>   Command                   <b> Browser        |_|  |_|  /_/|___/
Provider: imap / v1.0.0       <c>   Compose                   <s> Save
RSRV:     Dovecot / -         <S>   Sync                      <o> Open
                              <l>   Logs
┌─ FOLDERS ───────────┬─ MAIL LIST ────────────────────────────────────────────────────────────┐
│ personal            │ ● Alice     Re: Meeting tomorrow                          Nov 11 10:23 │
│  INBOX (3)          │ ● Bob       Deploy done                                   Nov 11 09:41 │
│  Sent               │   Carol     Lunch plans?                                  Nov 10 18:02 │
│  Drafts             ├─ PREVIEW ──────────────────────────────────────────────────────────────┤
│  Trash              │ From: Alice <alice@example.com>                                        │
│  Local Drafts       │ Can we move the meeting to 3pm?                                        │
├─────────────────────┴─────────────────────────── LOG ────────────────────────────────────────┤
│ 2026-11-26 09:24:20 INFO  [personal] Connected                                               │
│ 2026-11-26 09:24:23 INFO  [personal] Sync complete                                           │
└──────────────────────────────────────────────────────────────────────────────────────────────┘
 <personal>  <INBOX>                                                              Sync complete
```

- **Top bar** — the active account, its user, the open folder, that folder's
  unread and total message counts, the connection status, the provider with
  the m9s version (`Provider:`), and the server's name and version (`RSRV:`):
  what an IMAP server reports about itself (`-` when it tells none),
  `Gmail API / v1 (rev …)` for Gmail, `Microsoft Graph / v1.0` for Microsoft.
  Beside it are the
  keys that work right now; the last column changes with the focused pane. On a
  narrow terminal the logo is dropped first, then key columns from the right.
- **Folders** (left) — the folder tree of the active account, with the account
  name at its top. Every configured account is available from startup, even
  if it cannot connect; switch with `[` / `]` or
  `:<account>`. Moving the cursor onto a folder opens it; `enter` opens it
  immediately.
- **New mail** — m9s keeps an IMAP IDLE connection on INBOX, so new or
  removed messages there show up immediately (the list reloads in place,
  keeping your cursor and filter, and INBOX's count updates). Other folders
  refresh their counts on the `badge_poll` interval or with `S`. Gmail and
  Microsoft accounts have no IDLE: they ask the server what changed every
  `badge_poll` (default 30 s).
- **Mail list / preview** (right) — a message is marked as read when you move
  onto it in the mail list (its `●` goes at once), not while you browse
  folders. `u` marks it unread again.
- **Long folders** — the list loads the newest 50 messages (or Gmail
  conversations), and the next 50 when the cursor reaches the last row. The
  title says how many are loaded of how many the folder has, and how many are
  unread: `MAIL LIST [50 of 2,431 conversations · 131 unread]`; the `of …`
  goes once everything is loaded. New mail and syncs refresh the list in
  place, keeping as many rows as you loaded. (IMAP: the unfiltered first page
  comes from the server; further pages and the filter come from the local
  copy.)
- **Resizing the preview** — drag the border between the mail list and the
  preview up or down with the mouse. The size you leave is remembered in
  `~/.local/state/m9s/layout.json` and used next time; `ui.mail_list_rows`
  (default 10) is the size before you ever drag.
- **Log pane** (bottom, full width; 12 lines by default) — the log as it
  happens, the same lines as the log page (`l`, which still opens the
  full-screen log), newest at the bottom. It follows new lines while scrolled
  to the end; scroll up to read and it stays put; back at the end (`j`, `G`)
  it follows again. `tab` reaches it after the preview, or click it; there
  `j`/`k`, `g`/`G` and the arrows scroll, `/` filters it as on the log page
  (the title then reads `LOG — /text (shown of total)`), and `esc` clears
  the filter, then leaves it for the folders. Message keys (`d`, `r`, …) do
  nothing there.
- **Resizing the log pane** — drag its top border with the mouse. The size
  is remembered in `layout.json` next to the mail list's; `ui.log_pane_rows`
  (default 12) is the size before you drag. A short terminal shrinks the log
  first (down to one line; the panes above keep at least 10 lines when there
  is room). `ui.log_pane: false` hides the pane; the log page (`l`) is there
  either way.
- **Selecting text** — drag with the left mouse button to select text inside
  one pane; when you let go it is copied to the clipboard (`Copied N
  characters` on the bottom row). A click without dragging works as before.
- **Local copy of all mail** — m9s keeps a full copy of every account under
  `~/.local/share/m9s/mail/` (under `$XDG_DATA_HOME` when set): an SQLite
  index (`index.db`) plus one raw `.eml` file per message:
  `<account>/<folder>/<uid>.eml` for IMAP, `<account>/<id>.eml` for Gmail and
  Microsoft (a message under several labels is kept once). Folder lists, mail
  lists and messages are shown from this copy at once — also at startup and
  without a connection — and refreshed when the server answers. The copy is
  filled in the background (for IMAP over a separate connection per account):
  headers first, then message content, INBOX and the newest first; the Status
  row shows `saving mail 1200/53000 (2%)` while it runs (Gmail and Microsoft
  show `syncing INBOX 300/5400 (5%)` before it while the headers are
  copied; see [First sync](#first-sync)). Afterwards an IMAP account
  is compared with the server every 5 minutes and whenever new mail arrives in
  INBOX; Gmail and Microsoft ask what changed every `badge_poll` and fetch
  missing content every `body_cache_poll`. So mail deleted or read elsewhere
  is updated here too. The copy is not encrypted (files are readable by you
  only) and needs as much disk as your mailboxes; delete the directory at any
  time and it is downloaded again. Keep it off iCloud/Dropbox/network drives.
- **Bottom row** — where you are (`<account> <folder>`, plus `</filter>` when a
  filter is active), what you started that is still running, and transient
  messages. While a search, a delete, a send, opening a folder or a message
  that has to come from the server, or any other action you started runs, a
  spinner and its name stay there until it is done or failed
  (`⠹ searching Gmail for "invoice"… +1`; `+1` counts the others running).
  Work done in under 0.3 s does not show. The background sync never shows
  there: it is on the Status row.

### Connection status

| Status | Meaning |
|--------|---------|
| `… connecting` | connecting, or retrying |
| `● connected` | folder list received |
| `✗ <reason> · retry in 8s` | the connection failed or was lost; m9s retries by itself |
| `✗ <reason> · stopped, S retries` | 10 tries in a row failed; this account waits for `S` |
| `✗ offline · waiting for network` | the computer is offline; every account waits for the network to come back, or `S` |
| `✗ auth failed` / `✗ no password` | credentials were rejected or missing; not retried automatically |
| `✗ sign in again` | Gmail or Microsoft no longer accepts the saved sign-in; run `m9s login <account>` in another terminal, then press `S` |

m9s reconnects automatically: after a failure it retries after 2 s, doubling
up to 60 s — also when a working connection drops (network change, laptop
sleep). Your open folder, cursor and filter are kept. Press `S` to retry
immediately. When the computer wakes from sleep or its network addresses
change, every account that is retrying tries at once, with 10 fresh tries;
when one account connects, the others that are retrying try at once too.

After 10 failed tries in a row (about 5 minutes) an account stops trying.
If the computer is offline then — the lid was closed, there is no Wi-Fi, the
server's name cannot be looked up or there is no route to it, and no other
account is connected — **every** account stops trying, also those still
counting their tries. They all try again by themselves when the network
comes back: the computer wakes from sleep, its network addresses change, or
any account connects (`S` on one is enough). m9s finds this out from the
computer itself every 5 s and sends nothing over the network for it. An
account that stopped for another reason (the server is down, a TLS error)
waits for `S`, not for a wake or a network change; the others carry on. If
the computer later goes offline, it stops with the others and comes back
with them. Each time it starts again, an account has 10 more tries.

Wrong credentials are not retried automatically, because repeated bad
logins can lock a mailbox.
Passwords are looked up once, when m9s starts (see
[Passwords at startup](#passwords-at-startup)), so after fixing one — in
KeePassXC, the config, the Keychain or wherever it lives — **restart m9s**;
`S` only tries again with the password it already has.

The first failure, the stop after 10 tries, going offline (once, for all
accounts) and the recovery are reported on the bottom row; every attempt is
written to the log (`l`).

### The log, and one m9s at a time

The log (`l`, and the log pane at the bottom of the screen) is kept in
`~/.local/state/m9s/m9s.log` (under `$XDG_STATE_HOME/m9s/` when set), private
to you, and appended to as things happen. When m9s starts, the log view begins with the last 2,000 lines of
earlier runs, then a line marking this one:
`── m9s v1.2.0 started (pid 1234) ──`. The file reads as plain text
(`less`, `grep`): `2026-11-26 09:24:23 ERROR [work] connection failed …`. Past
5 MB it moves to `m9s.log.1`, replacing the previous one, and a new file
starts, so it never takes more than about 10 MB. As before, passwords and
tokens are never logged. If the file cannot be written (a full disk, say),
m9s says so once in the log (`l`), keeps the log there, tries the file again
with the next line, and runs on.

The commands `m9s login`, `logout`, `check` and `send` log to the same file:
the command as typed (a message's text left out: `--body=…(120 chars)`),
what it prints as its result, and how it ended:

```text
2026-11-26 15:12:57 INFO  [cli] m9s login work --smtp
2026-11-26 15:12:59 INFO  [cli] smtp: ✓ login OK
2026-11-26 15:12:59 INFO  [cli] m9s login: done
```

Prompts and what you type at them are not logged. An open m9s shows these
lines in its log (`l`) within a second, so after `m9s login` in another
terminal you can see it worked before pressing `S`. Only the open m9s
rotates the file.

Only one m9s runs at a time, per user. A second one prints

```text
m9s is already running (pid 1234); this one quits in 3 seconds.
```

and quits. The lock (`m9s.lock`, next to the log) is held by the running m9s
and freed by the system when it ends, also after a crash, so it never needs
clearing by hand; a `:config` restart takes it again at once. `m9s login`,
`logout`, `check` and `send` are not affected: run them in another terminal
while m9s is open.

## Installation

### From source

Requires Go 1.26 or newer.

```bash
go install github.com/zhecho/m9s@latest
```

Or from a clone:

```bash
git clone https://github.com/zhecho/m9s
cd m9s
go install .
```

The binary is placed in `$GOPATH/bin/m9s` (or `~/go/bin/m9s`).

### Version

`m9s --version` prints the version, and the top bar shows it next to the
account's provider (`Provider / Version`). Releases are git tags (`v1.0.0`).
Built from a clean checkout of a tag, the binary reports that tag; built from
anywhere else, Go's pseudo-version (`v1.0.1-0.<date>-<commit>`, plus `+dirty`
with uncommitted changes); `dev` when Go has no version information. To set
it by hand:

```bash
go build -ldflags "-X github.com/zhecho/m9s/internal/version.Version=v1.0.0" .
```

**Upgrading to v1.2.0:** on the first start, m9s adds a search column to its
local copy (`~/.local/share/m9s/mail/index.db`) and fills it for every stored
message, once. On a large mailbox the screen takes a few seconds longer to
appear that one time. The `/` filter uses that column to search whole
folders.

## Configuration

These settings apply to every account, whatever its provider. Each account
type then has its own section with the same parts, in the same order:
[IMAP/SMTP accounts](#imapsmtp-accounts), [Gmail (API)](#gmail-api) and
[Microsoft 365 / Outlook.com](#microsoft-365--outlookcom-graph-api).

### Config file and `m9s check`

Config file location: `~/.config/m9s/config.yaml` (another one with `-c <path>`).

Run `m9s check` after editing your config: it verifies IMAP and SMTP
connectivity, or the Gmail / Microsoft sign-in, for every account.

### Turning an account off

`enable: false` on an account leaves it out entirely: m9s does not load it,
and its other settings are not checked, so a half-finished account cannot stop
m9s from starting. `enable: true`, or no `enable` line, loads it. If every
account is disabled, m9s does not start.

### Editing the config from m9s

`:config` opens the config file (the one given with `-c`, or the default) in
`ui.editor`, or `$EDITOR` if that's not set. Save and quit, and m9s checks it:

- **valid and changed** — the file is replaced and m9s restarts itself with
  it (same binary and flags), so every setting applies, accounts included.
  The startup passwords window shows briefly again;
- **unchanged**, or the editor exits with an error (vim `:cq`) — nothing
  happens;
- **invalid** (bad YAML, or no account m9s can start) — the file is left as
  it was and a dialog shows the error: **Edit again** reopens your edit,
  **Discard** (or `esc`) drops it. m9s keeps running with the old config.

The editor works on a copy next to the file, and the file is only replaced
once the copy checks out. Its permissions are kept, and a symlinked config
stays a symlink.

### Settings for every account

Each account has these keys whatever its provider, next to the provider's
own block (`imap:` / `smtp:`, `gmail:` or `microsoft:`, see the account
sections below). `ui:` is for m9s as a whole.

```yaml
accounts:
  - name: personal
    enable: true              # false leaves the account out, as if it were not here (default true)
    provider: imap            # imap (default), gmail or microsoft
    keepassxc: true           # take secrets from the running KeePassXC (see "KeePassXC setup")
    folders:
      auto_detect: true       # discover INBOX/Sent/Drafts/Trash/Spam by IMAP attributes
      badge_poll: 60s         # how often to refresh unread counts (default: 60s; 30s for Gmail and Microsoft)
      body_cache_poll: 10m    # Gmail and Microsoft: how often missing message content is fetched (default: 10m)
      include:                # folders to show besides the auto-detected ones (n in the Folders pane adds here)
        - name: "Work"
        - name: "Archive"
      exclude:
        - "Spam"              # suppress this folder from the sidebar
      archive: "Archive/2026" # where `a` archives to on IMAP and Microsoft (default: the server's archive folder)

ui:
  theme: solarized-dark       # see "Themes" below (legacy key: skin)
  colors:                     # optional per-role overrides on top of the theme
    accent: "#ff79c6"
  editor: $EDITOR             # editor command for composing mail; falls back to $EDITOR env var
  date_format: "Jan 02 15:04" # Go time format string
  mail_list_rows: 10          # messages visible in the mail list; the preview gets the rest (default: 10)
  log_pane: true              # the log as a pane at the bottom of the screen (default: true)
  log_pane_rows: 12           # its height in lines; dragging its border overrides it (default: 12)
  attachment_dir: ~/Downloads # where s saves attachments without asking (default: ask each time)
```

### Themes

Built-in themes: `solarized-dark` (default), `solarized-light`, `dracula`,
`gruvbox-dark`, `nord`, `monokai`.

If `ui.theme` is not a built-in name, m9s loads `~/.config/m9s/themes/<name>.yaml`:

```yaml
name: mine
colors:
  background: "#101010"
  accent:     "#ff8800"
```

Roles a theme leaves out keep the `solarized-dark` colour. `ui.colors` overrides
single roles on top of whichever theme is active. Roles: `background`, `foreground`,
`unread`, `selected_bg`, `selected_fg`, `accent`, `dim`, `header_bg`, `header_fg`,
`statusbar_bg`, `label`, `border`, `flash_ok`, `flash_err`, `warn` (log warnings),
`heading` (yellow: the top bar's labels, the logo and the keys in `:help`),
`search_match` (yellow: the matches of a `/` search on the raw page and in
`:help`). Values are `#rrggbb`,
a colour name (`red`, `navy`, …) or `default`.

An unknown theme, unknown role or invalid colour does not stop m9s: the default is
used and a warning is shown in the status bar and the log (`l`).

The page `b` opens in the browser has a Light and a Dark mode (see
[Reading a message in the browser](#reading-a-message-in-the-browser)). Their
themes:

```yaml
ui:
  browser:
    light_theme: solarized-light   # default: ui.theme if it is light, else solarized-light
    dark_theme:  solarized-dark    # default: ui.theme if it is dark, else solarized-dark
```

Both take any built-in or custom theme name. `ui.colors` applies only to the
mode whose theme is `ui.theme`. A theme counts as light when its `background`
is a light colour; with `background: default` (a see-through terminal), when
its text is dark. A theme that cannot be loaded is replaced by plain
`solarized-light` (Light) or `solarized-dark` (Dark), with a warning. A colour
set to `default` takes that mode's Solarized colour.

### KeePassXC setup

m9s can take secrets — IMAP/SMTP passwords, the Gmail client and token, the
Microsoft token — from the **running** KeePassXC app instead of from the
config. KeePassXC does the unlocking itself — with Touch ID where you have it
set up — so m9s never sees or asks for the master password or key file.
(Touch ID needs one unlock with the master password after KeePassXC starts;
that is KeePassXC's rule.) Which entries each account needs is in its
**Credentials** section.

One-time setup:

1. In KeePassXC: **Settings → Browser Integration → Enable browser
   integration**. You do not need to tick any browser. m9s talks to KeePassXC
   over the same local channel the browser extension uses.
2. In the m9s config, add `keepassxc: true` to the account.
3. Start m9s. The first time, KeePassXC asks you to allow a new connection
   and name it: type `m9s`. That approval is remembered in the macOS Keychain
   (service `m9s`, account `keepassxc/association`), so you are asked once.

If KeePassXC is locked, it shows its unlock window and m9s waits (Esc to
skip). The first time m9s asks for an entry, KeePassXC may also ask you to
allow access to it (tick **Remember** so it does not ask again); if that takes
more than a second the window says so, and Esc or the 2-minute limit apply
there too. If KeePassXC is not running or browser integration is off, the
`keepassxc` column says so and the next source is tried.

### Passwords at startup

Every time m9s starts, before the main screen, a window shows where each
account's passwords are coming from:

```text
┌─ m9s · getting passwords ────────────────────────────────────────────────────────────────┐
│ Tried in this order, first one found wins:                                               │
│                                                                                          │
│ account          1 env          2 keepassxc    3 password_cmd  4 plain text   5 keychain │
│ mitko-example    –              ✔ used         –               –              ·          │
│ e2e-example      ✔ used         ·              –               –              ·          │
│ survey           –              … asking       –               waiting        waiting    │
│                                                                                          │
│ KeePassXC is locked — unlock it in the KeePassXC window…                                 │
│ esc  skip KeePassXC                                                                      │
│                                                                                          │
│ – not set    · not needed, already found    ✔ used    ✗ failed                           │
└──────────────────────────────────────────────────────────────────────────────────────────┘
```

How it ends:

| What happened | What you see |
|---|---|
| Every account has its passwords and nothing failed | The window flashes by and m9s opens. |
| m9s is waiting for KeePassXC (unlock, or approving m9s) | The window stays until KeePassXC answers. **Esc** stops waiting and moves on to the next source; after 2 minutes it gives up by itself. |
| Every account works, but a source failed on the way (e.g. KeePassXC not running, so the plain `password` was used) | What failed is listed; m9s opens after 5 s or any key — so you notice you are on a fallback. |
| Some accounts have no password | They are listed with the reason; m9s opens **without them** after 5 s or any key. |
| No account has a password | The reasons are listed and m9s closes after 8 s (or any key) with exit status 1. |

`q` or Ctrl-C in the window quits without starting. Every failure is also
written to the log (`l`); passwords never are.

## IMAP/SMTP accounts

An account with `provider: imap` (the default) talks to any IMAP server for
reading and any SMTP server for sending, with a password for each. For a
Gmail or Outlook.com / Microsoft 365 mailbox, use its own provider instead:
[Gmail (API)](#gmail-api) or
[Microsoft 365 / Outlook.com](#microsoft-365--outlookcom-graph-api).

### Setup (one time)

From your mail provider's help pages (or your IT), note:

- the **IMAP** server name and port: 993 with TLS, or 143 with STARTTLS;
- the **SMTP** server name and port: 465 with TLS, or 587 with STARTTLS;
- the **user name**, usually your full address, and the password. Some
  providers want an app password instead of your normal one when two-step
  sign-in is on.

### Config

```yaml
accounts:
  - name: personal
    provider: imap            # the default: may be left out
    keepassxc: true           # take both passwords from the running KeePassXC (see "Credentials")
    imap:
      host: mail.example.com
      port: 993
      tls: true               # true = implicit TLS (port 465/993)
                              # false = STARTTLS (port 587/143)
      tls_skip_verify: false  # set true only for self-signed certs
      user: you@example.com
      password: ""            # plain text — use password_cmd instead
      password_cmd: "pass email/personal"  # shell command, output used as password
    smtp:
      host: mail.example.com
      port: 587
      tls: false              # false = STARTTLS on port 587
      user: you@example.com
      password_cmd: "pass email/personal"

  - name: work
    provider: imap            # the default: may be left out
    imap:
      host: mail.company.com
      port: 993
      tls: true
      user: you@company.com
      password_cmd: "pass email/work"
    smtp:
      host: mail.company.com
      port: 587
      tls: false
      user: you@company.com
      password_cmd: "pass email/work"
```

The keys every account has (`enable`, `folders`, …) are in
[Settings for every account](#settings-for-every-account).

### Credentials

For each account and each service (IMAP, SMTP) these are tried in order; the
first one that gives a password wins:

1. **env** — `<ACCOUNT>_IMAP_PASSWORD` / `<ACCOUNT>_SMTP_PASSWORD`, then
   `<ACCOUNT>_IMAP_PASSWORD_CMD` / `<ACCOUNT>_SMTP_PASSWORD_CMD` (run as a shell command)
2. **keepassxc** — the running KeePassXC, if the account has `keepassxc: true`
3. **password_cmd** — the field in config (run as a shell command)
4. **plain text** — the `password` field in config
5. **keychain** — the macOS Keychain entry stored by `m9s login`

`<ACCOUNT>` is the account name uppercased with non-alphanumeric characters
replaced by `_`. E.g., account name `my work` → `MY_WORK`.

A command (`*_PASSWORD_CMD`, `password_cmd`) may run for at most 2 minutes.
A source that is set but fails (KeePassXC not running, a command that exits
with an error or runs too long, …) does not stop the search: it is shown as failed and the next
one is tried. An account is used only if **both** its IMAP and SMTP passwords
were found. `m9s check` prints which source each password came from, and why
any source failed.

With `keepassxc: true` (see [KeePassXC setup](#keepassxc-setup)), each mail
entry in KeePassXC needs:

- **URL**: the mail server, as `https://<host>` — the `host` from the
  account's `imap:` (and `smtp:`) section, e.g. `https://mail.example.com`;
- **User name**: the account's `user` (case and surrounding spaces do not
  matter). Keep `user` under `imap:` and `smtp:` — it is how m9s tells
  entries on the same server apart.

For each service m9s asks KeePassXC for the entries on that host and takes
the one whose user name equals the service's `user`. Several accounts on one
server are fetched with one request. If no entry matches, or two do, the
window says so and the next source is tried.

### Signing in

An IMAP/SMTP account signs in with its password each time it connects. To
keep the passwords in the macOS Keychain, leave `password`, `password_cmd`
and `keepassxc` out of the account and run:

```sh
m9s login work            # prompts once, verifies IMAP + SMTP, stores both
m9s login work --smtp     # only the SMTP password (also --imap)
m9s login work --no-verify
m9s logout work           # remove the entries
echo "$PW" | m9s login work   # non-interactive: reads stdin when it is not a terminal
```

Entries live in the login keychain under service `m9s`, account `<name>/imap` and
`<name>/smtp` — visible in Keychain Access (the value is stored base64-encoded by
go-keyring, so read it through m9s rather than `security -w`). Nothing is stored if
verification fails.

Passwords are looked up once, at startup; after changing one, restart m9s.

### Using IMAP in m9s

- The server's folders are the folders. With `folders.auto_detect`, the
  special ones (INBOX, Sent, Drafts, Trash, Spam) are found by the folder
  attributes the server sets.
- New mail in INBOX shows up at once (IMAP IDLE); other folders refresh their
  counts every `badge_poll` or with `S`.
- Every row is one message (no conversations). `*` sets or clears the
  `\Flagged` flag;
  `a` archives to `folders.archive`, else the server's `\Archive` folder,
  else one called `Archive`; `m` moves to another folder.
- `/` filters the whole folder as you type; `\` runs a text search on the
  server; `esc` returns to the folder.
- Sending goes out over SMTP; a server draft is replaced when you edit it.

## Gmail (API)

An account with `provider: gmail` talks to the Gmail REST API instead of IMAP/SMTP:
labels are folders, mail is grouped in conversations, and sending goes through
the API. Sign-in is OAuth, so you need a (free) Google Cloud project once.
Everything secret lives in KeePassXC, so `keepassxc: true` is required.

### Setup (one time)

No billing account is needed. The OAuth client is not given any IAM role:
m9s calls Gmail as you, with the access you approve at `m9s login`. The
project only needs the Gmail API turned on and a consent screen that lets
your account in.

1. Enable the Gmail API on the client's project. The client ID begins with
   the project **number** (`1234-abc.apps.googleusercontent.com` → `1234`):

   ```sh
   gcloud auth login
   gcloud projects list --filter="projectNumber=1234" --format="value(projectId)"
   gcloud config set project <PROJECT_ID>
   gcloud services enable gmail.googleapis.com
   gcloud services list --enabled --filter="config.name=gmail.googleapis.com"   # check
   ```

   To keep this in code instead, it is one OpenTofu/Terraform
   `google_project_service` resource for `gmail.googleapis.com`.
2. In the web console, **Google Auth platform** (older menus: APIs & Services
   → OAuth consent screen). gcloud cannot set this for a personal Gmail
   account (`gcloud iap oauth-brands` only makes Workspace "Internal" brands):
   - **Branding**: app name `m9s`, user type **External**.
   - **Data access** (optional): add the scope `https://mail.google.com/` —
     the only one m9s asks for (read, send, delete for good).
   - **Audience**: **Publish app** so it is "In production". While it is in
     "Testing", only the Test users listed there can sign in and Google
     expires refresh tokens after 7 days.
3. **Clients**: create an OAuth client of type **Desktop app** (m9s signs in
   on a `127.0.0.1` redirect; a "Web application" client fails with
   `redirect_uri_mismatch`). Note its client ID and client secret.

### Config

```yaml
accounts:
  - name: gmail-camper
    provider: gmail
    keepassxc: true                    # required for Gmail
    gmail:
      user: someone@gmail.com
      client_id: 1234-abc.apps.googleusercontent.com
    folders:
      badge_poll: 30s                  # how often to ask Gmail what changed (default: 30s)
```

### Credentials

Browser integration must be on (see [KeePassXC setup](#keepassxc-setup)).
Two entries:

| Entry | URL | User name | Password |
|-------|-----|-----------|----------|
| client | `https://accounts.google.com` | the client ID | the client secret |
| token | `https://oauth2.googleapis.com` | your Gmail address | the refresh token |

Create the client entry yourself. The token entry is created by
`m9s login <account>` (below).

### Signing in

```sh
m9s login gmail-camper
```

The browser opens for Google's consent. Google warns that the app is
unverified (it is your own project): choose **Advanced**, then **Go to m9s**.
m9s checks that the signed-in address is `gmail.user` and stores the refresh
token in the token entry in KeePassXC. If it says
`signed in as X, config expects Y`, put X in `gmail.user`.

`m9s logout <account>` revokes the token at Google. Delete the token entry in
KeePassXC yourself. `m9s check` shows whether the account is signed in; if
Google has revoked access, m9s says `sign in again: m9s login <account>`.
Run it in another terminal, then press **S** on that account in m9s: the
retry reads the new token from KeePassXC, so no restart is needed.

While the Google Cloud project's OAuth consent screen is in **Testing**,
Google expires refresh tokens after 7 days, so you have to sign in again every
week. To avoid that, set it to **In production** (APIs & Services → OAuth
consent screen → Audience → Publish app). A personal app does not need
verification; Google only shows the unverified warning at sign-in.

If login says the client entry is not found, set that entry's URL to
`https://accounts.google.com`.

### Using Gmail in m9s

- Gmail **labels** are the folders. Open a label to list its conversations.
- `enter` on a conversation opens it; `tab` / `shift-tab` move between its
  messages and `enter` expands or collapses one.
- Moving through the list (`j` / `k`) previews each conversation from the
  local copy, at once and without using quota, once its content is
  downloaded. Gmail is asked for a conversation only when the cursor rests
  on it (0.4 s): that brings in a message under a label m9s does not sync,
  and content not downloaded yet (until then the preview shows the header).
- `L` opens the label picker (Gmail labels; Outlook categories on a Microsoft account).
- `/` filters the whole label as you type; `\` searches the server (Gmail
  search syntax such as `from:alice has:attachment`); `esc` returns to the
  folder.
- `a` archives the selected conversation: it takes the Inbox label off every
  message in it and keeps their other labels. `m` moves it to another label.
- New mail is checked every 30 seconds (`badge_poll`).

#### First sync

The first time an account connects, m9s copies the headers of every synced
label into the local copy, INBOX first, newest first, then the message
content. Mail appears as it arrives: the open folder fills while it runs.

A big mailbox takes hours. Gmail allows each user 6,000 quota units a minute
per Cloud project, and that cannot be raised; each call costs a fixed number
of units ([Gmail API quota](https://developers.google.com/workspace/gmail/api/reference/quota)):
a message's headers 20, its content 60, a listing 5, a send 100. m9s spends
at most 85 units a second (5,700 a minute), so per hour it copies about
15,000 headers, then about 5,000 messages' content. 50,000 messages take
about 3¼ hours for the headers and 10 more for the content. A message under
several synced labels is fetched once, headers and content. The sync leaves
part of the quota free, so opening, sending or searching mail does not wait
behind it.

- The Status row shows `syncing INBOX 1350/5400 (25%) · ~12m left` while a
  label's headers are copied, then `saving mail 1200/53000 (2%) · ~10h15m left`
  while the content is. The time left appears after 10 seconds, from the
  rate so far.
- The log (`l`) gets `[<account>] syncing INBOX: 5400 messages, 0 already stored`
  when a label starts, `[<account>] INBOX synced: 5400 messages` when it is
  done, and `[<account>] local copy up to date: 53000 messages` when the
  content is.
- When Gmail still says the quota is used up (`403 … (userRateLimitExceeded)`,
  `(rateLimitExceeded)` or `429`), for example because another app uses the
  same Cloud project for your account, m9s pauses all its requests, then tries
  again (5 tries in all) before it reports the error and reconnects.
- Searching (`/` then `enter`) and opening All Mail list 50 conversations,
  about 2,000–3,000 units: a third to a half of a minute's quota.
- Changing mail costs one call, whatever its size: moving to Trash (`d`) 20
  units a conversation or message; archiving (`a`), starring (`*`), marking
  unread (`u`) or read 10 a conversation, 5 a message. The local copy
  changes without fetching anything again, and a label change Gmail reports
  (from m9s or another device) is applied without a fetch. 100 selected
  conversations go to Trash in under 20 seconds. A bigger selection lists
  the mailbox once (5 units per 500 messages) and moves the lot 50 units per
  thousand messages: 1,000 conversations in a 50,000-message mailbox cost
  about 550–650 units instead of 20,000 (see
  [Selecting several messages](#selecting-several-messages)).
  Deleting for good in Trash costs 50 units per thousand.
- If nothing shows and the Status row is not `● connected`, the reason is on
  the bottom row and in the log. Gmail's reason is in brackets, e.g.
  `gmail: http 403 PERMISSION_DENIED (insufficientPermissions)`: sign in again
  with `m9s login <account>`. If the Gmail API is not enabled on the client's
  project, see [Setup](#setup-one-time-1).

Later starts only fetch what changed.

#### Archive and All Mail

Archived mail is not deleted, but without its Inbox label it shows only in
the other labels of it that m9s shows. **All Mail** (after Server Drafts in
the folder list) shows it anyway: the newest 50 conversations of the whole mailbox, archived ones
included, Spam and Trash left out — as All Mail on Gmail web.

- All Mail is listed live from Gmail, not kept in the local copy: it needs a
  connection and has no unread/total counts. Opening it shows the last
  listing at once; m9s lists it again when Gmail reports a change, and the
  open list updates when the new one arrives. When a listing fails, the
  bottom row says why (the log, while the account is not connected).
- To bring a conversation back to the Inbox, select it in All Mail, press
  `m` and choose **INBOX**. From All Mail a move only adds the label you
  choose; the conversation keeps every label it had.
- `u`, `*`, `a`, `d`, `enter` and `/` work in All Mail as in any label; `/`
  then `enter` searches the whole mailbox anyway.
- If you have your own label called "All Mail" and show it (`folders.include`),
  that label is shown instead, once m9s has reached Gmail.

## Microsoft 365 / Outlook.com (Graph API)

An account with `provider: microsoft` talks to Microsoft Graph instead of
IMAP/SMTP: Outlook's real folders (nested, with Outlook's counts), Outlook
categories as tags, and Outlook search on the server. It works for a personal
account (Outlook.com, Hotmail) and for a work or school account whose IT lets
you use your own app. Sign-in is OAuth with your own app registration; there
is no client secret. The refresh token lives in KeePassXC, so
`keepassxc: true` is required.

### Setup (one time)

Register m9s as an app with Microsoft. Microsoft renames these menus often;
look for the nearest match.

1. Sign in at [entra.microsoft.com](https://entra.microsoft.com) and open
   **App registrations**. If a personal account cannot create one, first make
   a free Azure account with it ([azure.microsoft.com/free](https://azure.microsoft.com/free)):
   that creates a directory to hold the app.
2. **New registration**, name `m9s`, supported account types **"Any
   organizational directory and personal Microsoft accounts"** (this cannot be
   changed later).
3. **Authentication**: add the platform **Mobile and desktop applications**
   with the redirect URI `http://localhost`, and set **Allow public client
   flows** to **Yes**. Do not add a "Web" platform: it makes Microsoft ask
   for a client secret.
4. **API permissions** → Microsoft Graph → Delegated: `Mail.ReadWrite`,
   `Mail.Send`, `MailboxSettings.Read` and `User.Read`. A personal account
   approves them itself at the first sign-in.
5. Copy the **Application (client) ID** from the app's Overview page into
   `microsoft.client_id`.

### Config

```yaml
accounts:
  - name: outlook
    provider: microsoft
    keepassxc: true                    # required for Microsoft
    microsoft:
      user: someone@outlook.com        # the address Graph reports for the account
      client_id: 00000000-0000-0000-0000-000000000000
    folders:
      badge_poll: 30s                  # how often each folder is asked what changed (default: 30s)
```

### Credentials

m9s keeps one entry, which `m9s login` creates:

| URL | User name | Password |
|-----|-----------|----------|
| `https://graph.microsoft.com` | `microsoft.user` | the refresh token |

Microsoft hands out a **new refresh token on every use** and lets an unused
one expire after 90 days, so m9s writes the newest one back to that entry:
right after the first refresh of a run, then at most once a day. These saves
run in the background. They never show KeePassXC's unlock window and never
ask for an approval.

#### Setting up KeePassXC for the automatic token update

Do this once, so the background save can write to the entry without you:

1. **Browser integration on**: KeePassXC → **Settings → Browser
   Integration → Enable browser integration** (see
   [KeePassXC setup](#keepassxc-setup)). You do not need to tick a browser.
2. **Updates without a prompt**: in the same settings page, open the
   **Advanced** tab and tick **Never ask before updating credentials**.
   Without it, KeePassXC opens an "update entry?" dialog for every save. If
   nobody answers it within a minute, the save fails and m9s tries again an
   hour later.
3. **m9s approved once**: start m9s (or run `m9s login <account>`) while
   KeePassXC is unlocked, allow the new connection, and name it `m9s`. The
   background save uses that approval and never asks for a new one. If you
   remove m9s under **Database → Database Settings → Browser Integration**,
   saves fail until you approve it again.
4. **Entry access remembered**: the first time m9s reads the token entry,
   KeePassXC may ask whether m9s may access it. Tick **Remember** and allow
   it.
5. **Exactly one matching entry**: keep a single entry with URL
   `https://graph.microsoft.com` and user name `microsoft.user`. Do not rename
   it or change its URL. With two such entries m9s cannot tell which one to
   update, and with none it creates a new one in the default group.
6. **Unlocked now and then**: a save needs the database unlocked. If
   KeePassXC locks itself (**Settings → Security → Lock databases after
   inactivity**) or is closed, m9s keeps working with the token in memory and
   tries again every hour. The next try after you unlock saves it.

To check it works, open the log (`l`) after the first sync: a working save
logs `[<account>] Microsoft sign-in saved to KeePassXC: <path>`, and a failed one logs
`Microsoft sign-in not saved to KeePassXC (trying again in an hour): <reason>`.
`<path>` is where the entry is in your database: its groups from the root,
then its title (`Root/Email/Work/graph.microsoft.com`). KeePassXC tells m9s
only the name of an entry's own group, so m9s finds the rest in the group
tree; when two groups have that name, only the name is shown, and an entry
it cannot place is shown as `https://<host> / <user>`. Reading a sign-in
again later logs `KeePassXC entry: <path>` the same way. While KeePassXC is
slow to answer, the log says which entry m9s is waiting for:

`Waiting for KeePassXC — allow m9s access to the entry for <user> on https://<host> if it asks…`
After 7 days without a save the status bar says
`Microsoft sign-in not saved for N days — unlock KeePassXC`. If nothing is
saved for 90 days, the token in KeePassXC expires and you have to run
`m9s login <account>` again.

### Signing in

```sh
m9s login outlook
```

The browser opens at Microsoft's sign-in; pick the account. m9s checks that
the signed-in address is `microsoft.user` and stores the token. If it says
`signed in as X, config expects Y`, put X in `microsoft.user`.

`m9s logout outlook` tells you where to remove m9s's access
(`account.live.com/consent/Manage` for a personal account,
`myapps.microsoft.com` for a work account); Microsoft has no call to revoke
one app's sign-in, and you delete the KeePassXC entry yourself. `m9s check`
shows whether the account is signed in. After
`sign in again: m9s login <account>`, sign in in another terminal and press
**S** on the account in m9s.

#### Your own address as the sign-in (personal accounts)

A personal Microsoft account can sign in with an address of your own domain
while its mailbox stays on Outlook.com: say the mailbox is
`example.name@outlook.com` and you want to sign in as `you@example.com`.
This is set on Microsoft's side, not in m9s:

1. Open `https://account.live.com/names/Manage` ("Manage how you sign in to
   Microsoft"; from account.microsoft.com: **Your info** → **Edit account
   info**).
2. Under **Account aliases**, choose **Add email** → **Add an existing email
   address as a Microsoft account alias**, enter `you@example.com`, and type
   the code Microsoft sends there.
3. Next to the new alias, choose **Make primary**.
4. Optionally, under **Change sign-in preferences** on the same page, turn off
   signing in with `example.name@outlook.com`.

The mailbox does not move: mail to `example.name@outlook.com` still arrives,
and which address Outlook.com sends from is its own setting (Outlook.com
**Settings** → **Mail** → **Sync email**). In m9s, `microsoft.user` is the
address Microsoft reports for the account once you sign in: after
`m9s login`, a `signed in as X, config expects Y` names it; put X in
`microsoft.user` and log in again.

### Using Outlook in m9s

- Outlook's folders are the folders, nested as in Outlook. The special ones
  are called `INBOX`, `Sent`, `Drafts`, `Trash`, `Spam` and `Archive` whatever
  your mailbox calls them in its language. A `/` inside a folder's own name
  is shown as `∕`, so `Projects∕2026` is one folder and `Projects/2026` is
  2026 inside Projects.
- Every row is one message (no conversations). `u` marks it unread, `*`
  flags it, `a` archives it to `folders.archive` if set, else Outlook's
  Archive (`no Archive folder on this account` when there is none), `m`
  moves it to another folder.
- `L` opens the category picker; a message's categories show in the reader
  and preview as `Categories: Work, Travel`. m9s does not create categories:
  make them in Outlook.
- `/` filters the whole folder as you type; `\` runs an Outlook search on the
  server (`from:bob subject:"q3 report"`); `esc` returns to the folder.
- Sent mail is filed in Sent Items by Microsoft; a server draft is deleted
  once it is sent.

## Keybindings

### Keys

These work from every pane:

| Key | Action |
|-----|--------|
| `j` / `k` | Navigate down / up in the focused pane |
| `g` / `G` | Jump to the top / bottom of the focused pane |
| `tab` | Cycle focus between panes: folders, mail list, preview, log pane (when shown) |
| `shift-tab` | Cycle focus the other way: back to the previous pane |
| `[` / `]` | Switch to previous / next account |
| `:` | Command prompt: switch to an account or folder by name; `:help` lists every shortcut |
| `/` | Filter the whole folder, in the local copy (see [`/` filter](#-filter)) |
| `\` | Search the server (see [`\` server search](#-server-search)) |
| `enter` | Open the folder under the cursor; on a message or Gmail conversation, open it full screen in the reader (`q` or `esc` closes it) |
| `L` | Labels (Gmail) or categories (Outlook) of the selected message: pick them in a list |
| `c` | Compose a new message: asks for To: first, completing from the addresses of your mail (see [New message: the To: question](#new-message-the-to-question)) |
| `r` / `R` | Reply / reply-all to the selected message; in the Folders pane `r` applies the [mail rules](#mail-rules) to the folder |
| `f` | Forward the selected message (its text; see below) |
| `d` | Delete the selected message (moves it to Deleted Items; in Deleted Items, see below) |
| `m` | Move the selected message (or conversation) to another folder |
| `space` | Select / unselect the message under the cursor for `m`, `d`, `a`, `u` and `*` (see below) |
| `A` | Select every message of the folder, or every match of the filter, loaded or not; again: select none |
| `a` | Archive the selected message (or conversation) |
| `*` | Star / unstar the selected message (or conversation) |
| `u` | Mark the selected message (or conversation) unread |
| `b` | Open the selected message in your web browser, as its sender designed it (see below) |
| `H` | Show the selected message's raw source: every header and the body as sent (see [Raw message](#raw-message)) |
| `F` | Make a rule from the selected message's sender: opens the Rules screen on it (see [Mail rules](#mail-rules)); in the reader too |
| `e` | Edit a draft (a Local Drafts entry, or a message in the Drafts folder) |
| `s` | Save the selected message's attachments (see below) |
| `o` | Open one of the selected message's attachments in its default app |
| `S` | Sync folder counts, or reconnect now if the account is disconnected; also makes the To: address list again |
| `l` | Toggle log view: `j`/`k` and `g`/`G` scroll; `/` opens the filter row on top of the log and shows only the lines with what you type (time, level and message; a capital letter matches case), `enter` keeps the filter, `esc` drops it; `q`, `esc` or `l` closes the log (`esc` clears a filter first) |
| `?` | Help: every shortcut, grouped by where it works, then this README (same as `:help`). A contents pane on the left lists the sections: `j`/`k` or a click jumps the text there, `tab` moves between the contents and the text; in the text `j`/`k` scroll, `/` searches it as you type (`n`/`N` next/previous match, `esc` clears; a capital letter matches case), `←`/`→` scroll code and tables wider than the window |
| `q` | Quit / back |

When the **Folders** pane is focused:

- `enter` — open the folder under the cursor immediately
- `n` / `e` / `d` — create, rename or delete a folder (see
  [Managing folders](#managing-folders))
- `r` — apply the account's [mail rules](#mail-rules) to the folder under the
  cursor (elsewhere `r` is Reply)
- on a **Local Drafts** entry the draft is shown in the preview pane;
  `e` opens it in your editor, `d` deletes it (its copy in the server's
  Drafts folder is moved to Deleted Items)

In **Server Drafts** (the server's Drafts folder, shown under that name next
to Local Drafts; `:drafts` still finds it), `e` opens the selected draft in your
editor.

The top bar always shows the keys that apply to the focused pane, using your
own bindings if you changed them. It has room for the most used ones; `?`
lists them all.

### Raw message

`H` on a message (in the mail list, the preview, or the reader) opens a page
with its source exactly as received: every header (Received, List-Id, DKIM,
…), a blank line, then the body as sent, base64 and quoted-printable parts
included. The title names it and its size: ` raw: VIVACOM e-Faktura (48 KB) `.
`j`/`k`, PgUp/PgDn and `g`/`G` scroll, and `←`/`→` scroll lines wider than
the window (lines are not wrapped); `q` or `esc` goes back to where you pressed
`H`. A message bigger than 1 MB (a PDF attached, say) shows its first MB, the
headers always among it, and ends with `… 4.0 MB more not shown (the whole
message is in the local copy)`. The text is shown as written (a `[` in a header stays
a `[`); bytes that are not UTF-8, as in an old 8-bit header, show as `�`.
`/` searches it as `:help` does: as you type, every match is coloured (the
`search_match` colour of the theme, yellow by default; set it with
`ui.colors: {search_match: "#ff8800"}`; with more than 1,000 matches, the
1,000 around the one you are on), the one you are on in `accent`, and a line
under the text counts them all (`/list-id  1/2`). `enter` keeps the search,
`n`/`N` go to the next/previous match, `esc` clears it (a second `esc` closes
the page); lower case matches any case, a capital letter matches case
exactly. While you type, `q` is a letter. On a message over 64 KB the search
runs once you pause typing. Select with the mouse to copy, as anywhere: handy
for writing a [mail rule](#mail-rules) from a header (`F` in the mail list or the
reader makes one from the sender at once). While the message is still loading
the bottom row says `Loading raw message…` and the page opens when it
arrives (if a dialog or the `:` `/` prompt is open by then, it does not cover
it: the bottom row says `Raw message ready: press H`); a message m9s has no content for (an offline conversation) says
`raw message not downloaded yet`. On a Gmail conversation `H` shows the
message the preview shows; in the reader, the one `tab` moved to.

### Move, archive, star, forward

- `m` opens a list of the account's folders; `enter` moves the message
  there, `esc` cancels. On Gmail a move swaps the open label for the chosen
  one (from All Mail it only adds the chosen one), and Drafts, Sent and Trash
  are not offered (`d` moves to Trash). On
  Outlook the folders are Outlook's own, nested as in Outlook.
- `a` archives. On IMAP the message moves to the account's archive folder:
  `folders.archive` from the config if set, else the folder the server marks
  `\Archive`, else one called `Archive`. Without one, m9s says so and leaves
  the message where it is. On Gmail, archive takes the message out of the
  Inbox and keeps its other labels. On Outlook it moves to `folders.archive`
  if set, else Outlook's Archive folder.
- `*` stars or unstars (`\Flagged` on IMAP, the Starred label on Gmail, the
  flag on Outlook).
- `f` opens your editor on a forward: `Fwd:` subject, nobody to send it to
  yet, and the original's From/Date/Subject/To/Cc above its text.
  **Attachments are not forwarded yet**: their names are listed in the
  draft and on the status bar.

### Managing folders

In the **Folders** pane:

- `n` opens **New folder in…**: `(top level)`, then every folder on the
  server, also those the pane does not show, the cursor on the highlighted
  one (`j`/`k` or the arrows move, `g`/`G` jump to the ends, as in the `m`
  list). On Gmail only your own labels are listed. `enter` picks where the
  new folder goes and asks for its name (the **new folder** prompt already
  holds `Finance/`); `enter` creates it on the server, `esc` goes back to
  the list, and `esc` there cancels. Type `/` between levels: `Finance/Invoices/2026` makes the
  missing levels too. On an IMAP server that separates levels with another
  character (`.`), m9s uses that one.
- `e` renames the folder under the cursor: the prompt holds its name. Its
  subfolders come along, and so does the mail m9s keeps of it. A new name
  with another parent moves the folder there (`Old` → `Archive/Old`). An
  open folder stays open under its new name.
- `d` deletes the folder under the cursor. It asks first, starting on
  **Cancel**: `Delete Projects? Its 120 messages go to Trash.` (or
  `It is empty.`), counting what m9s keeps of it. On `Delete` the folder's
  mail goes to Trash (in batches on Gmail and Outlook, one by one on IMAP),
  and then the folder is deleted. If some of the mail cannot be moved, the
  folder stays: `Deleted 119 of 120 messages; Projects kept: …`. On Gmail
  a label is not a place but a tag, so the question also says how many of
  the messages are in the Inbox too (`(8 also in Inbox)`): they go to Trash
  as well.
- A folder with subfolders is not deleted: `Finance has subfolders; delete
  them first`.
- On IMAP, deleting a folder also deletes what the server still holds in it,
  so m9s first asks the server whether it is empty. Mail m9s has not copied
  yet (a folder still being saved locally) keeps the folder: `Projects still
  holds mail on the server that m9s has not copied yet; try again in a
  while`.
- Until the server's folder list is loaded, `n`, `e` and `d` say `The folder
  list is not loaded yet; try again in a moment`.
- INBOX, the folders m9s uses as Sent, Drafts, Trash, Spam/Junk and Archive
  (marked so by the server, or found by name), the IMAP folders the server
  marks `\All` or `\Flagged`, and Gmail's Starred and All Mail cannot be
  renamed or deleted (`INBOX is a system folder`). A name already
  in use is refused (`Finance already exists`).

The bottom row shows the change while it runs (`creating Finance…`,
`deleting Projects… 40 of 120 messages`) and says how it went.

**The config follows.** With `folders.auto_detect` the Folders pane shows
the standard folders and those in `folders.include`; folders not shown are
not copied locally. So m9s keeps `config.yaml` in step with what you do
here, and the change applies at once, without a restart:

- `n` adds the new folder to the account's `folders.include` (unless it
  is shown anyway, like a new `Archive`), and the pane shows it.
- `e` renames the `folders.include` entries of the folder and its
  subfolders (their `badge_poll` and `body_cache_poll` stay), the rules'
  `move:` to them, and `folders.archive` when it names one.
- `d` removes the folder's `folders.include` entry. Rules that move to it
  are left as they are (see [Mail rules](#mail-rules)).

Only those lines change: comments, blank lines, quoting and indentation
stay as you wrote them, and the log says what changed (`[gmail] config
updated: folders.include: added Finance`). The new file is checked before
it replaces the old one: it must load, and its settings must be the old
ones with just that change (the check reads settings, not comments). Folders
that already exist on the server stay hidden until you add them with
`:config`.

When the config cannot be changed (no config file, a check that fails, or
an entry m9s does not edit, like `include: [{name: Work}]`), the folder
change still happens and the bottom row says so: `Created Finance — config
not updated (config layout not supported here); add it to folders.include
with :config to keep it shown`, `Renamed Work to Job — config not updated
(…); update folders.include and rules with :config`, `Deleted Projects —
config not updated (…); remove it from folders.include with :config`. A
new folder the config would not show anyway says `Created Finance — not
shown; add it to folders.include with :config to see it`. An entry
written with the last level only (`Invoices` for `Finance/Invoices`) is
renamed and removed too, unless another folder has the same last level;
then a renamed folder may not be shown, and the bottom row says `Renamed …
— update folders.include with :config`.

### Selecting several messages

In the mail list, `space` selects the message under the cursor (and moves
to the next one); `space` again unselects it. A click with `shift` (or
`ctrl` / `alt`) held selects or unselects the clicked message. `A` selects
every message the list would show if you scrolled to the end: every match of
the filter, or the whole folder without one — loaded or not. On the answer to
a server search (`\`) it selects the results loaded so far. `A` again, once
all of them are selected, selects none. Selected messages show `✓`.

The title counts the selection too:
`MAIL LIST: filter /invoice [50 of 412 · 412 selected]`
(`conversations` on a Gmail label).

With messages selected:

| Key | Acts on all selected messages |
|-----|-------------------------------|
| `m` | moves them to the chosen folder |
| `d` | asks once, then moves them to the trash; in the trash it asks to delete them for good, and that prompt starts on **Cancel** |
| `a` | archives them |
| `u` | marks them unread |
| `*` | stars them; if every one is starred already, removes the star |

When the selection holds messages that are not loaded (after `A` on a long
folder or filter), `a`, `u` and `*` ask first, naming the count
(`Archive 412 conversations?`); `d` always asks, and `m` names the count in
its folder picker.

On Gmail, conversation rows change as whole conversations, as with a
single `m`, `d`, `a`, `u` or `*`. After `u` and `*` the messages stay
selected, ready for the next action; after `m`, `d` and `a` they leave the
list.
`esc` clears the selection; so does opening another folder. While a filter
is on, only the selected messages it matches are acted on; changing the
filter drops the ones `A` selected beyond the loaded rows. While an action on
the selection runs, the bottom row says so (`Archiving 412 conversations…`)
and, every second, how far it got (`Archiving 120 of 412 conversations…`);
the log notes the count every 10 seconds. Another action on a selection is
refused until it is done (`Still working on the last action; try again when
it is done`); its messages stay selected. Messages that fail stay selected,
and the status bar says how many.

On Gmail and Microsoft, `d` on a selection goes in a few requests.
Microsoft moves twenty messages per `$batch`. Gmail first asks how many
messages the mailbox holds; when more conversations are selected than
listing it takes pages (one per 500 messages) plus one, it lists the mailbox
once (Spam and Trash left out) and moves every message of those
conversations to Trash, archived ones included, a thousand per request.
Fewer conversations go one by one.

Terminals keep some modifier clicks for themselves: `cmd`-click is never
passed to programs on macOS, and many terminals (kitty, Ghostty, iTerm2
with some settings) use `shift`-click for their own text selection. Where
that happens, use `space`, or try `ctrl`/`alt`-click.

### Deleting in Deleted Items

In Deleted Items, `d` asks:

- **Delete Forever** — permanently delete the selected message;
- **Delete All Forever** (red) — permanently delete *every* message in
  Deleted Items. A second prompt names how many and starts on **Cancel**, so
  a stray Enter cannot empty the folder;
- **Cancel**.

With messages selected, `d` asks once for all of them, starting on
**Cancel**. On Gmail and Microsoft they go in a few requests (Gmail: a
thousand per batch delete; Microsoft: twenty per `$batch`) after one look at
the server's Trash. Only those still there are deleted: one restored on
another device meanwhile stays selected, and the status bar counts it as
failed (`no longer in Trash`). On IMAP they are deleted one by one.

### `:` command prompt

Type an **account name** or a **folder name** of the current account and press
`enter`. Matching is case-insensitive; a folder matches by its full name
(`Archive/2024`) or its last part (`2024`), and a unique prefix is enough
(`:se` opens `Sent`). The best match is shown dimmed as you type; `tab`
accepts it. If a name is both an account and a folder, the account wins. To
reach a folder of another account, switch account first. `:help` opens a
window listing every shortcut (with your own bindings), as `?` does, with
this README below them (`j`/`k` scroll); `q` or `esc` closes it. `:config` edits the config file (see below). `:rules`
opens the Rules screen to list and edit the account's [mail rules](#mail-rules). `:q` or `:quit`
quits. `esc` cancels; so does clicking a pane, which closes the prompt
without running the command.

### `/` filter

As you type (once you pause, 150 ms), the list shows the messages of the
whole folder whose sender (name or address) or subject contains the text,
ignoring case in any script — the first 50, and more as you scroll; the title
counts them: `MAIL LIST: filter /invoice [50 of 412]`. On Gmail a
conversation shows when any of its messages matches. The text is searched in
the local copy, so it works offline; on an IMAP account whose first copy is
still running, very old mail joins once that finishes. Until the folder's
answer to what you typed arrives, the rows already loaded are narrowed to it,
so nothing that does not match is shown or acted on.

`enter` keeps the filter and moves to the mail list; the server is not asked
(that is `\`). `esc` — in the prompt, or later in the mail list — clears the
filter. Clicking a pane closes the prompt and keeps the filter, as `enter`
does, with focus where you clicked. It is dropped when you open another
folder or account. Gmail's All
Mail, which is listed live rather than kept locally, filters only the
conversations it shows.

### `\` server search

`\` opens the search bar at the bottom (`\linkedin`); `enter` sends the text
to the server: Gmail search syntax on Gmail (`from:alice has:attachment`),
Outlook search on Microsoft (`from:bob subject:"q3 report"`), a text search on
IMAP. Unlike the filter it also finds words in the message bodies.

The title has the filter's layout, with the kind of search and its count:

| Title | Means |
|-------|-------|
| `MAIL LIST: Gmail search \linkedin [searching… ~20–30 s]` | the first 50 are on their way |
| `MAIL LIST: Gmail search \linkedin [50 of ~1,240]` | 50 loaded; Gmail estimates about 1,240 |
| `MAIL LIST: IMAP search \linkedin [50 of 87]` | the IMAP server counts exactly |
| `MAIL LIST: Outlook search \linkedin [50 of 50+]` | Outlook has more but does not say how many |
| `… [50 of ~1,240 · loading more… ~20–30 s]` | the next 50 are on their way |

The bottom row says the same until the results are there (`searching Gmail
for "linkedin"… (about 20–30 s)`). A Gmail page takes that long because Gmail reads each
conversation it finds — about 2,000–3,000 of your quota units a page, at 85 a
second; IMAP and Outlook answer in a moment. Reaching the last row loads the
next 50. `/` then narrows the results loaded. `esc` returns to the folder
(and cancels a search still on its way). An account that cannot search says
`server search: not available for this account`.

### Mail list order

The mail list always shows the newest message on top, by date.

### Reading a message in the browser

In the mail list or the preview, `b` opens the selected message in your
default browser: HTML mail with its layout and pictures, plain-text mail as a
simple page. Attached pictures are shown under the message; other attachments
are listed by name.

Like Outlook, the page starts with everything from the internet switched off.
A bar on top says so and has one button, **Load pictures and enable links**:

| | Before the button | After the button |
|---|---|---|
| Pictures the mail carries itself | shown | shown |
| Pictures, style sheets, fonts, media on the sender's server | not fetched | fetched |
| Links | do nothing | open in a new tab |
| Scripts, forms, automatic redirects in the mail | never | never |

What staying off protects you from:

- **Being tracked.** A remote picture (often an invisible 1×1 "pixel") tells
  the sender that you opened the mail, when, how often, from which IP address
  (roughly where you are) and with which browser. For a spammer it also
  proves the address is read by a human.
- **Requests made in your name.** A mail can point a "picture" at any
  address, including devices on your own network (a router, an intranet
  page); the browser would call it just by showing the mail.
- **Content that changes after delivery.** What a remote picture shows is
  decided when you look, not when the mail was sent or scanned.
- **Attacks on the browser.** Nothing the sender controls is downloaded and
  decoded just because you looked at the mail.
- **A slip of the finger.** A phishing link cannot be followed by accident;
  you first have to decide that you trust this mail.

What it does not do: judge the mail for you. Once you press the button the
sender learns you opened it, and a link leads wherever it leads — look at the
address before you click.

The page is a temporary file in a private folder and is deleted when m9s
quits. Only PNG, JPEG, GIF, WebP, AVIF and BMP pictures are shown; anything
else (SVG and HTML attachments included) is listed by name.

Four buttons at the top right set the page's colours:

| Button | Colours |
|--------|---------|
| **Light** | the light theme (`ui.browser.light_theme`, see [Themes](#themes)) |
| **Dark** | the dark theme (`ui.browser.dark_theme`) |
| **System** (default) | Light or Dark as your computer is set, switching when it does |
| **Original** | the page without a theme, and HTML mail in its sender's own colours |

In Light, Dark and System the whole page takes the theme's colours,
HTML mail included: one background and text colour for the mail, links in
the theme's accent, borders in its border colour. Pictures are left as they
are. Mail designed with coloured buttons or banners loses that look, and a
picture with dark text on a see-through background can be hard to read on a
dark page; **Original** shows the mail as its sender made it. The choice is
remembered for the next `b` in Chrome and Safari. Firefox keeps nothing for
local files, so there it starts at System.

**Email headers**, next to **Load pictures and enable links** (in a bar of
its own on plain-text mail, and still there after the pictures are loaded),
opens a panel under From/To/Date and closes it again. On top it sums up what
is worth checking:

| Row | From |
|-----|------|
| Size | the whole message as received |
| Message-ID, Return-Path, Reply-To | those header fields |
| Sent with | `X-Mailer` or `User-Agent` |
| Checks | SPF, DKIM (with the signing domain) and DMARC, as the receiving server reported them in `Authentication-Results` |
| Route | the servers the mail passed, oldest first, from the `Received` fields |
| Parts | the MIME parts, with their type, file name and size |

Below that come all header fields, exactly as received and in order (like
Gmail's "Show original"). It is the sender's text, shown as text only. A
message whose content is not downloaded yet has no headers to show.

### Attachments

A `📎` in the mail list marks a message (or conversation) with files. It shows
as soon as the list loads and is corrected once the message's body is
downloaded; pictures that an HTML mail only shows inside itself don't count.

- `s` saves. With several files a picker lists them with their sizes, plus
  **All files**. They go to `ui.attachment_dir` if set; otherwise m9s asks for
  a folder, starting from the one you used last (or `~/Downloads`). A missing
  folder is created, and an existing file is never replaced: a second
  `report.pdf` is saved as `report (1).pdf`.
- `o` opens one file in its default app (Preview for a PDF, and so on). Files
  that can run programs (`.app`, `.command`, `.sh`, `.pkg`, `.dmg`, `.exe`, …)
  are not opened; save them with `s` instead. Opened files are removed when
  m9s quits.
- On a conversation row, `s` and `o` offer the files of every message in it;
  in the reader, those of the message you are on.
- Names come from the sender, so m9s keeps only the file name itself: no
  folders, no hidden or invisible characters, no leading dot.

### New message: the To: question

`c` first asks for the recipients in a box near the top of the screen,
in the main view and in the reader. Under it, up to 8 known addresses
match what you type after the last comma:

- `↓` / `↑` (or `ctrl-n` / `ctrl-p`) highlight a match; nothing is
  highlighted until you move, and `↑` past the first row goes back to what
  you typed;
- `tab` puts the highlighted match (or the first) in place of what you
  typed and adds `, ` for another recipient;
- `enter` takes the highlighted match if there is one, otherwise exactly
  what you typed (an address that is not in the list), and opens the
  editor with To: filled in. Nothing typed opens it with an empty To:, as
  before;
- `esc` cancels: no editor, no draft.

Matches are addresses whose email or name (or a word of the name) starts
with the text, then those that only contain it; within each, the most
recently seen first. With nothing typed, the most recent addresses are
shown. An address already entered before the last comma is not offered
again. A name with a comma is quoted (`"Doe, Carl" <carl@z.io>`), so it
stays one recipient.

The list is one for all accounts, and each address is in it once,
whatever its capitals (`Bob@X.io` and `bob@x.io` are one entry, with the
newest name seen). It holds the senders of the mail you received and the
To and Cc of the mail you sent — mail whose From is one of your accounts'
own addresses (`gmail.user`, `microsoft.user`, else `smtp.user`); your own
addresses are left out. It is kept in the local copy (`index.db`, table
`contacts`) and read into memory, so typing never waits for the disk or a
server. It only knows mail m9s has copied locally.

The list is made again from all the local mail when you press `S`, and is
filled the first time m9s starts with it. After that it only grows: every
new message a sync stores adds its addresses.

### Custom keybindings

Create `~/.config/m9s/keybindings.yaml`:

```yaml
compose: c
reply: r
reply_all: R
forward: f
delete: d
open_browser: b
mark_unread: u
star: "*"
sync: S
archive: a
search_local: /     # filter the whole folder (local copy)
search_server: "\\" # search the server
save_attachments: s
open_attachment: o
move: m
labels: L          # label / category picker
edit: e
command_bar: ":"
mark: " "          # select / unselect for m, d, a, u and *
select_all: A      # select every match of the filter (or the whole folder); again: none
new_folder: n      # create a folder (Folders pane)
switch_account_next: "]"
switch_account_prev: "["
back: q
log: l
help: "?"
```

Each value is a single character. Leave blank to keep the default.
`j`/`k`, `g`/`G`, `tab`, `shift-tab` and `enter` are fixed and cannot be rebound here. An
unknown action name is skipped, and a key given to two actions stays with the
one named later in alphabetical order; both are noted in the log (`l`).

## Mail rules

Rules sort mail by regular expressions on its headers or text: matching
mail is moved to a folder, or to Trash. Each account has its own, in the
config: write them on the Rules screen (`:rules`, below) or in the file
(`:config`):

```yaml
accounts:
  - name: gmail
    rules:
      - name: newsletters
        when:
          - headers: [From, List-Id]       # any of these headers may match
            regex: '(?i)substack\.com|@news\.'
        move: Newsletters
      - name: invoices
        when:
          - headers: [Subject]
            regex: '(?i)invoice|receipt'
          - body: '(?i)amount due'         # every condition must match
        move: Finance/Invoices
      - name: junk
        when:
          - any: '(?i)casino|crypto giveaway'   # any header or the text
        delete: true                       # to Trash, never for good
```

- A rule has a `name`, one or more `when` conditions (all must match) and
  either `move: <folder>` or `delete: true`. For "or", put `a|b` in one
  regex. The folder may be one the Folders pane hides (left out of
  `folders.include`): rules move there on every provider, Gmail included.
- A condition is one of: `headers: [...]` with `regex:` (the regex matches
  the value of any of those headers), `regex:` alone (any header), `body:`
  (the message text, as the preview shows it; attachments are not searched)
  or `any:` (any header or the text). Header names ignore case; values are
  decoded, folded lines joined, addresses written `Name <email>`.
- Regexes are Go's: see the [Go regexp syntax](https://pkg.go.dev/regexp/syntax)
  (the same as [RE2](https://github.com/google/re2/wiki/Syntax): no
  lookahead, no backreferences). They match case unless they start with
  `(?i)`, and match anywhere in the value unless anchored with `^` and `$`.
  Escape a literal dot as `\.`, and write regexes in single quotes so YAML
  keeps the backslashes.
- Don't leave an empty side on `|`: `'(?i)invoices\.example\.com|'` means
  "invoices.example.com or nothing", and nothing matches every message, so
  the rule takes all mail that reaches it. The config check does not catch
  this, because the regex is valid. The same goes for `a||b`, `(|a)` and a
  regex that is only `.*`. To try a regex before using it, run it on
  [regex101.com](https://regex101.com) with the Golang flavour selected.
- Rules are tried top to bottom; the first that matches wins, so a message
  is handled once.
- On Gmail a rule acts on the whole conversation: one matching message moves
  the conversation (or sends it to Trash), its other messages too. So a
  reply someone sends into one of your conversations, with words a
  `delete: true` rule matches, sends the whole conversation to Trash (where
  Gmail keeps it for 30 days).
- Mistakes are found when the config loads (at start, by `m9s check` and
  when `:config` saves): a bad regex, a rule without a condition, with both
  or neither of `move` and `delete`, a name used twice, or a misspelt key.
  m9s says which account and rule. The Rules screen checks the same before
  it saves.

**The Rules screen.** `:rules` opens a screen to write rules without
editing YAML. The account's rules are listed on the left, in order, where
the Folders pane is; the rule under the cursor is shown on the right with a
live test of what it matches:

```text
┌ Rules · gmail ─────┐┌ newsletters ─────────────────────────────────┐
│ newsletters        ││ Name       newsletters                       │
│ invoices           ││ ── when (all must match) ──                  │
│ junk               ││ 1 Match    Headers ▾                         │
│                    ││   Headers  From, List-Id ▾                   │
│                    ││   Regex    (?i)substack\.com|@news\.         │
│                    ││   + add condition                            │
│                    ││ ── then ──                                   │
│                    ││ Action     Move ▾                            │
│                    ││ Folder     Newsletters ▾                     │
│                    ││ [ Save ]  [ Cancel ]  [ Test ]               │
│                    ││ ── test on INBOX: 37 of 4,812 match ──       │
│                    ││   Weekly digest  news@substack.com           │
│                    ││   … 3 taken by an earlier rule (invoices)    │
└────────────────────┘└──────────────────────────────────────────────┘
```

- On the list: `j`/`k` move, `n` makes a new rule, `e` or `enter` edits
  the one under the cursor, `d` deletes it (after `Delete rule junk?`),
  `J`/`K` move it down/up (order decides which rule wins), `tab` or `l`
  goes to the right side to scroll the test (`h`, `tab` or `esc` come back), `[`/`]` show another account's
  rules (the account open on the main screen stays), `t` tests the rule,
  `?` opens help (`q` there comes back here), `q` or `esc` goes back
  to where you came from as it was. A rule switched off because its folder is
  missing is drawn red, and its right side says
  `no folder "Newsletters" on gmail (did you mean "newsletters"?)`.
- Editing: `j`/`k` move between rows; `enter` changes the row; `?` opens
  help and `q` there brings the edit back as it was. On **Name**
  and **Regex** you type (`enter` or `tab` ends, `esc` puts the old text
  back, `ctrl-u` clears). The rows marked `▾` open a list: **Match** is
  `Headers`, `Any header`, `Body` or `Anything` (any header or the text);
  **Headers** is a checklist (`space` ticks, `enter` applies) of From, To,
  Cc, Reply-To, Sender, Subject, List-Id, Delivered-To and Return-Path, and
  `Other…` asks for any header name; **Action** is `Move` or `Trash`;
  **Folder** lists every folder of the account (those the Folders pane
  hides too, never Gmail's All Mail) with `/` between levels, and a `move:`
  naming no folder is listed first as `(missing)`. `+ add condition` adds
  one; `d` on a condition's Match row removes it (not the last). A regex
  that does not compile shows why next to it.
- **Save** writes the rule to the config file and sorts new Inbox mail by it
  from then on: `Saved rule junk — r on a folder applies it` (a new rule does
  not sweep what is already there; `r` does). The log says
  `[gmail] config updated: rule junk added` (or `changed`, `deleted`,
  `moved up`). Only that rule's lines are rewritten, in the form shown in
  the example above; every other line of the file, comments too, stays as
  it is, and a comment written inside the saved rule is lost. A rule that
  fails the config check is not saved: the bottom row and the top of the
  right side say why, as `m9s check` would. Rules written in YAML's flow
  style (`rules: [...]`) or with anchors are refused
  (`config not updated: config layout not supported here`); edit those with
  `:config`. Save without a change writes nothing. If the config file was
  edited outside m9s after it started, nothing is written either
  (`config not updated: the config file changed since m9s loaded it:
  restart m9s or edit it with :config`), so a change never lands on another
  rule. **Cancel** or `esc` leaves the edit; with changes it asks
  `Discard changes to junk?` (`Discard this new rule?` for a new one), and so
  do `q` and `[`/`]`.
- The test runs only when you ask: `t` (not while typing) or **[ Test ]**.
  Until then the row says `test on INBOX: press t to test`. It runs the
  rule, in its place among the others, on the Inbox m9s keeps (while
  editing, `enter` on the test row picks another folder and tests on it):
  `test on INBOX: 37 of 4,812 match`, then the first
  matching messages, then how many a rule above takes first
  (`… 3 taken by an earlier rule (invoices)`), how many are already in the
  rule's folder, and how many it could not check because their content is
  not downloaded yet. It counts what the rule matches, also mail `r` would
  leave alone, so a regex that takes too much shows at once. Without the
  local copy of the mail the row says `Test needs the local copy of the
  mail`. Changing the rule keeps the last result, marked
  `(rule changed — press t)`; another rule in the list shows none.
- **A rule from a message.** `F` in the mail list, the preview or the reader
  opens the Rules screen on a new rule for the message's sender: named after
  the sender's domain (`substack.com`, or `substack.com 2` when a rule has
  that name), with one condition, Headers `From` and a regex matching
  exactly that address, its special characters escaped
  (`(?i)(^|[<\s,])news@substack\.com($|[>\s,])`, so not
  `renews@substack.com`), and Action
  Move with the cursor on **Folder**: pick it, then Save. When a rule
  already takes the message the top says
  `rule newsletters already takes this message`. A message without a sender
  address says `No sender address to make a rule from`. `q` goes back to
  where you pressed `F`, the reader too.

**New mail.** While m9s runs, mail arriving in the Inbox is sorted as soon
as the local copy has it, so a matched message may show in the Inbox for a
moment. Mail that came while m9s was closed is sorted when it starts. Rules
never sort what was in the Inbox before they first looked, nor mail they have
seen already: a message you move back to the Inbox stays there. A message
is recognised by its Message-ID, so a new message that reuses the Message-ID
of one the rules already checked is not sorted either (`r` sorts it). On
Gmail, a conversation holding a message m9s could not download waits
instead of being sorted, since that message might match a rule above. Accounts
without rules are watched too, so adding a rule later does not sweep old
mail; `r` does that. A rule on From, To, Cc, Subject, Date, Message-ID or
In-Reply-To decides from what m9s stores of every message; one on another
header, on any header or on the text needs the message itself, which m9s
then downloads at once. While it acts the bottom row says `rules: moving
3…`, then `Rules: 3 moved, 1 to Trash`; the log has a line per message (on
Gmail, per conversation, and the counts are conversations too):
`[gmail] rule newsletters: moved "Weekly digest" from news@x.io to
Newsletters`.

**A whole folder.** `r` on a folder in the Folders pane checks every
message m9s keeps of it and shows what it would do, starting on
**Cancel**:

```text
Apply rules to INBOX (4,812 messages)?
  newsletters → Newsletters  312
  junk → Trash  17
  1,200 not checked: content not downloaded yet
```

It uses only the messages already downloaded; those a rule would need the
content of are counted on the last line. A rule that moves to the folder
itself is skipped there. `Apply` runs it like a bulk delete, with progress on
the bottom row. Gmail's All Mail is not kept locally: `Rules can't run on
All Mail`.

**Missing folders.** A rule whose folder does not exist on the account is
switched off: `rule newsletters off: no folder Newsletters on gmail`. Folder
names must match exactly, case included; when a folder differs only in case
(or is the one folder with that last part), m9s names it:
`… on gmail (did you mean newsletters?)`. `r` on a folder says the same
instead of `No rule matches`:
`rule newsletters matches 11 messages, but there is no folder "Newsletters"
(did you mean "newsletters"?)`, and when other rules act its dialog has a
line `newsletters → no folder "Newsletters"  11 not moved`. Each is logged.
The rule still holds its place, so mail it would take waits rather than
going to a rule below it; once the folder exists (`n` in the Folders pane)
it is sorted. Renaming a folder in m9s (`e`) changes the `move:` of the rules
that move to it, or to its subfolders, in the config and at once. Deleting
one (`d`) leaves them and says `rules newsletters still move to Newsletters
— update them with :config`; this takes the place of the `Deleted…` text
on the bottom row, and the log has both.

Rules run only in m9s, not on the server: the regexes are beyond what
Gmail's filters, Outlook's rules or IMAP servers offer.

## CLI Commands

| Command | What it does |
|---------|--------------|
| `m9s` | Start the TUI |
| `m9s check [-a <account>]` | Test every account's connection (or one) |
| `m9s login <account>` | Store a password in the Keychain, or sign a Gmail / Microsoft account in |
| `m9s logout <account>` | Remove the Keychain passwords, or sign a Gmail / Microsoft account out |
| `m9s send -a <account> --to … --subject …` | Send a test email |
| `m9s dump` | Make the running m9s write a debug dump, for when it stops answering keys |
| `m9s completion <shell>` | Print a shell completion script (`bash`, `zsh`, `fish`, `powershell`) |
| `m9s --version` | Print the version |

Every command takes `-c <path>` / `--config <path>` for another config file,
and `-h` for its help.

### `m9s check`

Tests every enabled account: IMAP and SMTP, or the Gmail / Microsoft
sign-in:

```console
$ m9s check
[personal] IMAP: ✓ connected, 8 folders (password: keepassxc)
[personal] SMTP: ✓ auth OK (password: keepassxc)
[work] IMAP: ✗ no password
    keepassxc: KeePassXC is not running
    password_cmd: password_cmd failed: exit status 1
[work] SMTP: ✓ auth OK (password: plain text)
[gmail-camper] gmail: ✓ signed in as someone@gmail.com (secrets: client keepassxc, token keepassxc)
[outlook] microsoft: ✓ signed in as someone@outlook.com (token: keepassxc)
```

It looks passwords up exactly as m9s does at startup, printing a KeePassXC
wait on stderr instead of the window (Ctrl-C to give up). `-a <account>`
checks one account. For Gmail and Microsoft it can also say
`✗ not signed in` (with what is missing),
`✗ sign in again (run: m9s login <account>)`, or
`✗ signed in as X, config expects Y`.

### `m9s login` / `m9s logout`

What they do depends on the account's provider:

| Provider | `m9s login <account>` | `m9s logout <account>` |
|----------|-----------------------|------------------------|
| IMAP/SMTP | asks for the password, verifies it, stores it in the Keychain (`--imap`, `--smtp`, `--no-verify`) | removes the Keychain entries |
| Gmail | signs in with Google in the browser, stores the refresh token in KeePassXC | revokes the token at Google |
| Microsoft | signs in with Microsoft in the browser, stores the refresh token in KeePassXC | says where to remove m9s's access |

Details: IMAP [Signing in](#signing-in), Gmail [Signing in](#signing-in-1),
Microsoft [Signing in](#signing-in-2).

### `m9s send`

Sends a test email from the command line (useful for verifying a new
account). It goes out over SMTP, or through the Gmail / Microsoft Graph API
for those accounts:

```sh
m9s send --account gmail --to recipient@example.com --subject "Test" --body "Hello"
```

`--account` / `-a` defaults to the first account; `--to` and `--subject` are
required.

### `m9s dump`

When m9s stops answering keys, run `m9s dump` in another terminal. The running
m9s writes a debug dump and keeps running; `dump` prints the file's path:

```text
$ m9s dump
/Users/you/.local/state/m9s/m9s-dump-20261130-091500.txt
```

The file (next to the log, private to you) starts with what the screen holds,
then has the stack of every goroutine, as a crash would print them:

```text
== screen ==
front page:    main
dialogs:       none
focus:         mail list
prompt:        closed
filter:        "bob"
…
== goroutines ==
goroutine 1 [select]: …
```

If the screen does not answer within 2 seconds, the dump says so (`the UI
goroutine did not answer within 2s: it is blocked`), and the stacks show
where. The log (`l`) gets a line `debug dump written to …`.
`kill -USR1 <pid>` does the same as `m9s dump`. `dump` signals only the m9s that holds
the lock (`m9s.lock`), never a process that reused an old pid. An m9s older
than v1.8.1 has no dump and is ended by the signal. macOS and Linux only.

## Local Draft Storage

After you close the editor, m9s asks:

- **Send** — send it now. Until it is sent it waits in Local Drafts, so a
  send that fails leaves it there; it is not marked Local Draft, so like a
  Server Draft it is uploaded at the next sync;
- **Server Draft** — keep it, and upload it to Server Drafts straight away;
- **Local Draft** — keep it only on this machine; it is never uploaded;
- **Discard** (or `esc`) — keep nothing. An edited draft stays as it was
  before, and its copy on the server is not touched.

Nothing is saved before you choose. A new message, reply or forward closed
without writing it (`:q!`, or an editor that writes back exactly the same
bytes) keeps nothing and is not asked about: the bottom row says
`Not changed — nothing kept`. Vim's `:wq` may add a final newline, which
counts as a change, so use `:q!`. A draft you edit with `e` is still asked
about when unchanged, so it can be sent as it is. A message whose body is
left empty is not kept and nothing is asked (a draft emptied with `e` stays
as it was).

After **Server Draft** or **Local Draft** m9s then syncs by itself, as if you had pressed `S`: a Server
Draft is uploaded first, then all folder counts and the open folder's list are
refreshed. If the account is disconnected, the Server Draft is uploaded as
soon as it reconnects.

Either kind of draft is stored locally as an `.eml` file under:

```text
~/.local/share/m9s/drafts/<account-name>/
```

It appears in the **Local Drafts** node at the bottom of the folder tree.
Editing a draft (`e`) asks the same question again, so a Local Draft can
become a Server Draft and the other way round.

- **Editing** (`e`) replaces the draft: the new version is uploaded and the
  old server copy is removed (not moved to Deleted Items — it was replaced,
  not deleted). Editing a message in the server Drafts folder that came from
  one of your local drafts edits that local draft, so there are never two.
- **Sending** a draft removes it locally; its old server copy was already
  replaced when you last edited it.
- **Deleting** (`d` on a Local Drafts entry) removes it locally and moves the
  server copy to Deleted Items, so it can be recovered.

## Open issues

Known problems in folder management and mail rules, not fixed yet.

Folders:

- On Gmail, a message deleted elsewhere (still in m9s's local copy) can
  block a folder delete: the folder is kept with `not found`.
- On Outlook, renaming a folder into another parent can stop half-way: the
  folder is moved but keeps its old name, and m9s does not say it moved.
- On Gmail, renaming into a parent that does not exist yet does not create
  the parent label.
- On Gmail, `work` and `Work` are the same label, but creating one when the
  other exists shows Gmail's raw error instead of `already exists`.
- Folder errors are written to the log twice.
- After a rename, a row under the old name can show for a moment, until the
  next local sync pass.
- On Gmail, sending a folder's mail to Trash drops the whole conversation
  from m9s's All Mail cache, not just the one message (cache only; the
  server is right).
- In the code, the folder delete has its own progress loop instead of
  sharing the bulk-delete one.
- `folders: ~` or `include: ~` in the config: m9s cannot add an entry
  there, and the bottom row shows a raw YAML error instead of `config layout
  not supported here`.
- A folder change that ends while `:config` is open is lost when the editor
  saves.
- Two folder changes at once, one failing: the other one's new folder may
  not show until m9s restarts (its config entry is written).
- On IMAP, a rename that succeeds on the server but fails to move the local
  copy puts the config settings back as if it had failed.
- A new folder that `folders.exclude` hides is still added to
  `folders.include`.
- The config is replaced without `fsync`: a power cut right after a change
  could leave it empty on some filesystems (`:config` does the same).
- A multi-line value of a key m9s does not know, under the last
  `folders.include` entry, could lose its last line when m9s adds an entry.

Mail rules:

- A spammer who knows the Message-ID of their own message can resend it
  with the same Message-ID after a rule trashed it, and it stays in the
  Inbox (see **New mail** under [Mail rules](#mail-rules)). Closing this
  would mean mail you rescue from a rule and move back to the Inbox gets
  sorted again; not decided yet.
- On IMAP, a message body downloaded for a rule is not stored, so a message
  that waits is downloaded again on every run.
- The list of messages the rules have seen is never trimmed, and each run
  reads all Inbox mail since the rules started.
- `move: INBOX` is accepted by the config check and fails on every run.
- The `r` preview does not mention matches held by a switched-off rule.
- A preview that is out of date (an automatic run moved some mail first)
  can count and log moves that did not happen.
- `:rules` hides a folder or account named `rules` from the `:` jump.
- After an IMAP server renumbers the Inbox (UIDVALIDITY reset), a few
  messages may go unsorted until `r`.
- Errors saving the seen list are dropped silently.

Rules screen:

- Saving into an account whose `rules:` is written `~` or `null`, or that
  takes keys through a YAML merge key (`<<:`), is refused with a parse or
  `config check failed` message rather than
  `config layout not supported here`. Nothing is written.
- Testing a new rule (`n`) before typing a regex shows every message
  matching (an empty regex matches everything).
- With one account, `[`/`]` while editing still asks to discard the edit,
  though there is no other account to show.
- The editor's `j`, `k`, `d` and the Rules screen's `t` are fixed keys:
  rebinding them in `keys.yaml` does not change them there, while help shows
  the rebound key; an action rebound to `t` takes it on the rules list.
- A mouse click on the rules list while editing moves its cursor; `esc` and
  Cancel then do nothing until the editor has focus again.
- In the folder picker, a `move:` written with the server's separator
  (`Finance.Invoices`) does not put the cursor on that folder.
- `rule … already takes this message` is drawn in the error colour though it
  is only a note.
- After a test that showed `—` (a bad regex), a change can still add
  `(rule changed — press t)` to that row.
- The bottom-row notices after renaming or deleting a folder still say to
  update rules with `:config`; `:rules` does it too.

Tests:

- The Outlook bulk-trash test races the background poll; it passes under
  load, but the race in the test is still there.

## Roadmap

New providers:

- **MS Teams** (`provider: teams`): channels and chats as folders, messages
  in the mail list, replies from the editor.
- **Telegram** (`provider: telegram`): chats as folders, messages in the mail
  list, replies from the editor.
- **Signal** (`provider: signal`): the same for Signal conversations.

Not implemented yet:

- Forward does not carry attachments, and compose cannot attach files.
- `J`/`K` (scroll the preview) and `h` (focus left) are in the keymap but do
  nothing yet.

## License

m9s is licensed under the [Apache License 2.0](LICENSE).
