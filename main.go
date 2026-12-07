package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const maxUndoDepth = 50

type pipeResultMsg struct {
	seq int
	res pipeResult
}

type metricsRefreshMsg struct {
	seq int
}

type model struct {
	textarea         textarea.Model
	searchInput      textinput.Model
	pipeInput        textinput.Model
	saveAsInput      textinput.Model
	gotoInput        textinput.Model
	replaceFindInput textinput.Model
	replaceWithInput textinput.Model
	preview          viewport.Model
	filepicker       filepicker.Model

	searching   bool
	previewing  bool
	pickingFile bool
	piping      bool
	savingAs    bool
	goingToLine bool
	replacing   bool
	helping     bool

	replaceFocus int

	filename    string
	explicitExt string
	fromStdin   bool
	hasFile     bool
	pipedOut    bool
	emitStdout  bool
	aborted     bool

	status   string
	dirty    bool
	quitWarn bool
	width    int
	height   int

	cachedBufType string
	cachedWords   int
	cachedChars   int
	metricsSeq    int

	previewMode   previewMode
	previewHeader string

	pipeOutput    string
	pipeHasOutput bool
	pipeRanCmd    string
	pipeHeader    string
	pipeRunning   bool
	pipeSeq       int
	pipeHistory   []string
	pipeHistIdx   int

	undoStack []string
}

func initialModel(filename, initialContent, explicitExt string, fromStdin, hasFile, pipedOut bool) model {
	ta := textarea.New()
	ta.Placeholder = "Start typing..."
	ta.ShowLineNumbers = true
	ta.MaxHeight = 0
	ta.CharLimit = 0
	ta.Focus()

	si := textinput.New()
	si.Placeholder = "Search text (Enter: next match, Esc: close)..."
	si.Prompt = "Find: "

	pi := textinput.New()
	pi.Placeholder = ":sort, :json, :grep foo, or shell command (jq, Sort-Object)..."
	pi.Prompt = "Pipe | "

	sai := textinput.New()
	sai.Placeholder = "Enter file path to save as (Enter: save, Esc: cancel)..."
	sai.Prompt = "Save As: "

	gi := textinput.New()
	gi.Placeholder = "Line number (Enter: jump, Esc: cancel)..."
	gi.Prompt = "Go to line: "

	rfi := textinput.New()
	rfi.Placeholder = "text to find"
	rfi.Prompt = "Find: "

	rwi := textinput.New()
	rwi.Placeholder = "replacement"
	rwi.Prompt = "Replace: "

	vp := viewport.New(80, 20)

	fp := filepicker.New()
	fp.ShowHidden = false
	fp.DirAllowed = false
	fp.FileAllowed = true
	if cwd, err := os.Getwd(); err == nil {
		fp.CurrentDirectory = cwd
	}

	if fromStdin {
		ta.SetValue(strings.ReplaceAll(initialContent, "\r\n", "\n"))
	} else if hasFile {
		if data, err := os.ReadFile(filename); err == nil {
			clean := strings.ReplaceAll(string(data), "\r\n", "\n")
			ta.SetValue(clean)
		}
	}

	m := model{
		textarea:         ta,
		searchInput:      si,
		pipeInput:        pi,
		saveAsInput:      sai,
		gotoInput:        gi,
		replaceFindInput: rfi,
		replaceWithInput: rwi,
		preview:          vp,
		filepicker:       fp,
		filename:         filename,
		explicitExt:      explicitExt,
		fromStdin:        fromStdin,
		hasFile:          hasFile,
		pipedOut:         pipedOut,
		dirty:            fromStdin && initialContent != "",
	}
	m.status = m.defaultStatus()
	m.refreshMetricsNow()
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, m.filepicker.Init())
}

func (m model) defaultStatus() string {
	if m.pipedOut {
		return "^D Emit&Quit | ^S Save | ^W SaveAs | ^R Pipe | ^P Preview | ^G GoTo | F1 Help | ^C Abort"
	}
	return "^S Save | ^W SaveAs | ^F Find | ^H Replace | ^G GoTo | ^R Pipe | ^P Preview | F1 Help | ^Q Quit"
}

func countWordsAndChars(s string) (words, chars int) {
	return len(strings.Fields(s)), utf8.RuneCountInString(s)
}

func (m *model) refreshMetricsNow() {
	val := m.textarea.Value()
	m.cachedBufType = strings.ToUpper(detectBufferType(m.filename, m.explicitExt, val))
	m.cachedWords, m.cachedChars = countWordsAndChars(val)
}

func (m *model) scheduleMetricsRefresh() tea.Cmd {
	m.metricsSeq++
	seq := m.metricsSeq
	return tea.Tick(150*time.Millisecond, func(time.Time) tea.Msg {
		return metricsRefreshMsg{seq: seq}
	})
}

func isMutatingKey(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyRunes, tea.KeySpace, tea.KeyEnter, tea.KeyTab,
		tea.KeyBackspace, tea.KeyDelete, tea.KeyCtrlK, tea.KeyCtrlU:
		return true
	}
	return false
}

func (m *model) pasteText(text string) {
	clean := strings.ReplaceAll(text, "\r\n", "\n")
	clean = strings.ReplaceAll(clean, "\r", "\n")
	m.pushUndo()
	m.textarea.InsertString(clean)
	m.dirty = true
	m.quitWarn = false
	m.refreshMetricsNow()
	m.status = fmt.Sprintf("Pasted %d chars (Ctrl+Z to undo)", utf8.RuneCountInString(clean))
}

func helpOverlayText() string {
	return strings.TrimSpace(`GEDIT-GO KEYBOARD SHORTCUTS & COMMANDS

File & Editing:
  Ctrl+S            Save buffer to current file (or emit in pipe-out [stdin] mode)
  Ctrl+W            Save As (rename or save to a new path without restarting)
  Ctrl+O            Open file picker (Up/Down/Left/Right/Enter, Esc to cancel)
  Ctrl+V            Instant clipboard paste (supports large files & Ctrl+Z undo)
  Ctrl+Z            Undo last bulk paste, replace, or Pipe Workbench transform
  Ctrl+D            (Pipe-out mode) Emit edited buffer to stdout and exit
  Ctrl+Q            Quit editor (warns if unsaved edits or un-emitted pipe output)
  Ctrl+C            (Pipe-out mode) Abort with exit code 1; otherwise close overlay
  F1                Toggle this shortcuts & commands help screen

Navigation & Search:
  Ctrl+G            Go to Line (jump directly to line 1..N)
  Ctrl+F            Incremental Find (Enter: next match, Esc: close)
  Ctrl+H            Find & Replace (Tab: switch field, Enter: next, Ctrl+A: all)

Smart Preview (Ctrl+P):
  Ctrl+P            Toggle Smart Context-Aware Preview
  Tab               Cycle preview mode: SMART -> SYNTAX -> STATS
  Up/Down/PgUp/PgDn Scroll preview content

Pipe Workbench (Ctrl+R):
  Ctrl+R            Open interactive Pipe Workbench
  :sort / :rsort    Sort lines ascending / descending
  :uniq / :reverse  Deduplicate (first-seen order) / reverse line order
  :trim / :nonempty Trim line whitespace / drop blank lines
  :upper / :lower   Convert buffer to UPPERCASE / lowercase
  :numbers          Prefix lines with right-aligned line numbers
  :grep / :grepv    Keep or drop lines matching regex (case-insensitive)
  :replace <o> <n>  Replace all occurrences (supports quotes, \n, \t)
  :head [n]/:tail   Keep first or last n lines (default 10)
  :json / :minify   Pretty-print or compact JSON
  :keys / :wc       List sorted JSON keys / word, line, char, byte summary
  <shell cmd>       Run PowerShell/sh filter on stdin (Tab/Enter preview, 2nd Enter apply)`)
}

func (m *model) saveBufferTo(target string) error {
	dir := filepath.Dir(target)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(target, []byte(m.textarea.Value()), 0644); err != nil {
		return err
	}
	m.filename = target
	m.hasFile = true
	m.fromStdin = false
	m.dirty = false
	m.quitWarn = false
	m.refreshMetricsNow()
	return nil
}

func (m *model) pushUndo() {
	val := m.textarea.Value()
	if len(m.undoStack) > 0 && m.undoStack[len(m.undoStack)-1] == val {
		return
	}
	m.undoStack = append(m.undoStack, val)
	if len(m.undoStack) > maxUndoDepth {
		m.undoStack = m.undoStack[len(m.undoStack)-maxUndoDepth:]
	}
}

func (m *model) popUndo() bool {
	if len(m.undoStack) == 0 {
		return false
	}
	prev := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]
	m.textarea.SetValue(prev)
	m.dirty = true
	m.refreshMetricsNow()
	return true
}

func (m *model) loadFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		m.status = fmt.Sprintf("Error opening %s: %v", path, err)
		return
	}
	clean := strings.ReplaceAll(string(data), "\r\n", "\n")
	m.textarea.SetValue(clean)
	m.filename = path
	m.hasFile = true
	m.fromStdin = false
	m.dirty = false
	m.quitWarn = false
	m.undoStack = nil
	m.refreshMetricsNow()
	m.status = fmt.Sprintf("Opened %s (%d bytes)", filepath.Base(path), len(data))
}

func (m *model) refreshPreview() {
	bufType := detectBufferType(m.filename, m.explicitExt, m.textarea.Value())
	hdr, body := renderSmartPreview(m.textarea.Value(), m.filename, bufType, m.previewMode, m.width)
	m.previewHeader = hdr
	m.preview.SetContent(body)
}

func (m *model) applyPipeResult(res pipeResult) {
	if res.err != nil {
		m.pipeHasOutput = false
		m.pipeRanCmd = ""
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
		m.pipeHeader = errStyle.Render(fmt.Sprintf("ERR (exit %d • %s): %v", res.exitCode, res.duration.Round(1e6), res.err))
		var b strings.Builder
		if strings.TrimSpace(res.stderr) != "" {
			b.WriteString(res.stderr)
		}
		if strings.TrimSpace(res.output) != "" {
			if b.Len() > 0 {
				b.WriteString("\n--- stdout ---\n")
			}
			b.WriteString(res.output)
		}
		if b.Len() == 0 {
			b.WriteString(res.err.Error())
		}
		m.preview.SetContent(b.String())
		m.preview.GotoTop()
		return
	}

	m.pipeOutput = res.output
	m.pipeHasOutput = true
	m.pipeRanCmd = strings.TrimSpace(res.cmd)

	beforeLn, afterLn, _ := summarizeLineDiff(m.textarea.Value(), res.output)
	okStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	applyHint := "Enter again to apply"
	if res.isBuiltin {
		applyHint = "Enter to apply"
	}
	m.pipeHeader = okStyle.Render(
		fmt.Sprintf("OK • exit 0 • %d -> %d lines • %s • %s", beforeLn, afterLn, res.duration.Round(1e6), applyHint),
	)

	bufType := detectBufferType("", "", res.output)
	if bufType == "txt" && m.explicitExt != "" {
		bufType = normalizeTypeName(m.explicitExt)
	}
	if bufType != "txt" {
		m.preview.SetContent(highlightWithChroma(res.output, bufType))
	} else {
		m.preview.SetContent(res.output)
	}
	m.preview.GotoTop()
}

func (m *model) enterPipeMode() {
	m.piping = true
	m.searching = false
	m.pickingFile = false
	m.previewing = false
	m.savingAs = false
	m.goingToLine = false
	m.replacing = false
	m.helping = false
	m.searchInput.Blur()
	m.saveAsInput.Blur()
	m.gotoInput.Blur()
	m.replaceFindInput.Blur()
	m.replaceWithInput.Blur()
	m.textarea.Blur()
	m.pipeInput.Focus()
	m.pipeHistIdx = len(m.pipeHistory)
	m.status = "PIPE WORKBENCH • Enter: run/apply • Tab: preview • Up/Down: history • PgUp/PgDn: scroll • Esc: cancel"

	trimmed := strings.TrimSpace(m.pipeInput.Value())
	if trimmed == "" {
		hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
		m.pipeHeader = hdrStyle.Render("PIPE WORKBENCH • Type :cmd (instant) or shell command")
		m.preview.SetContent(builtinPipeHelp())
		m.preview.GotoTop()
	} else if isBuiltinPipe(trimmed) {
		m.applyPipeResult(runBuiltinPipe(trimmed, m.textarea.Value()))
	} else {
		hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
		m.pipeHeader = hdrStyle.Render("Shell command (Enter or Tab to preview • Enter again to apply)")
	}
}

func (m *model) exitOverlaysToEdit() tea.Cmd {
	m.piping = false
	m.previewing = false
	m.pickingFile = false
	m.searching = false
	m.savingAs = false
	m.goingToLine = false
	m.replacing = false
	m.helping = false
	m.pipeInput.Blur()
	m.searchInput.Blur()
	m.saveAsInput.Blur()
	m.gotoInput.Blur()
	m.replaceFindInput.Blur()
	m.replaceWithInput.Blur()
	m.textarea.Focus()
	m.status = m.defaultStatus()
	return textarea.Blink
}

func (m *model) anyOverlayActive() bool {
	return m.piping || m.previewing || m.pickingFile || m.searching ||
		m.savingAs || m.goingToLine || m.replacing || m.helping
}

func (m *model) closeOtherOverlays() {
	m.piping = false
	m.previewing = false
	m.pickingFile = false
	m.searching = false
	m.savingAs = false
	m.goingToLine = false
	m.replacing = false
	m.helping = false
	m.pipeInput.Blur()
	m.searchInput.Blur()
	m.saveAsInput.Blur()
	m.gotoInput.Blur()
	m.replaceFindInput.Blur()
	m.replaceWithInput.Blur()
	m.textarea.Blur()
}

func byteOffsetAt(content string, targetLine, targetCol int) int {
	if targetLine <= 0 && targetCol <= 0 {
		return 0
	}
	line := 0
	i := 0
	for i < len(content) && line < targetLine {
		if content[i] == '\n' {
			line++
		}
		i++
	}
	col := 0
	for i < len(content) && content[i] != '\n' && col < targetCol {
		_, size := utf8.DecodeRuneInString(content[i:])
		i += size
		col++
	}
	return i
}

func lineColAtByte(content string, bytePos int) (line, col int) {
	if bytePos > len(content) {
		bytePos = len(content)
	}
	for i := 0; i < bytePos; {
		if content[i] == '\n' {
			line++
			col = 0
			i++
			continue
		}
		_, size := utf8.DecodeRuneInString(content[i:])
		i += size
		col++
	}
	return line, col
}

func (m *model) replaceNext(find, repl string) {
	if find == "" {
		m.status = "Find text cannot be empty"
		return
	}
	content := m.textarea.Value()
	startByte := byteOffsetAt(content, m.textarea.Line(), m.textarea.LineInfo().CharOffset)
	matchByte := -1
	if idx := strings.Index(content[startByte:], find); idx != -1 {
		matchByte = startByte + idx
	} else if idx := strings.Index(content, find); idx != -1 {
		matchByte = idx
	}
	if matchByte == -1 {
		m.status = fmt.Sprintf("No matches found for '%s'", find)
		return
	}

	m.pushUndo()
	updated := content[:matchByte] + repl + content[matchByte+len(find):]
	m.textarea.SetValue(updated)
	newLine, newCol := lineColAtByte(updated, matchByte+len(repl))
	m.moveCursorTo(newLine, newCol)
	m.dirty = true
	m.quitWarn = false
	m.refreshMetricsNow()
	m.status = fmt.Sprintf("Replaced 1 match of '%s' (Enter: next • Ctrl+A: all • Ctrl+Z: undo)", find)
}

func (m *model) replaceAll(find, repl string) bool {
	if find == "" {
		m.status = "Find text cannot be empty"
		return false
	}
	content := m.textarea.Value()
	count := strings.Count(content, find)
	if count == 0 {
		m.status = fmt.Sprintf("No matches found for '%s'", find)
		return false
	}
	m.pushUndo()
	m.textarea.SetValue(strings.ReplaceAll(content, find, repl))
	m.dirty = true
	m.quitWarn = false
	m.refreshMetricsNow()
	m.status = fmt.Sprintf("Replaced %d occurrence(s) of '%s' (Ctrl+Z to undo)", count, find)
	return true
}

func runShellPipeCmd(seq int, cmdStr, input string) tea.Cmd {
	return func() tea.Msg {
		res := runShellPipe(context.Background(), cmdStr, input)
		return pipeResultMsg{seq: seq, res: res}
	}
}

func (m *model) jumpToMatch(query string) {
	if query == "" {
		return
	}

	content := m.textarea.Value()
	lines := strings.Split(content, "\n")
	lowerQuery := strings.ToLower(query)

	currLine := m.textarea.Line()
	currCol := m.textarea.LineInfo().CharOffset

	totalLines := len(lines)
	for offset := 0; offset <= totalLines; offset++ {
		lineIdx := (currLine + offset) % totalLines
		lineLower := strings.ToLower(lines[lineIdx])

		startCol := 0
		if offset == 0 {
			startCol = min(len(lineLower), currCol+1)
		}

		if idx := strings.Index(lineLower[startCol:], lowerQuery); idx != -1 {
			targetCol := startCol + idx
			m.moveCursorTo(lineIdx, targetCol)
			m.status = fmt.Sprintf("Found '%s' at Ln %d, Col %d (Enter: next, Esc: close)", query, lineIdx+1, targetCol+1)
			return
		}
	}

	m.status = fmt.Sprintf("No matches found for '%s'", query)
}

func (m *model) moveCursorTo(targetLine, targetCol int) {
	for m.textarea.Line() < targetLine {
		m.textarea.CursorDown()
	}
	for m.textarea.Line() > targetLine {
		m.textarea.CursorUp()
	}
	m.textarea.SetCursor(targetCol)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case metricsRefreshMsg:
		if msg.seq == m.metricsSeq {
			m.refreshMetricsNow()
		}
		return m, nil

	case pipeResultMsg:
		if msg.seq != m.pipeSeq {
			return m, nil
		}
		m.pipeRunning = false
		m.applyPipeResult(msg.res)
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		bodyHeight := max(1, msg.Height-2)
		m.textarea.SetWidth(msg.Width)
		m.textarea.SetHeight(bodyHeight)
		m.preview.Width = msg.Width
		m.preview.Height = max(1, bodyHeight-2)
		m.filepicker.SetHeight(max(1, bodyHeight-2))
		m.searchInput.Width = max(10, msg.Width-10)
		m.pipeInput.Width = max(10, msg.Width-10)
		m.saveAsInput.Width = max(10, msg.Width-12)
		m.gotoInput.Width = max(10, msg.Width-15)
		half := max(10, (msg.Width-24)/2)
		m.replaceFindInput.Width = half
		m.replaceWithInput.Width = half
		if m.previewing {
			m.refreshPreview()
		}

	case tea.KeyMsg:
		if !msg.Paste {
			switch msg.Type {
			case tea.KeyCtrlC:
				if m.pipedOut {
					m.aborted = true
					m.emitStdout = false
					return m, tea.Quit
				}
				if m.anyOverlayActive() {
					return m, m.exitOverlaysToEdit()
				}

			case tea.KeyCtrlD:
				if m.pipedOut {
					m.emitStdout = true
					return m, tea.Quit
				}

			case tea.KeyCtrlQ:
				if m.pipedOut {
					if !m.quitWarn {
						m.status = "Ctrl+D: Emit to stdout & quit | Ctrl+Q again: Quit without emitting"
						m.quitWarn = true
						return m, nil
					}
					m.emitStdout = false
					return m, tea.Quit
				}
				if m.dirty && !m.quitWarn {
					m.status = "Unsaved changes! Press Ctrl+Q again to quit."
					m.quitWarn = true
					return m, nil
				}
				return m, tea.Quit

			case tea.KeyCtrlS:
				if !m.hasFile && m.pipedOut {
					m.emitStdout = true
					return m, tea.Quit
				}
				target := m.filename
				if !m.hasFile {
					target = "untitled.txt"
				}
				if err := m.saveBufferTo(target); err != nil {
					m.status = fmt.Sprintf("Error saving: %v", err)
				} else {
					m.status = fmt.Sprintf("Saved %d bytes to %s", len(m.textarea.Value()), target)
				}
				return m, nil

			case tea.KeyCtrlW:
				if m.savingAs {
					return m, m.exitOverlaysToEdit()
				}
				m.closeOtherOverlays()
				m.savingAs = true
				prefill := "untitled.txt"
				if m.hasFile && m.filename != "" && m.filename != "[stdin]" {
					prefill = m.filename
				}
				m.saveAsInput.SetValue(prefill)
				m.saveAsInput.CursorEnd()
				m.saveAsInput.Focus()
				m.status = "Type new file path • Enter: Save • Esc: Cancel"
				return m, textinput.Blink

			case tea.KeyCtrlO:
				wasOpen := m.pickingFile
				if wasOpen {
					return m, m.exitOverlaysToEdit()
				}
				m.closeOtherOverlays()
				m.pickingFile = true
				m.status = "OPEN FILE: Up/Down: navigate • Right/Enter: open folder/file • Left: parent dir • Esc: cancel"
				return m, m.filepicker.Init()

			case tea.KeyCtrlP:
				if m.previewing {
					return m, m.exitOverlaysToEdit()
				}
				m.closeOtherOverlays()
				m.previewing = true
				m.refreshPreview()
				m.preview.GotoTop()
				m.status = "PREVIEW (Tab: switch mode • Up/Down/PgUp/PgDn: scroll • Ctrl+P or Esc: edit)"
				return m, nil

			case tea.KeyCtrlR:
				if m.piping {
					return m, m.exitOverlaysToEdit()
				}
				m.enterPipeMode()
				return m, textinput.Blink

			case tea.KeyCtrlF:
				m.closeOtherOverlays()
				m.searching = true
				m.searchInput.Focus()
				m.status = "Type to search • Enter: Next match • Esc: Back to editor"
				return m, textinput.Blink

			case tea.KeyCtrlG:
				if m.goingToLine {
					return m, m.exitOverlaysToEdit()
				}
				m.closeOtherOverlays()
				m.goingToLine = true
				m.gotoInput.SetValue("")
				m.gotoInput.Focus()
				m.status = fmt.Sprintf("Go to line (1-%d) • Enter: Jump • Esc: Cancel", max(1, m.textarea.LineCount()))
				return m, textinput.Blink

			case tea.KeyCtrlH:
				if m.replacing {
					return m, m.exitOverlaysToEdit()
				}
				m.closeOtherOverlays()
				m.replacing = true
				m.replaceFocus = 0
				if m.replaceFindInput.Value() == "" && m.searchInput.Value() != "" {
					m.replaceFindInput.SetValue(m.searchInput.Value())
				}
				m.replaceFindInput.CursorEnd()
				m.replaceFindInput.Focus()
				m.status = "FIND & REPLACE • Tab: switch field • Enter: replace next • Ctrl+A: replace all • Esc: close"
				return m, textinput.Blink

			case tea.KeyF1:
				if m.helping {
					return m, m.exitOverlaysToEdit()
				}
				m.closeOtherOverlays()
				m.helping = true
				m.preview.SetContent(helpOverlayText())
				m.preview.GotoTop()
				m.status = "HELP • Up/Down/PgUp/PgDn: scroll • F1 or Esc: back to editor"
				return m, nil

			case tea.KeyCtrlV:
				if !m.anyOverlayActive() {
					text, err := clipboard.ReadAll()
					if err != nil {
						m.status = fmt.Sprintf("Clipboard error: %v", err)
						return m, nil
					}
					m.pasteText(text)
					return m, nil
				}

			case tea.KeyCtrlZ:
				if !m.anyOverlayActive() {
					if m.popUndo() {
						m.status = "Undid last bulk change"
					} else {
						m.status = "Nothing to undo"
					}
					return m, nil
				}
			}
		}

		// Controls when Help overlay is open
		if m.helping {
			if msg.Type == tea.KeyEsc {
				return m, m.exitOverlaysToEdit()
			}
			m.preview, cmd = m.preview.Update(msg)
			return m, cmd
		}

		// Controls when Go to Line prompt is open
		if m.goingToLine {
			switch msg.Type {
			case tea.KeyEsc:
				return m, m.exitOverlaysToEdit()

			case tea.KeyEnter:
				raw := strings.TrimSpace(m.gotoInput.Value())
				lineNum, err := strconv.Atoi(raw)
				if err != nil || lineNum < 1 {
					m.status = fmt.Sprintf("Invalid line number %q (enter 1-%d)", raw, max(1, m.textarea.LineCount()))
					return m, nil
				}
				maxLines := max(1, m.textarea.LineCount())
				if lineNum > maxLines {
					lineNum = maxLines
				}
				m.moveCursorTo(lineNum-1, 0)
				blinkCmd := m.exitOverlaysToEdit()
				m.status = fmt.Sprintf("Jumped to line %d", lineNum)
				return m, blinkCmd
			}

			m.gotoInput, cmd = m.gotoInput.Update(msg)
			return m, cmd
		}

		// Controls when Find & Replace bar is open
		if m.replacing {
			switch msg.Type {
			case tea.KeyEsc:
				return m, m.exitOverlaysToEdit()

			case tea.KeyTab, tea.KeyShiftTab:
				if m.replaceFocus == 0 {
					m.replaceFocus = 1
					m.replaceFindInput.Blur()
					m.replaceWithInput.Focus()
				} else {
					m.replaceFocus = 0
					m.replaceWithInput.Blur()
					m.replaceFindInput.Focus()
				}
				return m, textinput.Blink

			case tea.KeyEnter:
				m.replaceNext(m.replaceFindInput.Value(), m.replaceWithInput.Value())
				return m, nil

			case tea.KeyCtrlA:
				findVal := m.replaceFindInput.Value()
				replVal := m.replaceWithInput.Value()
				if m.replaceAll(findVal, replVal) {
					statusMsg := m.status
					blinkCmd := m.exitOverlaysToEdit()
					m.status = statusMsg
					return m, blinkCmd
				}
				return m, nil
			}

			if m.replaceFocus == 0 {
				m.replaceFindInput, cmd = m.replaceFindInput.Update(msg)
			} else {
				m.replaceWithInput, cmd = m.replaceWithInput.Update(msg)
			}
			return m, cmd
		}

		// Controls when File Picker is open
		if m.pickingFile {
			if msg.Type == tea.KeyEsc {
				return m, m.exitOverlaysToEdit()
			}
		}

		// Controls when Smart Preview is open
		if m.previewing {
			switch msg.Type {
			case tea.KeyEsc:
				return m, m.exitOverlaysToEdit()
			case tea.KeyTab:
				m.previewMode = m.previewMode.Next()
				m.refreshPreview()
				m.preview.GotoTop()
				return m, nil
			}
			m.preview, cmd = m.preview.Update(msg)
			return m, cmd
		}

		// Controls when Pipe Workbench is open
		if m.piping {
			switch msg.Type {
			case tea.KeyEsc:
				return m, m.exitOverlaysToEdit()

			case tea.KeyPgUp, tea.KeyPgDown:
				m.preview, cmd = m.preview.Update(msg)
				return m, cmd

			case tea.KeyUp:
				if len(m.pipeHistory) > 0 && m.pipeHistIdx > 0 {
					m.pipeHistIdx--
					m.pipeInput.SetValue(m.pipeHistory[m.pipeHistIdx])
					m.pipeInput.CursorEnd()
					m.pipeHasOutput = false
					m.pipeRanCmd = ""
					trimmed := strings.TrimSpace(m.pipeInput.Value())
					if isBuiltinPipe(trimmed) {
						m.applyPipeResult(runBuiltinPipe(trimmed, m.textarea.Value()))
					}
				}
				return m, nil

			case tea.KeyDown:
				if len(m.pipeHistory) > 0 && m.pipeHistIdx < len(m.pipeHistory) {
					m.pipeHistIdx++
					if m.pipeHistIdx == len(m.pipeHistory) {
						m.pipeInput.SetValue("")
					} else {
						m.pipeInput.SetValue(m.pipeHistory[m.pipeHistIdx])
						m.pipeInput.CursorEnd()
					}
					m.pipeHasOutput = false
					m.pipeRanCmd = ""
					trimmed := strings.TrimSpace(m.pipeInput.Value())
					if trimmed == "" {
						hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
						m.pipeHeader = hdrStyle.Render("PIPE WORKBENCH • Type :cmd (instant) or shell command")
						m.preview.SetContent(builtinPipeHelp())
					} else if isBuiltinPipe(trimmed) {
						m.applyPipeResult(runBuiltinPipe(trimmed, m.textarea.Value()))
					}
				}
				return m, nil

			case tea.KeyTab:
				cmdStr := strings.TrimSpace(m.pipeInput.Value())
				if cmdStr == "" {
					return m, nil
				}
				if isBuiltinPipe(cmdStr) {
					m.applyPipeResult(runBuiltinPipe(cmdStr, m.textarea.Value()))
					return m, nil
				}
				m.pipeSeq++
				m.pipeRunning = true
				m.pipeHasOutput = false
				m.pipeRanCmd = ""
				runStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Bold(true)
				m.pipeHeader = runStyle.Render("Running: " + cmdStr + " ...")
				return m, runShellPipeCmd(m.pipeSeq, cmdStr, m.textarea.Value())

			case tea.KeyEnter:
				cmdStr := strings.TrimSpace(m.pipeInput.Value())
				if cmdStr == "" {
					return m, nil
				}
				if m.pipeHasOutput && m.pipeRanCmd == cmdStr {
					m.pushUndo()
					m.textarea.SetValue(m.pipeOutput)
					m.dirty = true
					m.quitWarn = false
					m.refreshMetricsNow()
					if len(m.pipeHistory) == 0 || m.pipeHistory[len(m.pipeHistory)-1] != cmdStr {
						m.pipeHistory = append(m.pipeHistory, cmdStr)
					}
					blinkCmd := m.exitOverlaysToEdit()
					m.status = fmt.Sprintf("Applied pipe: %s (Ctrl+Z to undo)", cmdStr)
					return m, blinkCmd
				}
				if isBuiltinPipe(cmdStr) {
					m.applyPipeResult(runBuiltinPipe(cmdStr, m.textarea.Value()))
					return m, nil
				}
				m.pipeSeq++
				m.pipeRunning = true
				m.pipeHasOutput = false
				m.pipeRanCmd = ""
				runStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Bold(true)
				m.pipeHeader = runStyle.Render("Running: " + cmdStr + " ...")
				return m, runShellPipeCmd(m.pipeSeq, cmdStr, m.textarea.Value())
			}

			prevVal := m.pipeInput.Value()
			m.pipeInput, cmd = m.pipeInput.Update(msg)
			newVal := m.pipeInput.Value()
			if newVal != prevVal {
				m.pipeHasOutput = false
				m.pipeRanCmd = ""
				trimmed := strings.TrimSpace(newVal)
				if trimmed == "" {
					hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
					m.pipeHeader = hdrStyle.Render("PIPE WORKBENCH • Type :cmd (instant) or shell command")
					m.preview.SetContent(builtinPipeHelp())
					m.preview.GotoTop()
				} else if isBuiltinPipe(trimmed) {
					m.applyPipeResult(runBuiltinPipe(trimmed, m.textarea.Value()))
				} else {
					hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
					m.pipeHeader = hdrStyle.Render("Shell command (Enter or Tab to preview • Enter again to apply)")
				}
			}
			return m, cmd
		}

		// Controls when Save As prompt is open
		if m.savingAs {
			switch msg.Type {
			case tea.KeyEsc:
				return m, m.exitOverlaysToEdit()

			case tea.KeyEnter:
				target := strings.TrimSpace(m.saveAsInput.Value())
				if target == "" {
					m.status = "Save As error: file path cannot be empty"
					return m, nil
				}
				if err := m.saveBufferTo(target); err != nil {
					m.status = fmt.Sprintf("Error saving %s: %v", target, err)
					return m, nil
				}
				blinkCmd := m.exitOverlaysToEdit()
				m.status = fmt.Sprintf("Saved %d bytes to %s", len(m.textarea.Value()), target)
				return m, blinkCmd
			}

			m.saveAsInput, cmd = m.saveAsInput.Update(msg)
			return m, cmd
		}

		// Controls when Search bar is open
		if m.searching {
			switch msg.Type {
			case tea.KeyEsc:
				return m, m.exitOverlaysToEdit()

			case tea.KeyEnter:
				m.jumpToMatch(m.searchInput.Value())
				return m, nil
			}

			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}

		if !m.pickingFile {
			m.quitWarn = false
			m.status = m.defaultStatus()
		}
	}

	// Route directory-reading messages and keystrokes to filepicker when active
	if m.pickingFile {
		m.filepicker, cmd = m.filepicker.Update(msg)
		if didSelect, path := m.filepicker.DidSelectFile(msg); didSelect {
			m.pickingFile = false
			m.loadFile(path)
			m.textarea.Focus()
			return m, textarea.Blink
		}
		return m, cmd
	}

	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.Paste && keyMsg.Type == tea.KeyRunes && len(keyMsg.Runes) > 0 {
		m.pasteText(string(keyMsg.Runes))
		return m, nil
	}

	prevLen := m.textarea.Length()
	prevLines := m.textarea.LineCount()
	m.textarea, cmd = m.textarea.Update(msg)
	if m.textarea.Length() != prevLen || m.textarea.LineCount() != prevLines {
		m.dirty = true
		return m, tea.Batch(cmd, m.scheduleMetricsRefresh())
	}
	if keyMsg, ok := msg.(tea.KeyMsg); ok && isMutatingKey(keyMsg) {
		m.dirty = true
		return m, tea.Batch(cmd, m.scheduleMetricsRefresh())
	}

	return m, cmd
}

func (m model) View() string {
	statusStyle := lipgloss.NewStyle().
		Reverse(true).
		Width(m.width)

	modFlag := ""
	if m.dirty {
		modFlag = " [modified]"
	}

	modeLabel := "EDIT"
	if m.helping {
		modeLabel = "HELP"
	} else if m.piping {
		modeLabel = "PIPE WORKBENCH"
	} else if m.previewing {
		modeLabel = "PREVIEW: " + m.previewMode.String()
	} else if m.pickingFile {
		modeLabel = "OPEN FILE"
	} else if m.savingAs {
		modeLabel = "SAVE AS"
	} else if m.goingToLine {
		modeLabel = "GO TO LINE"
	} else if m.replacing {
		modeLabel = "FIND & REPLACE"
	}

	bufType := m.cachedBufType
	if bufType == "" {
		bufType = "TXT"
	}
	pipeBadge := ""
	if m.pipedOut {
		pipeBadge = " [PIPE OUT]"
	}

	statusBar := statusStyle.Render(
		fmt.Sprintf(" [%s] [%s]%s %s%s  |  Ln %d  |  %d words, %d chars", modeLabel, bufType, pipeBadge, m.filename, modFlag, m.textarea.Line()+1, m.cachedWords, m.cachedChars),
	)

	var body string
	switch {
	case m.pickingFile:
		header := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			Render(" Browse: " + m.filepicker.CurrentDirectory)
		body = header + "\n\n" + m.filepicker.View()
	case m.helping:
		header := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39")).
			Render(" KEYBOARD SHORTCUTS & PIPE COMMANDS")
		body = header + "\n\n" + m.preview.View()
	case m.piping:
		body = " " + m.pipeHeader + "\n\n" + m.preview.View()
	case m.previewing:
		body = " " + m.previewHeader + "\n\n" + m.preview.View()
	default:
		body = m.textarea.View()
	}

	bottomBar := m.status
	if m.searching {
		bottomBar = m.searchInput.View()
	} else if m.piping {
		bottomBar = m.pipeInput.View()
	} else if m.savingAs {
		bottomBar = m.saveAsInput.View()
	} else if m.goingToLine {
		bottomBar = m.gotoInput.View()
	} else if m.replacing {
		bottomBar = m.replaceFindInput.View() + "  " + m.replaceWithInput.View()
	}

	return fmt.Sprintf("%s\n%s\n%s", body, statusBar, bottomBar)
}

func main() {
	forceStdout := flag.Bool("stdout", false, "emit edited buffer to stdout on exit (Ctrl+D)")
	extFlag := flag.String("ext", "", "override file type for syntax/smart preview (e.g. json, csv, md, go)")
	flag.Parse()

	stdinStat, stdinErr := os.Stdin.Stat()
	stdinPiped := stdinErr == nil && (stdinStat.Mode()&os.ModeCharDevice) == 0

	stdoutStat, stdoutErr := os.Stdout.Stat()
	stdoutPiped := stdoutErr == nil && (stdoutStat.Mode()&os.ModeCharDevice) == 0
	pipedOut := stdoutPiped || *forceStdout

	var initialContent string
	if stdinPiped {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading stdin: %v\n", err)
			os.Exit(1)
		}
		initialContent = strings.ReplaceAll(string(data), "\r\n", "\n")
	}

	var filename string
	var hasFile bool
	if flag.NArg() > 0 {
		filename = flag.Arg(0)
		hasFile = true
	} else if stdinPiped {
		filename = "[stdin]"
		hasFile = false
	} else {
		filename = "untitled.txt"
		hasFile = true
	}

	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if stdinPiped {
		ttyIn, err := openTTYInput()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening TTY input for interactive mode: %v\n", err)
			os.Exit(1)
		}
		defer ttyIn.Close()
		opts = append(opts, tea.WithInput(ttyIn))
	}
	if stdoutPiped {
		ttyOut, err := openTTYOutput()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening TTY output for interactive mode: %v\n", err)
			os.Exit(1)
		}
		defer ttyOut.Close()
		opts = append(opts, tea.WithOutput(ttyOut))
	}

	p := tea.NewProgram(
		initialModel(filename, initialContent, *extFlag, stdinPiped, hasFile, pipedOut),
		opts...,
	)
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if fm, ok := finalModel.(model); ok {
		if fm.aborted {
			os.Exit(1)
		}
		if fm.emitStdout {
			fmt.Fprint(os.Stdout, fm.textarea.Value())
		}
	}
}
