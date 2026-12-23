# cc-settings

A terminal UI for editing [Claude Code](https://code.claude.com/docs) settings files, with a rule for every tool Claude Code has and a status line builder that previews against the data Claude Code really sends.

Built with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea), [Bubbles v2](https://github.com/charmbracelet/bubbles) and [Lip Gloss v2](https://github.com/charmbracelet/lipgloss).

## Install

```sh
env GOPROXY=direct go run github.com/jorden-parker/cc-settings@latest install
```

Use this same command for a first install and to install again over an existing copy: it always builds the newest commit, replaces the binary and rewrites the completion scripts. `GOPROXY=direct` makes Go ask GitHub itself (which needs `git`). Without it, Go's download proxy can keep serving an older commit as `@latest` for a while after a push.

This builds the program and copies it into a personal bin folder that is already on your `PATH`, so `cc-settings` works from any terminal straight away. It looks for `~/.local/bin`, `~/bin`, `~/.bin`, your Go bin folder and `/usr/local/bin`, in that order, and never writes into folders that belong to other tools, such as Homebrew's.

It then makes sure that folder is on `PATH` in every shell you use, not just the one you ran `install` from: a `conf.d/cc-settings.fish` file for fish, and one `export PATH` line in `.zshrc` and in your bash profile. A profile that already names the folder (as an absolute path, or with `$HOME` or `~`) is left alone, and system folders such as `/usr/local/bin` are never added. If no folder on your `PATH` fits, it installs to `~/.local/bin`. It prints every file it changes.

It also sets up tab completion for the shells you use (see [Shell completions](#shell-completions)); `--no-completions` skips that. `--dir <folder>` chooses the folder yourself. From a checkout, `go run . install` does the same.

If the [Ponytail](https://github.com/DietrichGebert/ponytail) plugin is installed, cc-settings moves it from its band above the prompt into the status line. It hides the band (by writing `off` to `.ponytail-band` in the Claude Code config folder, as `/ponytail band off` does) and, if the status line layout in use is a saved one without a Ponytail segment, adds that segment to the end of its first line. `install` does this for `~/.claude` (or `CLAUDE_CONFIG_DIR`), so an upgrade is enough. `cc-settings statusline` does it each time it runs, for the config folder and the layout of the session it is drawing, so a tool that gives Claude Code its own home, and every file opened with `--file`, is covered the first time its status line is drawn. It acts only while the band is not already hidden, so a segment you remove later stays removed. `/ponytail band on` brings the band back until the next status line refresh.

### Upgrade

```sh
cc-settings update
```

This checks the latest commit on GitHub. If the installed copy is older, it rebuilds from source over it (which needs the Go toolchain) and refreshes the completion scripts. It leaves completions alone if none are installed; run the install command above to set them up. It then refreshes the catalog of settings, environment variables and tools. `--app` does only the upgrade and `--catalog` only the catalog. `--check` changes nothing and reports whether the catalog still matches the official docs (see [Keeping the lists current](#keeping-the-lists-current)).

### Uninstall

```sh
cc-settings uninstall
```

After asking for confirmation (`--yes` skips the question), this removes:

- the `cc-settings` binary, wherever it is on your `PATH`
- the completion scripts, and the lines the installer added to shell profiles. Those lines end in `# added by cc-settings`, and nothing else in a profile is touched.
- the cache in `~/.cache/cc-settings`, including the list of config folders the status line has seen
- a `statusLine` setting that runs `cc-settings statusline`, in your user settings and in the current project's settings, so Claude Code is not left calling a missing command. A status line that runs another program is left alone.

Your status line layouts in `~/.config/cc-settings` are kept unless you pass `--purge`. Ponytail's band stays hidden after an uninstall; `/ponytail band on` shows it again. Uninstall does not know which files you edited with `--file`: before uninstalling, open each one and unset its `statusLine` (`x`), or that tool is left calling a missing command.

### Shell completions

`cc-settings install` writes a completion script for each shell it finds in use:

| Shell | Script | Loaded by |
| :- | :- | :- |
| fish | `~/.config/fish/completions/cc-settings.fish` | fish itself |
| zsh | `~/.local/share/cc-settings/completion.zsh` | one line added to `.zshrc` |
| bash | `~/.local/share/bash-completion/completions/cc-settings` | the [bash-completion](https://github.com/scop/bash-completion) package |

Pressing Tab right after `cc-settings ` lists the flags (`--file`, `--project`) together with the commands, and after a command it lists that command's flags, so a menu such as [fzf-tab](https://github.com/Aloxaf/fzf-tab) can search them without a `-` typed first. In zsh the completion registers itself again before each prompt if a later `compinit` (a plugin manager's, for example) dropped it.

`XDG_CONFIG_HOME` and `XDG_DATA_HOME` are honoured. To set completions up yourself, `cc-settings completion <bash|zsh|fish>` prints the script; without the bash-completion package, add `source <(cc-settings completion bash)` to your bash profile.

## Use

```sh
cc-settings                    # edit settings for the current directory's project
cc-settings --project ~/code/app
cc-settings --file path.json   # edit only that settings file, wherever it is kept
cc-settings --pick             # list the Claude Code settings files found here and open the ones you choose
cc-settings --offline          # do not read the official docs at start
cc-settings update             # upgrade cc-settings and refresh the known settings and tools
cc-settings update --check     # exit 1 if the catalog no longer matches the official docs
cc-settings uninstall          # remove cc-settings and everything it set up
cc-settings completion fish    # print a completion script (bash, zsh or fish)
cc-settings help               # every command and flag
```

### What it edits

| Scope | File | Notes |
| :- | :- | :- |
| User | `~/.claude/settings.json` | honours `CLAUDE_CONFIG_DIR` |
| Project | `.claude/settings.json` in the project directory | |
| Local | `.claude/settings.local.json` | at the git repository root, where Claude Code keeps it |
| Managed | the system `managed-settings.json` | shown read-only; server and MDM policies are not visible |

### Any other settings file

Some tools keep their own Claude Code settings file and pass it to `claude --settings`, so it is not one of the four files above. Name it with `--file` and the editor works on that file alone:

```sh
cc-settings --file ~/.config/loco/claude-code/settings.json
cc-settings --file ~/.config/loco/claude-code/settings.json --file ~/other/settings.json
```

A `--file` session cannot change Claude Code's own configuration, and a plain `cc-settings` session cannot change a named file:

- Only the named files are shown, as tabs `1` to `9`. The User, Project, Local and Managed tabs are hidden.
- Every change is saved to the file whose tab you are on: setting values, environment variables and the status line install.
- Each named file has its own status line layout and its own preview data, kept apart from Claude Code's and from each other (see [Status line builder](#status-line-builder)).
- The tab shows only what is in that file. cc-settings cannot know how the tool loads it, so values from other settings files are not shown as inherited, and every key can be set, including keys Claude Code reads only from certain files.

To make the same change everywhere on purpose, press `A`. On a setting it copies the selected value, and in the status line builder it installs the current layout, into your user settings and every named file. It lists the files first and does nothing unless you press `y`.

Also:

- Tab completion fills in the path in fish, zsh and bash.
- A file that does not exist yet is created when you save. A file that is not a JSON object is refused before the editor opens.
- Any JSON object file opens. Keys that are not Claude Code settings are listed under "Unrecognized keys" and can be edited as JSON.
- A tool that passes its file with `claude --settings` still loads your user settings underneath it. A named file that has no status line of its own therefore shows Claude Code's; installing one in the named file replaces it for that tool.

### Finding settings files

`cc-settings --pick` lists the Claude Code settings files on this computer, numbered, and opens the ones you choose as `--file` tabs. Type the numbers separated by spaces, or press enter for all of them:

```
Claude Code settings files:
  1  ~/.claude/settings.json
  2  ~/.claude-ollama/settings.json (new)
  3  ~/.config/loco/claude-code/settings.json
Open which? Numbers separated by spaces, or enter for all: 1 3
```

It looks for Claude Code config folders in three ways:

- **Running sessions.** The `CLAUDE_CONFIG_DIR` of every `claude` process that is running now, read from `ps` on macOS and `/proc` on Linux. This finds the folder a tool such as loco gives Claude Code even when its launcher builds the path at run time.
- **Folders the status line has seen.** Each time `cc-settings statusline` runs, it records the config folder of the session it draws in `~/.cache/cc-settings/config-folders`, so a tool's folder is listed after one session with that status line.
- **A scan.** Folders named `~/.claude*`, or with `claude` in their name one or two levels under `~/.config`, that hold `settings.json`, `CLAUDE.md`, `projects` or `plugins`.

Each folder contributes its `settings.json`, marked `(new)` when it does not exist yet (saving creates it), and its `.claude/settings.local.json` if there is one, which is where `claude plugin --scope local` records plugins when run in that folder. Your user settings come first, and the current project's settings files last. Mentions of `CLAUDE_CONFIG_DIR` in scripts are not used: they are almost always tests, temporary folders or paths built from variables. A template a tool copies from, such as `~/src/loco/claude-code/settings.json`, is not listed; open it with `--file`. `--pick` combines with `--file`, and the 9-file limit still applies.

Keys that live in `~/.claude.json` (the "Global config" section) are shown read-only, because Claude Code writes that file itself. Change them with `/config` inside Claude Code.

### Sections

Settings are grouped under the same topics as the official [settings reference](https://code.claude.com/docs/en/settings-reference): Model and responses, Permission settings, Sandbox settings, Memory and context, and so on. The **Tools** section also lists every tool Claude Code has (see [Tools](#tools)). Three more sections follow the topics:

- **Environment variables**: the `env` block, with every documented variable listed and searchable.
- **Unrecognized keys**: top-level keys in the file that the catalog does not know. They are never dropped, and you can edit them as JSON.
- **Status line builder**: see below.

Each setting opens in an editor that fits its type: a picker for Booleans and enumerations, a text field for strings and numbers, a list editor for string lists, and a JSON editor for objects. `e` opens any setting as raw JSON, and `ctrl+e` inside the JSON editor hands it to `$EDITOR`.

A key that Claude Code only reads from certain files (for example, a managed-only key) cannot be set in a file where it would be ignored; the editor says why.

### Tools

The **Tools** section holds the settings the reference files under Tools, followed by every tool in the official [tools reference](https://code.claude.com/docs/en/tools-reference), such as `Bash`, `WebFetch` and `Agent`. A tool is a row like any other setting:

| Value | Effect | Where it is saved |
| :- | :- | :- |
| `deny` | Claude Code removes the tool from Claude's context, so Claude never sees it | the tool's name in `permissions.deny` |
| `ask` | Claude Code asks before every use of the tool | the tool's name in `permissions.ask` |
| `allow` | every use of the tool runs without asking | the tool's name in `permissions.allow` |
| unset (`·`) | the tool's default applies | no rule for the whole tool |

So to disable a tool, press `enter` on it and choose `deny`. `x` unsets it, `u` reverts an unsaved change and `A` applies the value to all configs, as for any setting.

- Other rules in those lists, such as `Read(./.env)`, are kept. A tool has one value per file: choosing a new one moves its name to the other list.
- Choosing `deny` also removes every allow rule for that tool from the same file, including rules for part of it such as `Bash(npm test)`, because Claude never sees a denied tool. The message says how many rules went, and `u` brings them back until you save. `ask` and `deny` rules for part of the tool stay.
- If another of your settings files (User, Project or Local) still allows the tool, cc-settings asks whether to remove it from `permissions.allow` there too. `y` removes it; any other key keeps it. The tool is denied either way, because `deny` wins across files.
- `Bash(*)` counts as a rule for the whole tool, the same as `Bash`. A rule for part of a tool, such as `Bash(rm *)`, does not; edit those in the lists under Permission settings.
- A value set in another settings file is shown dimmed with that file's name, for example `deny ← User`. Across files `deny` beats `ask`, and `ask` beats `allow`; the detail pane says which one wins.
- A rule for something that is not in the reference is listed after the tools: an MCP tool (`mcp__github__create_issue`), a whole MCP server (`mcp__github`) or a pattern (`mcp__*`). Tools a pattern covers show it, for example `deny ← rule mcp__*`.
- `a` adds such a rule: type `NAME=value`, for example `mcp__github=deny`. Claude Code accepts patterns in `ask` and `deny` rules only.
- Claude Code keeps `EndConversation` while any other tool remains, so denying it alone changes nothing.

The list of tools comes from the catalog, which follows the official docs (see [Keeping the lists current](#keeping-the-lists-current)).

### Keys

| Key | Action |
| :- | :- |
| `1` `2` `3` `4` | switch scope: User, Project, Local, Managed |
| `1` to `9` in a `--file` session | switch between the named files |
| `A` | apply the selected setting or tool to all configs (user settings and every `--file` file); asks first |
| `a` in Tools | add a rule for a tool that is not listed, as `NAME=value` |
| `a` in Environment variables | add a variable, as `NAME=value` |
| `tab`, `enter`, `esc` | move between the section list and the settings |
| `enter` | edit the selected setting |
| `e` | edit it as raw JSON |
| `x` | unset it in the active scope |
| `u` | revert the unsaved change on it |
| `/` | search every setting, environment variable and tool by name, description or topic; names that match come first |
| `/` in a picker or list editor | narrow the options or entries; `esc` clears the search |
| `ctrl+f` in the JSON editor | find text; `ctrl+f` then `enter` jumps to the next match |
| `ctrl+s` | save |
| `r` | reload from disk |
| `U` | refresh the catalog of settings and tools now |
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

The preview sits at the bottom of the screen and spans the whole terminal, so it is fitted to the same width as a Claude Code session in a terminal of that size. It includes the spacing Claude Code adds on each side and your padding, and it stays visible while you pick a segment or a style. A marker under the line shows which segment is selected. When a line is too long, a "Doesn't fit" line names the segments that were dropped.

### Where the preview data comes from

The builder says which source it is using:

1. **Live data**: the last payload Claude Code sent to `cc-settings statusline`. It is saved to `~/.cache/cc-settings/last-payload.json` on each run, and the preview refreshes every two seconds, so it follows a running session. A status line installed in a `--file` file saves its payloads to a file of its own, so each tab previews with the data its own sessions sent. If the status line is no longer installed, the builder still previews with that payload but says it no longer updates.
2. **Partial data**: before the status line has ever run, the builder rebuilds what it can from your newest session transcript: model, directory, session and token counts. Cost, rate limits and percentages are not in a transcript, so those segments stay hidden instead of showing invented numbers.
3. **Example values**: only when neither exists, and labelled as not your data.

Segments follow the documented payload, including its gaps. A segment whose data is absent renders nothing, exactly as it will in Claude Code. For example, the 5-hour limit appears only for claude.ai subscribers after the first response. Segments without data right now are dimmed in the layout. Select one and the builder says which data it is waiting for and shows what it looks like with example data.

Before a session's first response, Claude Code sends `context_window.used_percentage` as `null`. The Context segment then shows 0%, worked out from the token count and the window size, and the builder notes that the session has had no response yet.

### Segments

Every field in the documented [status line data](https://code.claude.com/docs/en/statusline#available-data) can be shown. A test changes each field in turn and fails if no segment changes with it.

| Segment | Shows |
| :- | :- |
| Model | display name or ID |
| Directory | current folder, full path, or project folder |
| Git branch | branch, optionally with staged, modified and untracked counts (from `git status`, not from Claude Code) |
| Repository | `owner/name`, name, or `host/owner/name` |
| Context window | bar, percent used, percent left, percent of the full window, or tokens / window size |
| Token counts | input and output in context, or the last request split into new, cache-written and cache-read tokens |
| Over 200k tokens | a marker while `exceeds_200k_tokens` is true |
| Session cost, Duration, Lines changed | the `cost` fields |
| 5-hour limit, 7-day limit | percent used, with the time until reset or a bar |
| Spend limit | percent, dollars used / limit, time until reset, or period |
| Prompt cache | warm, cold or off; hit ratio; lifetime; time until it goes cold |
| Prompt cache counts | requests, misses, expected rebuilds, tokens written, tokens re-cached by misses, tokens to re-cache if cold |
| Last cache miss | time since the last miss, its cause with detail, or misses per cause |
| Effort level, Thinking, Fast mode | the session's model settings |
| Session, Prompt ID, Transcript file | session name or ID, prompt ID, transcript file name or path |
| Claude Code version, Output style, Vim mode, Agent | as named |
| Pull request | number and review state, linked to its URL; `!` marks a GitLab merge request |
| Worktree | worktree session name, branch, path, original branch or directory, or the linked git worktree name |
| Added directories | count or folder names |
| Ponytail level | the [Ponytail](https://github.com/DietrichGebert/ponytail) plugin's level as a badge (`[PONYTAIL]`, `[PONYTAIL:ULTRA]`) or as its name; hidden unless the plugin is installed and its level is on |
| Clock, Custom text | local time; text you type |

Two details worth knowing:

- `context_window.used_percentage` is the share of the auto-compact window, not of the model's full context window. The Context segment offers both, as "percent used" and "percent of the model's full window".
- The Git segment is not part of Claude Code's data; it runs `git status` in the session's directory.
- The Ponytail segment is not part of Claude Code's data either. It reads `plugins/installed_plugins.json` and the level Ponytail keeps for the session's project, both in the session's own Claude Code config folder: the one its `transcript_path` lies in, else `CLAUDE_CONFIG_DIR`, else `~/.claude`. Two projects at different levels each show their own, and so does a tool that gives Claude Code a home of its own. It is the last segment of the default layout, so the badge appears once Ponytail is installed; a layout you have already saved needs the segment added in the builder.

Lines are fitted to the width Claude Code reports in `COLUMNS` by dropping trailing segments, so nothing is cut off mid-value.

### Builder keys

| Key | Action |
| :- | :- |
| `←` `→`, `↑` `↓` | select a segment, select a line |
| `a`, `d` | add a segment after the selection, delete the selection |
| `/` | search the segments you can add, by name or by data field such as `added_dirs` |
| `shift+←` `shift+→` | move the segment within its line |
| `shift+↑` `shift+↓` | move the segment to the line above or below |
| `n` | add a line |
| `enter` | open the edit panel: style, colour, prefix (or text), text styles and letters of the segment in one place |
| `s`, `c`, `B`, `p` | shortcuts for the same options: next style, next colour, toggle bold, edit prefix |
| `t` | choose a theme (see [Themes and text styles](#themes-and-text-styles)) |
| `S` | choose coloured blocks or a separator from a list, type your own separator, or change its colour |
| `v` | open the spacing panel: left, right, above and below, each on its own or in pairs |
| `u` | undo the last layout change; everything done in one visit to the edit panel is one change |
| `?` | list every builder key |
| `D` | switch the preview data source |
| `+` `-` | padding on the left and right together |
| `R` | refresh interval |
| `i` | stage the install in the active scope, or in the active `--file` tab; `ctrl+s` saves it |
| `A` | use this status line in all configs (user settings and every `--file` file); asks first |

In the edit panel, `↑` `↓` choose an option, `←` `→` change it, `enter` opens the full list or a text field, and `esc` closes the panel. In the style, colour, theme and separator lists the preview follows the highlighted choice: `enter` keeps it and `esc` puts the old one back.

In the spacing panel, `↑` `↓` choose a side and `←` `→` change that side alone. Hold `shift` to change it and the opposite side together. Left and right go up to 10 columns, above and below up to 3 rows. Space on the right is kept free rather than drawn, so it shows only when a long line drops segments sooner.

A terminal cannot draw between its rows, so whole rows are the smallest padding. With [coloured blocks](#coloured-blocks), the panel also has a top and a bottom edge, which grow the blocks in eighths of a row.

Spacing is saved with the layout, not in Claude Code's own `padding` setting, which always applies to both sides. If your setting already has a `padding`, the preview includes it, and the first change you make in the builder moves it into the layout. Claude Code trims plain blank space from a status line, so left padding starts with a colour reset code and blank rows hold one blank braille character (U+2800).

The refresh interval is part of the `statusLine` setting. If the status line is already installed, `R` updates the setting in the file it is installed in, and `ctrl+s` saves it. If it is not installed, the interval is saved with the install: press `i`, then `ctrl+s`. Quitting before that asks first.

Claude Code's own layout is stored in `~/.config/cc-settings/statusline.json` (`XDG_CONFIG_HOME` is honoured). A file opened with `--file` gets its own layout in `~/.config/cc-settings/statuslines/`, and the command installed in that file names it: `cc-settings statusline --config <layout>`. Changing one layout never changes another.

### Themes and text styles

A theme (`t`) recolours the whole status line: it gives each named colour, uncoloured text and the separator its own shade. Your segments keep their colour names, so switching back to "Terminal colours" restores the old look. The themes are Catppuccin Mocha, Tokyo Night, Dracula, Nord, Gruvbox, Catppuccin Latte for light terminals, and Plain, which shows colour only for warnings.

Themes and gradients use exact RGB colours. In a terminal without them, or inside tmux, Claude Code uses the nearest of 256 colours, so shades can differ slightly from the preview.

The edit panel also offers:

- **Gradient** in the colour list of the context, 5-hour, 7-day and spend limit segments. Each filled cell of a bar gets its own shade, green through yellow (70%) to red (90%). Text takes the shade of its percentage.
- **Bold, italic, underline, dim, strikethrough and inverted**, in any combination.
- **Letters**: bold sans, italic sans, monospace, script or gothic. These are lookalike Unicode characters, because a program cannot change the terminal's font. Only A to Z and, in bold sans and monospace, digits have them. Screen readers may read them badly, and searching for the normal text will not find them.

Without a theme, Claude Code shows uncoloured text in gray, and which gray depends on its own `theme` setting. The preview does the same.

### Coloured blocks

The first two choices in the separator list (`S`) put each segment's colour behind its text:

- **Flat blocks** leave one column between segments.
- **Powerline blocks** join them with arrows, which need a [Nerd Font](https://www.nerdfonts.com) or a terminal that draws the arrows itself.

A segment without a colour gets a gray block. With a theme, the text is dark or white, whichever is easier to read on that block. Without one it is black, or white on gray, because the exact shades are up to your terminal. Inverted swaps the block and the text colour.

The top and bottom edge in the spacing panel (`v`) add up to one row of block colour above the first line and below the last, in steps of an eighth. Each edge takes up a whole terminal row, whatever its height.

## Keeping the lists current

The binary ships a catalog of every documented setting, environment variable and tool. For a setting it holds the key, section, type, allowed values, default and the files it may go in. For a tool it holds the name, what it does and, when the docs say so, whether it asks permission. The catalog is built from four sources:

- the official [settings reference](https://code.claude.com/docs/en/settings-reference)
- the official [environment variables](https://code.claude.com/docs/en/env-vars) page
- the official [tools reference](https://code.claude.com/docs/en/tools-reference)
- the [SchemaStore schema](https://json.schemastore.org/claude-code-settings.json), for keys the docs do not list

Three things keep it in step with those pages:

1. **The editor reads the docs again by itself.** When the catalog is more than a day old, starting `cc-settings` downloads the four sources in the background and says what is new, for example `new tools: Workflow`. It stores the result, with full descriptions and examples, in `~/.cache/cc-settings/catalog.json`. Without a connection it keeps the catalog it has and says so. `--offline` turns this off, and `U` refreshes at any time.
2. **`cc-settings update --check` fails when the catalog is behind.** It downloads the sources, changes nothing, and exits 1 with a list of what differs: settings, environment variables or tools that were added or are no longer documented, and settings whose type, values or scope changed. It exits 0 when everything matches.
3. **A scheduled workflow keeps the built-in catalog current.** Once a day `.github/workflows/catalog.yml` runs that check on GitHub. When it fails, the workflow rebuilds `internal/catalog/embedded.json` from the docs, runs the catalog tests and pushes the result to `main`, so a fresh install starts from a current list. If the workflow itself fails, it opens an issue assigned to the repository owner, and closes it when the refresh works again.

`cc-settings update --catalog` downloads the sources and reports what changed. A plain `cc-settings update` does this too, after upgrading the program. The newer of the built-in and the downloaded catalog is used.

## Development

```sh
go test ./...
go vet ./...
```

To regenerate the catalog that ships inside the binary:

```sh
go run . update --embedded-output internal/catalog/embedded.json
```

The daily `catalog` workflow runs this command when the docs change, so you rarely need to. To run the workflow now: `gh workflow run catalog`.

Layout:

| Package | Purpose |
| :- | :- |
| `internal/jsondoc` | JSON documents that keep key order |
| `internal/catalog` | parses the docs and schema into the catalog of settings, environment variables and tools, and compares two catalogs |
| `internal/settings` | settings files per scope, pending changes, saving |
| `internal/statusline` | payload, segments, rendering, preview data sources |
| `internal/tui` | the Bubble Tea program |
| `internal/completion` | bash, zsh and fish completion scripts from one command table |
| `internal/install` | choosing a bin folder, shell profiles, completion files, and undoing all of it |
| `internal/selfupdate` | finding the latest commit and rebuilding over the installed copy |
| `internal/appdir` | the config and cache folders |

Commands and their flags are declared once, in `commands()` in `main.go` and the flag sets beside each command. The help text and all three completion scripts are generated from that, so a new flag shows up in each without further work.

## Limits

- Managed settings and `~/.claude.json` keys are read-only.
- There are no prebuilt binaries: installing and upgrading build from source with Go.
- Developed and tested on macOS. Linux should behave the same; Windows is untested.
- The catalog depends on the layout of the docs pages. If the key index disappears from the settings reference, a refresh reports an error and the previous catalog stays in use. If the tool table or the environment variables table disappears, a refresh keeps the tools or variables it already knows, warns, and updates the rest; `update --check` and the daily workflow still fail, so the break is noticed. Smaller layout changes can make it classify a key's type less precisely, and `e` (raw JSON) still edits any key.
- A tool's row covers the whole tool only, and shows what the settings files say. A tool can also be unavailable for other reasons, such as your plan, platform or a `--disallowedTools` flag, which the editor cannot see.
- GitHub turns scheduled workflows off in a public repository after 60 days without activity. If the daily catalog workflow stops, turn it on again under the repository's Actions tab.
