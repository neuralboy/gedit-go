package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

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

type model struct {
	textarea    textarea.Model
	searchInput textinput.Model
	pipeInput   textinput.Model
	saveAsInput textinput.Model
	preview     viewport.Model
	filepicker  filepicker.Model

	searching   bool
	previewing  bool
	pickingFile bool
	piping      bool
	savingAs    bool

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
		textarea:    ta,
		searchInput: si,
		pipeInput:   pi,
		saveAsInput: sai,
		preview:     vp,
		filepicker:  fp,
		filename:    filename,
		explicitExt: explicitExt,
		fromStdin:   fromStdin,
		hasFile:     hasFile,
		pipedOut:    pipedOut,
		dirty:       fromStdin && initialContent != "",
	}
	m.status = m.defaultStatus()
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, m.filepicker.Init())
}

func (m model) defaultStatus() string {
	if m.pipedOut {
		return "Ctrl+D: Emit & Quit | Ctrl+W: Save As | Ctrl+R: Pipe | Ctrl+P: Preview | Ctrl+F: Find | Ctrl+C: Abort"
	}
	return "Ctrl+S: Save | Ctrl+W: Save As | Ctrl+O: Open | Ctrl+F: Find | Ctrl+R: Pipe | Ctrl+P: Preview | Ctrl+Q: Quit"
}

func countWordsAndChars(s string) (words, chars int) {
	return len(strings.Fields(s)), utf8.RuneCountInString(s)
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
	m.pipeInput.Blur()
	m.searchInput.Blur()
	m.saveAsInput.Blur()
	m.textarea.Focus()
	m.status = m.defaultStatus()
	return textarea.Blink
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
		if m.previewing {
			m.refreshPreview()
		}

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			if m.pipedOut {
				m.aborted = true
				m.emitStdout = false
				return m, tea.Quit
			}
			if m.piping || m.previewing || m.searching || m.pickingFile || m.savingAs {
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
			m.searching = false
			m.pickingFile = false
			m.previewing = false
			m.piping = false
			m.searchInput.Blur()
			m.pipeInput.Blur()
			m.textarea.Blur()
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
			m.pickingFile = !m.pickingFile
			m.searching = false
			m.previewing = false
			m.piping = false
			m.savingAs = false
			m.pipeInput.Blur()
			m.searchInput.Blur()
			m.saveAsInput.Blur()
			if m.pickingFile {
				m.textarea.Blur()
				m.status = "OPEN FILE: Up/Down: navigate • Right/Enter: open folder/file • Left: parent dir • Esc: cancel"
				return m, m.filepicker.Init()
			}
			m.textarea.Focus()
			m.status = m.defaultStatus()
			return m, textarea.Blink

		case tea.KeyCtrlP:
			m.previewing = !m.previewing
			m.searching = false
			m.pickingFile = false
			m.piping = false
			m.savingAs = false
			m.pipeInput.Blur()
			m.searchInput.Blur()
			m.saveAsInput.Blur()
			if m.previewing {
				m.textarea.Blur()
				m.refreshPreview()
				m.preview.GotoTop()
				m.status = "PREVIEW (Tab: switch mode • Up/Down/PgUp/PgDn: scroll • Ctrl+P or Esc: edit)"
				return m, nil
			}
			m.textarea.Focus()
			m.status = m.defaultStatus()
			return m, textarea.Blink

		case tea.KeyCtrlR:
			if m.piping {
				return m, m.exitOverlaysToEdit()
			}
			m.savingAs = false
			m.saveAsInput.Blur()
			m.enterPipeMode()
			return m, textinput.Blink

		case tea.KeyCtrlF:
			m.previewing = false
			m.pickingFile = false
			m.piping = false
			m.savingAs = false
			m.pipeInput.Blur()
			m.saveAsInput.Blur()
			m.searching = true
			m.textarea.Blur()
			m.searchInput.Focus()
			m.status = "Type to search • Enter: Next match • Esc: Back to editor"
			return m, textinput.Blink

		case tea.KeyCtrlZ:
			if !m.piping && !m.previewing && !m.searching && !m.pickingFile && !m.savingAs {
				if m.popUndo() {
					m.status = "Undid last bulk change"
				} else {
					m.status = "Nothing to undo"
				}
				return m, nil
			}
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

	prevVal := m.textarea.Value()
	m.textarea, cmd = m.textarea.Update(msg)
	if m.textarea.Value() != prevVal {
		m.dirty = true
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
	if m.piping {
		modeLabel = "PIPE WORKBENCH"
	} else if m.previewing {
		modeLabel = "PREVIEW: " + m.previewMode.String()
	} else if m.pickingFile {
		modeLabel = "OPEN FILE"
	} else if m.savingAs {
		modeLabel = "SAVE AS"
	}

	val := m.textarea.Value()
	bufType := strings.ToUpper(detectBufferType(m.filename, m.explicitExt, val))
	pipeBadge := ""
	if m.pipedOut {
		pipeBadge = " [PIPE OUT]"
	}
	words, chars := countWordsAndChars(val)

	statusBar := statusStyle.Render(
		fmt.Sprintf(" [%s] [%s]%s %s%s  |  Ln %d  |  %d words, %d chars", modeLabel, bufType, pipeBadge, m.filename, modFlag, m.textarea.Line()+1, words, chars),
	)

	var body string
	switch {
	case m.pickingFile:
		header := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			Render(" Browse: " + m.filepicker.CurrentDirectory)
		body = header + "\n\n" + m.filepicker.View()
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
