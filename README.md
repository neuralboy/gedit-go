# gedit-go

A fast, single-binary, pipe-native terminal text editor written in Go using Charm's Bubble Tea TUI framework. Built for developers and CLI power users who want interactive editing, live shell/built-in data transforms, and context-aware previews right inside Windows Terminal, PowerShell, or Unix shell pipelines.

---

## Table of Contents

- [Key Features](#key-features)
- [Tech Stack](#tech-stack)
- [Prerequisites](#prerequisites)
- [Getting Started](#getting-started)
  - [1. Clone the Repository](#1-clone-the-repository)
  - [2. Download Go Dependencies](#2-download-go-dependencies)
  - [3. Build the Binary](#3-build-the-binary)
  - [4. Add to PATH (Optional)](#4-add-to-path-optional)
  - [5. First Run](#5-first-run)
- [Usage & Reference](#usage--reference)
  - [CLI Flags & Exit Codes](#cli-flags--exit-codes)
  - [Pipeline Recipes](#pipeline-recipes)
  - [Keybindings](#keybindings)
  - [Built-in Pipe Workbench Commands](#built-in-pipe-workbench-commands)
- [Architecture](#architecture)
  - [Directory Structure](#directory-structure)
  - [Elm Architecture Lifecycle](#elm-architecture-lifecycle)
  - [Pipe-Native TTY Data Flow](#pipe-native-tty-data-flow)
  - [Pipe Workbench Execution Flow](#pipe-workbench-execution-flow)
  - [Smart Preview Pipeline](#smart-preview-pipeline)
  - [Module Breakdown](#module-breakdown)
- [Configuration & Runtime Environment](#configuration--runtime-environment)
- [Available Commands & Build Workflows](#available-commands--build-workflows)
- [Testing](#testing)
  - [Running Tests](#running-tests)
  - [Test Suite Structure](#test-suite-structure)
  - [Writing New Unit Tests](#writing-new-unit-tests)
- [Deployment & Distribution](#deployment--distribution)
  - [Release Builds & Cross-Compilation](#release-builds--cross-compilation)
  - [Installing System-Wide](#installing-system-wide)
  - [Containerized Build (Docker)](#containerized-build-docker)
- [Troubleshooting](#troubleshooting)
- [Contributing](#contributing)
- [License](#license)

---

## Key Features

- **Pipe-Native `stdin` / `stdout` Editing**: Pipe data directly into `gedit-go`, edit interactively via the host TTY (`CONIN$`/`CONOUT$` on Windows, `/dev/tty` on Unix), and emit the transformed buffer back into downstream commands with `Ctrl+D`.
- **Interactive Pipe Workbench (`Ctrl+R`)**:
  - **18 instant built-in `:transforms`** (`:sort`, `:uniq`, `:grep`, `:replace`, `:json`, `:keys`, `:wc`, and more) with live preview on every keystroke and zero subprocess overhead.
  - **External shell piping**: Run any PowerShell (`pwsh` / `powershell.exe` / `cmd.exe`) or POSIX `sh` pipeline against your buffer, inspect exit codes, line deltas, duration, and stderr before applying (`Enter` to preview, `Enter` again to apply).
  - **Command history & bulk undo**: Navigate previous pipe commands with `Up`/`Down` and undo applied transforms with `Ctrl+Z` (50-step snapshot stack).
- **Smart Context-Aware Preview (`Ctrl+P`, `Tab` to cycle modes)**:
  - **SMART mode**: Auto-detects buffer format (from `--ext`, file extension, or buffer contents) and renders:
    - **JSON**: Validation banner (`Object (N keys)` / `Array (N items)`), Chroma highlighting, or exact `Ln X, Col Y` syntax error pointer with `>>>` line marker.
    - **CSV / TSV**: Width-clamped aligned tables plus automatic `count`, `min`, `max`, and `avg` stats for numeric columns.
    - **Markdown**: Styled headings, horizontal rules, blockquotes, checkboxes (`☑`/`☐`), bullets, inline code spans, and Chroma-highlighted fenced code blocks.
    - **Diff / Patch**: Color-coded `+`/`-` lines, `@@` hunk headers, and file headers.
    - **Other Languages**: Chroma `terminal256` syntax highlighting (`monokai` style).
  - **SYNTAX mode**: Forces raw Chroma syntax highlighting for the detected or `--ext` type.
  - **STATS mode**: Displays source metadata, line/word/char/byte counts, longest line length, and structural outlines (Go `func`/`type` AST declarations via `go/parser`, Markdown headings, or JSON top-level keys).
- **Save As (`Ctrl+W`) & Live Status Metrics**: Rename or save buffers to a new path (auto-creating missing parent directories) without restarting, with cached $O(1)$ line, word, and character counts in the status bar.
- **Fast Navigation, Replace, Help & Instant Paste**: Jump to any line (`Ctrl+G`), interactively Find & Replace (`Ctrl+H`), open the built-in Shortcuts & Commands overlay (`F1`), and paste arbitrarily large clipboard payloads (`Ctrl+V` or terminal bracketed paste) instantaneously with unlimited line capacity (`MaxHeight = 0`).
- **Incremental Search (`Ctrl+F`)**: Wrap-around case-insensitive search that jumps the cursor directly to each match.
- **Built-in File Picker (`Ctrl+O`)**: Navigate directories and open files without leaving the editor.
- **One-Command Global Rebuilds (`rebuild.ps1`) & Automated Releases**: Rebuild, test, and install `gedit.exe` straight to `%USERPROFILE%\.local\bin\gedit.exe` with `.\rebuild.ps1` (or `.\update.ps1` for local builds), and publish cross-platform binaries automatically via GitHub Actions on `v*` tags.

---

## Tech Stack

| Layer | Technology | Version / Notes |
| --- | --- | --- |
| **Language** | Go | `1.26.0` (`go.mod`) |
| **TUI Framework** | `github.com/charmbracelet/bubbletea` | `v1.3.11` |
| **UI Components** | `github.com/charmbracelet/bubbles` | `v1.0.1` (`textarea`, `textinput`, `viewport`, `filepicker`) |
| **Terminal Styling** | `github.com/charmbracelet/lipgloss` | `v1.1.1` |
| **Syntax Highlighting** | `github.com/alecthomas/chroma/v2` | `v2.27.0` (`terminal256`, `monokai`) |
| **Clipboard** | `github.com/atotto/clipboard` | `v0.1.4` (instant `Ctrl+V` OS clipboard reads) |
| **Standard Library** | `go/parser`, `go/ast`, `encoding/json`, `encoding/csv`, `os/exec`, `flag` | Zero-dependency parsing, AST outlines, and shell piping |

---

## Prerequisites

- **Go 1.26.0 or higher** ([go.dev/dl](https://go.dev/dl/))
- **A modern ANSI / 256-color terminal**:
  - **Windows**: [Windows Terminal](https://aka.ms/terminal) (recommended) with PowerShell 7 (`pwsh`) or Windows PowerShell 5.1 (`powershell.exe`)
  - **macOS / Linux**: Any standard terminal emulator (`iTerm2`, `WezTerm`, `Alacritty`, `GNOME Terminal`, `Kitty`) with `/dev/tty` and `sh`
- **Optional CLI tools** (only needed if you invoke them inside `Ctrl+R` external shell pipes): `jq`, `rg`, `sed`, `awk`, `python`, etc.

---

## Getting Started

Follow these steps on a fresh machine to build and run `gedit-go` locally.

### 1. Clone the Repository

```bash
git clone <your-repo-url>
cd gedit-go
```

*(If you already have the project folder locally, open your terminal inside `gedit-go`.)*

### 2. Download Go Dependencies

Fetch and verify all module dependencies listed in `go.mod` and `go.sum`:

```bash
go mod download
go mod verify
```

Expected output:

```text
all modules verified
```

### 3. Build the Binary

**Windows (PowerShell):**

```powershell
# One-command vet + test + stripped build + install to %USERPROFILE%\.local\bin\gedit.exe
.\rebuild.ps1

# Or build locally without installing (pass -Install to copy to %USERPROFILE%\.local\bin\gedit.exe)
.\update.ps1

# Or build directly
go build -o gedit.exe .
```

**macOS / Linux (Bash/Zsh):**

```bash
go build -o gedit .
```

### 4. Add to PATH (Optional)

To run `gedit` from any directory:

**Windows (PowerShell — current user PATH):**

```powershell
New-Item -ItemType Directory -Force -Path "$env:USERPROFILE\.local\bin" | Out-Null
Copy-Item .\gedit.exe "$env:USERPROFILE\.local\bin\gedit.exe"
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -notlike "*$env:USERPROFILE\.local\bin*") {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$env:USERPROFILE\.local\bin", "User")
}
```

Restart Windows Terminal so the updated `PATH` takes effect.

**macOS / Linux:**

```bash
sudo install -m 755 ./gedit /usr/local/bin/gedit
```

### 5. First Run

Open a file or start a new scratch buffer:

```powershell
# Windows
.\gedit.exe notes.md

# Or run directly without building first
go run . notes.md
```

```bash
# macOS / Linux
./gedit notes.md
```

Once inside the editor:
1. Type text or paste content.
2. Press `Ctrl+P` to open **Smart Preview**, then `Tab` to cycle `SMART` → `SYNTAX` → `STATS`.
3. Press `Ctrl+R` to open the **Pipe Workbench**, type `:sort` or `:json`, and press `Enter` to apply.
4. Press `Ctrl+S` to save, or `Ctrl+Q` to quit.

---

## Usage & Reference

### CLI Flags & Exit Codes

```text
gedit [flags] [file]
```

| Flag / Arg | Type | Default | Description |
| --- | --- | --- | --- |
| `--stdout` | `bool` | `false` | Always enter pipe-out mode so `Ctrl+D` emits the buffer to `stdout` on exit, even when `stdout` is attached to a terminal. |
| `--ext` | `string` | `""` | Override buffer type for Smart Preview and Chroma syntax highlighting (e.g., `json`, `csv`, `tsv`, `md`, `go`, `diff`). |
| `[file]` | `string` | `untitled.txt` (or `[stdin]` when piped) | File path to open or create. |

**Exit Codes:**

| Code | Meaning |
| --- | --- |
| `0` | Normal exit (`Ctrl+Q`), or successful buffer emission to `stdout` (`Ctrl+D`). |
| `1` | CLI/TTY initialization failure, or explicit abort (`Ctrl+C`) while in piped-output mode (prevents partial/unwanted data from flowing downstream). |

### Pipeline Recipes

**Windows PowerShell:**

```powershell
# 1. Inspect, pretty-print, or fix JSON mid-pipeline, then write to file
'{"b":2,"a":1}' | .\gedit.exe | Set-Content out.json

# 2. Interactively filter or edit command output before sorting downstream
Get-ChildItem -Name | .\gedit.exe --stdout | Sort-Object

# 3. Preview raw CSV from stdin with aligned table + numeric column stats
Get-Content .\sales.csv -Raw | .\gedit.exe --ext csv

# 4. Edit an API response interactively and copy final text to Windows clipboard
Invoke-RestMethod https://api.github.com/zen | .\gedit.exe --stdout | Set-Clipboard
```

**macOS / Linux (Bash/Zsh):**

```bash
# Pipe log lines in, filter with :grep or jq inside Ctrl+R, emit with Ctrl+D
cat app.log | ./gedit | grep -i error > filtered.log

# Force JSON mode on an extensionless stdin stream
curl -s https://httpbin.org/json | ./gedit --ext json --stdout | jq .
```

### Keybindings

#### Global & Edit Mode

| Key | Action |
| --- | --- |
| `Ctrl+S` | Save buffer to current file (or emit & quit if `[stdin]` with pipe-out active; saves to `untitled.txt` if `[stdin]` without pipe-out). |
| `Ctrl+W` | Open **Save As** prompt to save/rename the buffer to a new path without restarting (creates parent directories if needed). |
| `Ctrl+O` | Toggle File Picker overlay. |
| `Ctrl+V` | Instant OS clipboard paste (supports large multi-thousand-line payloads & `Ctrl+Z` undo). |
| `Ctrl+G` | Open **Go to Line** prompt (`1..N`). |
| `Ctrl+F` | Open incremental Find bar. |
| `Ctrl+H` | Open interactive **Find & Replace** bar. |
| `Ctrl+R` | Toggle Pipe Workbench overlay. |
| `Ctrl+P` | Toggle Smart Preview overlay. |
| `Ctrl+Z` | Undo last bulk paste, replace, or Pipe Workbench transform (up to 50 snapshots). |
| `F1` | Toggle scrollable **Shortcuts & Pipe Commands Help** overlay. |
| `Ctrl+D` | *(Pipe-out mode only)* Emit buffer to `stdout` and exit with code `0`. |
| `Ctrl+C` | *(Pipe-out mode)* Abort immediately with exit code `1` and emit nothing. *(Normal mode)* Cancel active overlay back to Edit mode. |
| `Ctrl+Q` | Quit editor (prompts once if buffer has unsaved edits, or in pipe-out mode warns before quitting without emitting). |

#### Pipe Workbench (`Ctrl+R`)

| Key | Action |
| --- | --- |
| Type `:cmd` | Instant live preview as you type (no subprocess spawned). |
| `Tab` | Run and preview the current shell command without applying it. |
| `Enter` | **Built-in `:cmd`**: Applies previewed output to editor.<br>**Shell command**: 1st `Enter` executes & previews; 2nd `Enter` (when input matches previewed command) applies output to editor. |
| `Up` / `Down` | Cycle through Pipe Workbench command history. |
| `PgUp` / `PgDn` | Scroll preview viewport output. |
| `Esc` / `Ctrl+R` / `Ctrl+C` | Cancel and return to Edit mode without modifying the buffer. |

#### Smart Preview (`Ctrl+P`)

| Key | Action |
| --- | --- |
| `Tab` | Cycle preview mode: `SMART` → `SYNTAX` → `STATS`. |
| `Up` / `Down` / `PgUp` / `PgDn` | Scroll preview content. |
| `Esc` / `Ctrl+P` / `Ctrl+C` | Return to Edit mode. |

#### Save As (`Ctrl+W`), Go to Line (`Ctrl+G`), Find (`Ctrl+F`), Find & Replace (`Ctrl+H`), Help (`F1`) & File Picker (`Ctrl+O`)

| Mode | Key | Action |
| --- | --- | --- |
| **Save As** | `Enter` | Save buffer to the entered path (creating parent directories if needed) and switch active filename. |
| **Save As** | `Esc` / `Ctrl+W` / `Ctrl+C` | Cancel and return to Edit mode. |
| **Go to Line** | `Enter` | Jump cursor to the specified line (`1..N`, clamped to buffer bounds). |
| **Go to Line** | `Esc` / `Ctrl+G` / `Ctrl+C` | Cancel and return to Edit mode. |
| **Find & Replace** | `Tab` / `Shift+Tab` | Switch focus between `Find:` and `Replace:` inputs. |
| **Find & Replace** | `Enter` | Replace next exact match (wraps around buffer; undoable via `Ctrl+Z`). |
| **Find & Replace** | `Ctrl+A` | Replace all occurrences in buffer and return to Edit mode (undoable via `Ctrl+Z`). |
| **Find & Replace** | `Esc` / `Ctrl+H` / `Ctrl+C` | Close Find & Replace bar and return to Edit mode. |
| **Help (`F1`)** | `Up` / `Down` / `PgUp` / `PgDn` | Scroll shortcuts & pipe commands reference. |
| **Help (`F1`)** | `Esc` / `F1` / `Ctrl+C` | Return to Edit mode. |
| **Find** | `Enter` | Jump to next case-insensitive match (wraps around buffer). |
| **Find** | `Esc` / `Ctrl+C` | Close Find bar and return to Edit mode. |
| **File Picker** | `Up` / `Down` | Move selection cursor. |
| **File Picker** | `Right` / `Enter` | Enter directory or open selected file. |
| **File Picker** | `Left` | Navigate to parent directory. |
| **File Picker** | `Esc` / `Ctrl+O` / `Ctrl+C` | Cancel and return to Edit mode. |

### Built-in Pipe Workbench Commands

All built-in commands start with `:` and execute purely in-process in Go:

| Command | Arguments | Description |
| --- | --- | --- |
| `:sort` | — | Sort lines lexicographically ascending. |
| `:rsort` | — | Sort lines lexicographically descending. |
| `:uniq` | — | Remove duplicate lines while preserving first-seen order. |
| `:reverse` | — | Reverse line order. |
| `:trim` | — | Trim leading and trailing whitespace on every line. |
| `:nonempty` | — | Remove blank and whitespace-only lines. |
| `:upper` | — | Convert entire buffer to UPPERCASE. |
| `:lower` | — | Convert entire buffer to lowercase. |
| `:numbers` | — | Prefix every line with right-aligned line numbers (`1: `, `2: `, …). |
| `:grep` | `<pattern>` | Keep lines matching case-insensitive regex (falls back to substring if regex fails to compile). |
| `:grepv` | `<pattern>` | Drop lines matching case-insensitive regex (inverse of `:grep`). |
| `:replace` | `<old> <new>` | Replace all occurrences of `<old>` with `<new>`. Supports `"quoted args"` and `\n`, `\t`, `\\` escapes. |
| `:head` | `[n]` | Keep the first `n` lines (default `10`). |
| `:tail` | `[n]` | Keep the last `n` lines (default `10`). |
| `:json` | — | Pretty-print JSON with 2-space indentation (reports `Ln X, Col Y` on syntax error). |
| `:minify` | — | Compact JSON onto a single line. |
| `:keys` | — | List sorted top-level keys from a JSON object, or union of keys from an array of JSON objects. |
| `:wc` | — | Output summary: `Lines: X \| Words: Y \| Chars: Z \| Bytes: W`. |

#### External Shell Filter Examples (`Ctrl+R`)

Any input that does not start with `:` runs through your OS shell (`pwsh` → `powershell.exe` → `cmd.exe /C` on Windows, or `sh -c` on Unix) with a 15-second timeout and the editor buffer passed on `stdin`. Press `Tab` or `Enter` to preview, then `Enter` again to apply:

```powershell
# Windows PowerShell filters
$input | Sort-Object -Unique
$input | Where-Object { $_ -match 'ERROR|WARN' }
findstr /i "timeout"

# Cross-platform CLI tools (if installed on PATH)
jq '.items[] | {id, name}'
python -c "import sys; print(sys.stdin.read().upper(), end='')"
```

```bash
# macOS / Linux (sh -c)
sort -u | nl -ba
awk -F, '$3 > 100 {print $1, $3}'
sed 's/foo/bar/g'
```

### Smart Preview Modes (`Ctrl+P`)

Press `Ctrl+P` to preview the buffer, then press `Tab` to cycle through three modes:

| Mode | Behavior |
| --- | --- |
| `SMART` | Uses `--ext`, file extension, or content heuristics (`detectBufferType`) to render:<br>• **JSON**: Pretty-printed with Chroma + `Object (N keys)` / `Array (N items)` banner, or exact `Ln X, Col Y` + `>>>` syntax error pointer.<br>• **CSV / TSV**: Width-clamped aligned table plus `count`, `min`, `max`, `avg` stats for numeric columns.<br>• **Markdown**: Styled headings, horizontal rules, blockquotes, checkboxes (`☑`/`☐`), bullets, inline code, and Chroma-highlighted fenced code blocks.<br>• **Diff / Patch**: Colored `+`/`-` lines, `@@` hunks, and file headers.<br>• **Other code**: Chroma `terminal256` highlighting (`monokai` theme). |
| `SYNTAX` | Forces raw Chroma syntax highlighting for the detected or `--ext` language. |
| `STATS` | Displays source, type, line/word/char/byte counts, longest line length, plus structural outlines (Go `func`/`type` AST via `go/parser`, Markdown headings, or JSON top-level keys). |

---

## Architecture

### Directory Structure

```text
gedit-go/
├── .github/
│   └── workflows/
│       └── release.yml  # GitHub Actions CI & multi-platform release workflow (v* tags)
├── main.go              # CLI entrypoint, TTY wiring, instant paste, Save As, GoTo, Replace, F1 Help
├── main_test.go         # Unit & performance tests for Save As, GoTo, Replace, F1 Help, large paste & counts
├── pipe.go              # Pipe Workbench engine: 18 built-in :transforms, arg parser, async shell runner
├── preview.go           # Buffer type detection, JSON/CSV/Markdown/Diff/Chroma/Go-AST Stats renderers
├── tty_windows.go       # Windows build-tagged TTY (CONIN$/CONOUT$) & shell (pwsh/powershell.exe/cmd.exe)
├── tty_unix.go          # Unix build-tagged TTY (/dev/tty) & shell (sh -c)
├── pipe_test.go         # Unit tests for built-in transforms and shell pipeline execution
├── preview_test.go      # Unit tests for type detection, JSON, CSV, Markdown, and Go AST stats previews
├── rebuild.ps1          # One-command Windows vet, test, stripped build, and .local\bin\gedit.exe install
├── update.ps1           # Local Windows vet, test, and stripped build script (optional -Install)
├── go.mod               # Go 1.26.0 module definition and direct dependencies
├── go.sum               # Cryptographic dependency checksums
└── .gitignore           # Ignores compiled binaries (*.exe, gedit, gedit-go.exe), test outputs, IDE dirs
```

### Elm Architecture Lifecycle

`gedit-go` follows Bubble Tea's `Init → Update → View` loop inside `main.go`:

1. **`Init()`**: Starts cursor blinking (`textarea.Blink`) and initializes the working directory listing (`m.filepicker.Init()`).
2. **`Update(msg tea.Msg)`**: Handles:
   - `pipeResultMsg` (async external shell completion, guarded by `msg.seq == m.pipeSeq` so stale runs never overwrite newer previews) and `metricsRefreshMsg` (debounced 150ms status-bar type/word/char recalculation).
   - `tea.WindowSizeMsg` (resizes `textarea`, `viewport`, `filepicker`, and `textinput` widths/heights, reserving 2 header lines in overlay modes so the status bar never clips).
   - `tea.KeyMsg` (guards global `Ctrl+*` / `F1` shortcuts with `!msg.Paste`, routes instant `Ctrl+V` / bracketed paste via `pasteText`, routes active overlays for `helping`, `goingToLine`, `replacing`, `pickingFile`, `previewing`, `piping`, `savingAs`, or `searching`, then normal $O(1)$ `textarea` editing).
3. **`View()`**: Renders the active body (`textarea`, `filepicker`, Help viewport, Pipe Workbench viewport, or Smart Preview viewport), a reverse-video status bar (`[MODE] [TYPE] [PIPE OUT] filename [modified] | Ln N | X words, Y chars` from cached metrics), and the bottom bar (status hints, `Find: `, `Replace:`, `Go to line: `, `Save As: `, or `Pipe | ` input).

### Pipe-Native TTY Data Flow

When either `stdin` or `stdout` is redirected (detected via `os.Stdin.Stat()` / `os.Stdout.Stat()` checking `os.ModeCharDevice == 0`), Bubble Tea cannot read keyboard events from `stdin` or draw ANSI frames to `stdout` without corrupting the pipeline data. `gedit-go` separates data streams from terminal I/O:

```text
Upstream Process ──(os.Stdin)──► initialContent ──► textarea buffer
                                                          ▲
User Keyboard ─────(CONIN$ / /dev/tty)───► Bubble Tea ────┤
User Screen   ◄────(CONOUT$ / /dev/tty)──◄  TUI View  ────┘
                                                          │
Downstream Process ◄─(os.Stdout on Ctrl+D)────────────────┘
```

### Pipe Workbench Execution Flow

```text
Ctrl+R opens Pipe Workbench
  │
  ├─ Input starts with ":" ──► runBuiltinPipe() [sync, pure Go, live on keystroke]
  │                                └─► Enter applies output & pushes snapshot to undoStack
  │
  └─ External shell command ─► Enter / Tab increments pipeSeq & spawns runShellPipeCmd()
                                   └─► shellCommand(ctx [15s timeout], cmdStr)
                                           └─► pipeResultMsg{seq, res}
                                                   ├─ seq != m.pipeSeq ──► discarded
                                                   └─ seq == m.pipeSeq ──► rendered in viewport
                                                                             └─► 2nd Enter applies
```

### Smart Preview Pipeline

```text
detectBufferType(filename, --ext, content)
  ├── 1. --ext flag (highest priority)
  ├── 2. filepath.Ext(filename) (ignored for "[stdin]")
  └── 3. Content heuristics:
         ├── json.Valid() starting with "{" or "[" ──► "json"
         ├── "diff --git" or "@@" + "--- "/"+++ "   ──► "diff"
         ├── >= 2 CSV rows with >= 2 uniform cols  ──► "csv"
         ├── "#", "```", or >= 2 list bullets      ──► "md"
         └── fallback                              ──► "txt"
```

### Module Breakdown

- **`main.go`**:
  - CLI flag parsing (`--stdout`, `--ext`), CRLF (`\r\n` → `\n`) normalization on file/stdin read, and guarded file writes (`hasFile` prevents writing to pseudo-name `[stdin]`).
  - `undoStack` capped at `maxUndoDepth = 50` snapshots before applying Pipe Workbench outputs.
  - `jumpToMatch` and `moveCursorTo` for wrap-around incremental search.
- **`pipe.go`**:
  - `splitArgs` (quote- and escape-aware tokenizer) and `unescapeTextArg` (`\n`, `\t`, `\\`).
  - `splitBufferLines` / `joinBufferLines` preserve trailing newline semantics across line transforms (`:sort`, `:uniq`, `:nonempty`, etc.) without letting a trailing newline sort to line 1.
  - `runShellPipe` enforces `defaultShellTimeout = 15 * time.Second` if the caller's `context.Context` has no deadline, maps timeouts to exit code `124`, and extracts process exit codes via `errors.As(err, &exec.ExitError)`.
- **`preview.go`**:
  - `renderJSONPreview`: Formats valid JSON or locates the exact 1-based line and column of `*json.SyntaxError` via `jsonErrorLocation`.
  - `renderCSVPreview`: Uses `encoding/csv` with `FieldsPerRecord = -1`, clamps column widths dynamically to terminal width, and computes `count`, `min`, `max`, and `avg` for numeric columns.
  - `renderMarkdownPreview`: Renders headings, horizontal rules, blockquotes, task checkboxes, bullets, inline code, and Chroma-highlighted fenced code blocks.
  - `renderStatsPreview`: Uses Go's stdlib `go/parser` and `go/ast` for `.go` function/type outlines, heading extraction for `.md`, and key inspection for `.json`.
- **`tty_windows.go` & `tty_unix.go`**:
  - Build-tagged OS adapters (`//go:build windows` and `//go:build !windows`).
  - Windows shell lookup order: `pwsh` → `powershell.exe` (both with `-NoProfile -NonInteractive -Command`) → `cmd.exe /C`.
  - Unix shell command: `sh -c`.

---

## Configuration & Runtime Environment

`gedit-go` uses **no `.env` files, no config files, and no database**. All runtime behavior is controlled through CLI flags and standard OS environment variables:

| Environment Variable | Role | Notes |
| --- | --- | --- |
| `PATH` | Shell & external pipe lookup | Used to resolve `pwsh` / `powershell.exe` / `cmd.exe` (Windows), `sh` (Unix), and any binaries invoked inside `Ctrl+R` commands (e.g., `jq`, `python`). |
| `TERM` / `COLORTERM` | Terminal color capability | Bubble Tea / Lip Gloss / Chroma (`terminal256`) rely on standard terminal capability variables on Unix and Virtual Terminal processing in Windows Terminal. |
| `NO_COLOR` | Disable ANSI colors | Honored by Lip Gloss / termenv when set in the environment. |
| `GOOS` / `GOARCH` / `CGO_ENABLED` | Build-time cross-compilation | Pure Go codebase (`CGO_ENABLED=0` works out of the box). |

---

## Available Commands & Build Workflows

| Command | Description |
| --- | --- |
| `.\rebuild.ps1` | Run `go vet`, `go test`, build stripped `gedit.exe`, and install to `%USERPROFILE%\.local\bin\gedit.exe`. |
| `.\rebuild.ps1 -SkipTests` | Fast rebuild + global install to `%USERPROFILE%\.local\bin\gedit.exe` without running tests. |
| `.\update.ps1` | Run `go vet`, `go test`, and build local `gedit.exe` (auto-updates `%USERPROFILE%\.local\bin\gedit.exe` if already present). |
| `.\update.ps1 -SkipTests -Install` | Fast local rebuild of `gedit.exe` skipping tests and installing to `%USERPROFILE%\.local\bin\gedit.exe`. |
| `go run . [file]` | Compile and launch `gedit-go` immediately from source. |
| `go build -o gedit.exe .` | Build the Windows executable (`gedit.exe`, ignored by `.gitignore`). |
| `go build -o gedit .` | Build the macOS/Linux executable (`gedit`, ignored by `.gitignore`). |
| `go build -ldflags="-s -w" -o gedit.exe .` | Build a stripped, smaller release binary without debug symbols. |
| `go test -v ./...` | Run the full unit test suite with verbose subtest output. |
| `go test -cover ./...` | Run tests and display statement coverage percentage. |
| `go test -race ./...` | Run tests with Go's race detector enabled (requires C compiler / CGO). |
| `go vet ./...` | Run Go static analyzer across all package files. |
| `gofmt -l .` | Check formatting compliance across all `.go` files. |
| `go mod tidy` | Prune unused or add missing module dependencies in `go.mod` / `go.sum`. |

---

## Testing

### Running Tests

```bash
# Run all tests with verbose output
go test -v ./...

# Run only built-in pipe transform tests
go test -v -run TestBuiltinTransforms ./...

# Run only preview rendering tests
go test -v -run "TestDetectBufferType|TestRender" ./...

# Run tests with code coverage summary
go test -cover ./...
```

Example passing output:

```text
=== RUN   TestIsBuiltinPipe
--- PASS: TestIsBuiltinPipe (0.00s)
=== RUN   TestBuiltinTransforms
--- PASS: TestBuiltinTransforms (0.00s)
...
=== RUN   TestRunShellPipe
--- PASS: TestRunShellPipe (2.32s)
=== RUN   TestDetectBufferType
--- PASS: TestDetectBufferType (0.00s)
=== RUN   TestRenderJSONPreview
--- PASS: TestRenderJSONPreview (0.01s)
=== RUN   TestRenderCSVPreview
--- PASS: TestRenderCSVPreview (0.00s)
=== RUN   TestRenderMarkdownPreview
--- PASS: TestRenderMarkdownPreview (0.00s)
=== RUN   TestRenderStatsPreview
--- PASS: TestRenderStatsPreview (0.00s)
PASS
ok      gedit-go        5.148s
```

### Test Suite Structure

```text
├── main_test.go
│   ├── TestCountWordsAndChars       # Empty, whitespace/newline, and Unicode rune counting
│   ├── TestViewShowsWordAndCharCounts # Status bar word/char rendering
│   ├── TestSaveAsWorkflow           # Ctrl+W prefill, empty validation, Esc cancel, nested path save
│   ├── TestGoToLineWorkflow         # Ctrl+G valid jump, invalid input, clamping, Esc cancel
│   ├── TestFindAndReplaceWorkflow   # Ctrl+H Tab switch, single replace, Ctrl+A replace all, Ctrl+Z undo
│   ├── TestHelpOverlayWorkflow      # F1 shortcuts/commands overlay & Esc close
│   └── TestLargePastePerformance    # 1,200-line (~60KB) paste under 2s with no 99-line cap
├── pipe_test.go
│   ├── TestIsBuiltinPipe       # Verifies :prefix detection
│   ├── TestBuiltinTransforms   # 22 table-driven cases covering all 18 :commands & error paths
│   └── TestRunShellPipe        # Stdin→stdout transform, exit code capture, and timeout (124)
└── preview_test.go
    ├── TestDetectBufferType    # Priority order: --ext > filename > JSON/CSV/Markdown/Diff/txt
    ├── TestRenderJSONPreview   # Valid objects/arrays + invalid JSON Ln/Col pointer
    ├── TestRenderCSVPreview    # Aligned table rendering + min/max/avg numeric stats
    ├── TestRenderMarkdownPreview # Headings, checkboxes, fenced code blocks
    └── TestRenderStatsPreview  # Go AST func/type outline extraction
```

### Writing New Unit Tests

When adding a new built-in `:transform` in `pipe.go`, add a table case in `pipe_test.go`:

```go
func TestCustomTransformExample(t *testing.T) {
	res := runBuiltinPipe(":sort", "c\na\nb\n")
	if res.err != nil {
		t.Fatalf("unexpected error: %v", res.err)
	}
	if res.output != "a\nb\nc\n" {
		t.Fatalf("got %q, want %q", res.output, "a\nb\nc\n")
	}
}
```

---

## Deployment & Distribution

Because `gedit-go` is a standalone, single-binary CLI/TUI tool with no backend services or deployment manifests (`Dockerfile`, `fly.toml`, etc.), distribution means compiling static binaries for target platforms.

### Automated GitHub Actions Release Workflow

`.github/workflows/release.yml` runs on every `v*` tag push (and via manual `workflow_dispatch`):

1. **`test` job**: Runs `go vet ./...` and `go test -v ./...` on both `ubuntu-latest` and `windows-latest`.
2. **`build` job**: Cross-compiles 6 static (`CGO_ENABLED=0`) stripped binaries (`windows/amd64`, `windows/arm64`, `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`).
3. **`release` job** *(on `v*` tags or manual runs with `tag` input)*: Generates `checksums.txt` (`sha256sum`) and publishes a GitHub Release with all binaries attached and auto-generated release notes.

To cut and publish a new release, use **either**:

- **Option A — Tag push:**
  ```bash
  git tag v0.1.0
  git push origin v0.1.0
  ```
- **Option B — Manual GitHub Actions run:** Open **Actions → Release Build → Run workflow**, enter a tag such as `v0.1.0` in the `tag` field, and run the workflow (leaving `tag` empty builds artifacts without publishing a Release).

### Release Builds & Cross-Compilation (Manual)

Because `gedit-go` uses pure Go (`tty_windows.go` and `tty_unix.go` use standard library `os` and `os/exec`), you can cross-compile for every platform with `CGO_ENABLED=0`:

**Windows (PowerShell):**

```powershell
$env:CGO_ENABLED = "0"

# Windows amd64
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o dist/gedit-windows-amd64.exe .

# Linux amd64
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o dist/gedit-linux-amd64 .

# macOS Apple Silicon (arm64)
$env:GOOS = "darwin"; $env:GOARCH = "arm64"
go build -trimpath -ldflags="-s -w" -o dist/gedit-darwin-arm64 .

# Generate SHA-256 checksums
Get-FileHash dist/* -Algorithm SHA256 | Format-Table Hash, Path -AutoSize
```

**macOS / Linux (Bash):**

```bash
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/gedit-windows-amd64.exe .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/gedit-linux-amd64 .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/gedit-darwin-arm64 .
sha256sum dist/* > dist/checksums.txt
```

### Installing System-Wide

- **Windows**: Place `gedit.exe` inside a directory on `%PATH%` (such as `%USERPROFILE%\.local\bin` or `C:\Tools`). `.\rebuild.ps1` installs directly to `%USERPROFILE%\.local\bin\gedit.exe`.
- **macOS / Linux**: Install to `/usr/local/bin/gedit` with executable permissions (`chmod +x`).

### Containerized Build (Docker)

If you want to distribute or run `gedit-go` inside a reproducible Linux container environment (for example, bundled with CLI pipe utilities like `jq`):

```dockerfile
FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gedit .

FROM alpine:3.21
RUN apk add --no-cache jq ncurses
COPY --from=builder /out/gedit /usr/local/bin/gedit
ENTRYPOINT ["gedit"]
```

Build and test interactively inside a container:

```bash
docker build -t gedit-go .
docker run --rm -it gedit-go
```

---

## Troubleshooting

### 1. Error Opening TTY in Piped Mode (`CONIN$` / `/dev/tty`)

**Error:** `Error opening TTY input for interactive mode: ...` or `Error opening TTY output for interactive mode: ...`

**Cause:** `gedit-go` was invoked with redirected `stdin` or `stdout` inside a non-interactive environment (such as a CI runner, cron job, or background task) that has no attached console/TTY.

**Solution:**
- Run `gedit-go` inside an interactive terminal session (Windows Terminal, PowerShell console, macOS Terminal, or Linux PTY).

### 2. Shell Pipe Timeout (`ERR (exit 124): command timed out`)

**Error:** Running an external command in `Ctrl+R` fails with `exit 124` after 15 seconds.

**Cause:** Either the command waited for interactive input, ran longer than `defaultShellTimeout` (`15s`), or `powershell.exe` cold-start + module loading exceeded 15 seconds on a heavily loaded Windows machine.

**Solution:**
1. Prefer built-in `:transforms` (`:sort`, `:grep`, `:json`, `:replace`, etc.) whenever possible—they execute instantaneously in-process.
2. Install PowerShell 7 (`pwsh`)—`tty_windows.go` automatically prefers `pwsh` over Windows PowerShell 5.1 (`powershell.exe`) when present on `PATH`.
3. Ensure your shell command reads from stdin (`$input` in PowerShell, stdin in `jq`/`findstr`) and terminates without waiting on prompts.

### 3. Garbled Colors or Box-Drawing Characters on Windows

**Cause:** Running inside legacy `conhost.exe` with an older code page instead of Windows Terminal.

**Solution:**
- Use **Windows Terminal** with a Nerd Font or Cascadia Mono/Code font for crisp box-drawing (`│`, `┌`, `└`), checkmarks (`☑`, `☐`), and 256-color Chroma themes.

### 4. Git CRLF Warnings (`LF will be replaced by CRLF`)

**Warning:** `warning: in the working copy of 'main.go', LF will be replaced by CRLF the next time Git touches it`

**Cause:** Windows Git `core.autocrlf=true` normalizing line endings in the index.

**Solution:** This is harmless—`gedit-go` internally normalizes `\r\n` to `\n` whenever reading files, `stdin`, or shell pipe outputs.

### 5. `Ctrl+R` External Command Not Found

**Error:** `ERR (exit 1)` with `is not recognized as an internal or external command` (Windows) or `command not found` (Unix).

**Solution:**
1. Verify the executable (e.g., `jq`) is installed and listed in your `PATH`:
   - Windows: `Get-Command jq`
   - Unix: `which jq`
2. Restart your terminal after updating `PATH`.

### 6. Invalid JSON Preview Pointer (`JSON INVALID at Ln X, Col Y`)

**Symptom:** `Ctrl+P` shows a red header with `>>>` highlighting a specific line.

**Solution:** Inspect the marked `Ln` and `Col` in Edit mode (`Esc`) for trailing commas, unquoted keys, or missing brackets, then press `Ctrl+P` again to verify `JSON VALID` or `Ctrl+R` → `:json` to auto-format.

---

## Contributing

1. Fork the repository and create a feature branch:
   ```bash
   git checkout -b feat/my-improvement
   ```
2. Keep edits focused and preserve existing behavior for both Windows (`tty_windows.go`) and Unix (`tty_unix.go`).
3. Add or update unit tests in `pipe_test.go` / `preview_test.go`.
4. Verify formatting, static analysis, tests, and build before committing:
   ```bash
   gofmt -l .
   go vet ./...
   go test -v ./...
   go build .
   ```
5. Open a pull request describing the change and test results.

---

## License

No `LICENSE` file is currently included in this repository. Add a `LICENSE` file (such as MIT or Apache-2.0) before public distribution if needed.
