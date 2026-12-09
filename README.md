# cc-settings

A terminal UI for editing [Claude Code](https://code.claude.com/docs) settings files, with a status line builder that previews against the data Claude Code really sends.

Built with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea), [Bubbles v2](https://github.com/charmbracelet/bubbles) and [Lip Gloss v2](https://github.com/charmbracelet/lipgloss).

## Install

```sh
go run github.com/jorden-parker/cc-settings@latest install
```

This builds the program and copies it into a personal bin folder that is already on your `PATH`, so `cc-settings` works from any terminal straight away. It looks for `~/.local/bin`, `~/bin`, `~/.bin`, your Go bin folder and `/usr/local/bin`, in that order, and never writes into folders that belong to other tools, such as Homebrew's.

If none of those is on your `PATH`, it installs to `~/.local/bin` and adds that folder to `PATH` for the shells you use: a `conf.d/cc-settings.fish` file for fish, and one `export PATH` line in `.zshrc` and in your bash profile. It prints every file it changes.

From a checkout, `go run . install` does the same. `--dir <folder>` chooses the folder yourself. Run the same command again to upgrade.

## Use

```sh
cc-settings                    # edit settings for the current directory's project
cc-settings --project ~/code/app
cc-settings update             # refresh the list of known settings from the official docs
cc-settings install            # copy this binary into a folder on your PATH
```

### What it edits

| Scope | File | Notes |
| :- | :- | :- |
| User | `~/.claude/settings.json` | honours `CLAUDE_CONFIG_DIR` |
| Project | `.claude/settings.json` in the project directory | |
| Local | `.claude/settings.local.json` | at the git repository root, where Claude Code keeps it |
| Managed | the system `managed-settings.json` | shown read-only; server and MDM policies are not visible |

Keys that live in `~/.claude.json` (the "Global config" section) are shown read-only, because Claude Code writes that file itself. Change them with `/config` inside Claude Code.

### Sections

Settings are grouped under the same topics as the official [settings reference](https://code.claude.com/docs/en/settings-reference): Model and responses, Permission settings, Sandbox settings, Memory and context, and so on. Three more sections follow them:

- **Environment variables**: the `env` block, with every documented variable listed and searchable.
- **Unrecognized keys**: top-level keys in the file that the catalog does not know. They are never dropped, and you can edit them as JSON.
- **Status line builder**: see below.

Each setting opens in an editor that fits its type: a picker for Booleans and enumerations, a text field for strings and numbers, a list editor for string lists, and a JSON editor for objects. `e` opens any setting as raw JSON, and `ctrl+e` inside the JSON editor hands it to `$EDITOR`.

A key that Claude Code only reads from certain files (for example, a managed-only key) cannot be set in a file where it would be ignored; the editor says why.

### Keys

| Key | Action |
| :- | :- |
| `1` `2` `3` `4` | switch scope: User, Project, Local, Managed |
| `tab`, `enter`, `esc` | move between the section list and the settings |
| `enter` | edit the selected setting |
| `e` | edit it as raw JSON |
| `x` | unset it in the active scope |
| `u` | revert the unsaved change on it |
| `/` | search every setting and environment variable |
| `ctrl+s` | save |
| `r` | reload from disk |
| `U` | refresh the settings catalog |
| `b` | open the status line builder |
| `?` | help |
| `q` | quit; asks first when changes are unsaved |

### How saving works

- Nothing is written until you press `ctrl+s`.
- Only the keys you changed are touched. Key order, unknown keys, number spelling and the file's trailing newline are preserved.
- On save the file is read again and your changes are applied on top, so edits Claude Code made in the meantime survive. If the file became invalid JSON, the save is refused.
- Writes are atomic, keep the file's permissions, and follow symlinks instead of replacing them.

## Status line builder

Press `b`. Compose one or more lines from segments, choose a style and colour for each, and watch the preview.

The status line is rendered by this same binary: installing sets `statusLine.command` to `cc-settings statusline`, which reads the JSON Claude Code sends on stdin and prints the line. The preview and the real status line share one code path.

### Where the preview data comes from

The builder says which source it is using:

1. **Live data**: the last payload Claude Code sent to `cc-settings statusline`. It is saved to `~/.cache/cc-settings/last-payload.json` on each run, and the preview refreshes every two seconds, so it follows a running session.
2. **Partial data**: before the status line has ever run, the builder rebuilds what it can from your newest session transcript: model, directory, session and token counts. Cost, rate limits and percentages are not in a transcript, so those segments stay hidden instead of showing invented numbers.
3. **Example values**: only when neither exists, and labelled as not your data.

Segments follow the documented payload, including its gaps. A segment whose data is absent or `null` renders nothing, exactly as it will in Claude Code. For example, the 5-hour limit appears only for claude.ai subscribers after the first response, and the context percentage is `null` at the start of a session. Segments without data right now are dimmed in the layout.

Two details worth knowing:

- `context_window.used_percentage` is the share of the auto-compact window, not of the model's full context window. The Context segment offers both, as "percent used" and "percent of the model's full window".
- The Git segment is not part of Claude Code's data; it runs `git status` in the session's directory.

Lines are fitted to the width Claude Code reports in `COLUMNS` by dropping trailing segments, so nothing is cut off mid-value.

### Builder keys

| Key | Action |
| :- | :- |
| `←` `→`, `↑` `↓` | select a segment, select a line |
| `a`, `d` | add a segment after the selection, delete the selection |
| `shift+←` `shift+→` | move the segment |
| `n` | add a line |
| `s`, `c`, `B`, `p` | cycle style, cycle colour, toggle bold, edit prefix |
| `S` | cycle the separator |
| `D` | switch the preview data source |
| `+` `-`, `R` | padding, refresh interval |
| `i` | stage the install in the active scope; `ctrl+s` saves it |

The layout is stored in `~/.config/cc-settings/statusline.json` (`XDG_CONFIG_HOME` is honoured).

## Keeping the settings list current

The binary ships a catalog of every documented setting and environment variable: key, section, type, allowed values, default and the files it may go in. It is built from the official [settings reference](https://code.claude.com/docs/en/settings-reference) and [environment variables](https://code.claude.com/docs/en/env-vars) pages, supplemented by the [SchemaStore schema](https://json.schemastore.org/claude-code-settings.json) for keys the docs do not list.

`cc-settings update`, or `U` inside the editor, downloads those three sources again, reports keys that were added or removed, and stores the result with full descriptions and examples in `~/.cache/cc-settings/catalog.json`. The newer of the built-in and the downloaded catalog is used. Nothing is fetched unless you ask.

## Development

```sh
go test ./...
go vet ./...
```

To regenerate the catalog that ships inside the binary:

```sh
go run . update --embedded-output internal/catalog/embedded.json
```

Layout:

| Package | Purpose |
| :- | :- |
| `internal/jsondoc` | JSON documents that keep key order |
| `internal/catalog` | parses the docs and schema into the settings catalog |
| `internal/settings` | settings files per scope, pending changes, saving |
| `internal/statusline` | payload, segments, rendering, preview data sources |
| `internal/tui` | the Bubble Tea program |

## Limits

- Managed settings and `~/.claude.json` keys are read-only.
- Developed and tested on macOS. Linux should behave the same; Windows is untested.
- The catalog depends on the layout of the docs pages. If the key index disappears from the reference page, `update` reports an error and the previous catalog stays in use; smaller layout changes can make it classify a key's type less precisely, and `e` (raw JSON) still edits any key.
