package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alecthomas/chroma/v2/quick"
	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type model struct {
	textarea    textarea.Model
	searchInput textinput.Model
	preview     viewport.Model
	filepicker  filepicker.Model
	searching   bool
	previewing  bool
	pickingFile bool
	filename    string
	status      string
	dirty       bool
	quitWarn    bool
	width       int
	height      int
}

func initialModel(filename string) model {
	ta := textarea.New()
	ta.Placeholder = "Start typing..."
	ta.ShowLineNumbers = true
	ta.Focus()

	si := textinput.New()
	si.Placeholder = "Search text (Enter: next match, Esc: close)..."
	si.Prompt = "Find: "

	vp := viewport.New(80, 20)

	fp := filepicker.New()
	fp.ShowHidden = false
	fp.DirAllowed = false
	fp.FileAllowed = true
	if cwd, err := os.Getwd(); err == nil {
		fp.CurrentDirectory = cwd
	}

	if data, err := os.ReadFile(filename); err == nil {
		clean := strings.ReplaceAll(string(data), "\r\n", "\n")
		ta.SetValue(clean)
	}

	return model{
		textarea:    ta,
		searchInput: si,
		preview:     vp,
		filepicker:  fp,
		filename:    filename,
		status:      "Ctrl+S: Save | Ctrl+O: Open | Ctrl+F: Find | Ctrl+P: Preview | Ctrl+Q: Quit",
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, m.filepicker.Init())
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
	m.dirty = false
	m.quitWarn = false
	m.status = fmt.Sprintf("Opened %s (%d bytes)", filepath.Base(path), len(data))
}

func (m model) highlightCode() string {
	var buf bytes.Buffer
	lexer := strings.TrimPrefix(filepath.Ext(m.filename), ".")
	if lexer == "" {
		lexer = "plaintext"
	}

	err := quick.Highlight(&buf, m.textarea.Value(), lexer, "terminal256", "monokai")
	if err != nil {
		return m.textarea.Value()
	}
	return buf.String()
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

func (m model) defaultStatus() string {
	return "Ctrl+S: Save | Ctrl+O: Open | Ctrl+F: Find | Ctrl+P: Preview | Ctrl+Q: Quit"
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		bodyHeight := max(1, msg.Height-2)
		m.textarea.SetWidth(msg.Width)
		m.textarea.SetHeight(bodyHeight)
		m.preview.Width = msg.Width
		m.preview.Height = bodyHeight
		m.filepicker.SetHeight(max(1, bodyHeight-2))
		m.searchInput.Width = max(10, msg.Width-10)

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlQ:
			if m.dirty && !m.quitWarn {
				m.status = "Unsaved changes! Press Ctrl+Q again to quit."
				m.quitWarn = true
				return m, nil
			}
			return m, tea.Quit

		case tea.KeyCtrlS:
			err := os.WriteFile(m.filename, []byte(m.textarea.Value()), 0644)
			if err != nil {
				m.status = fmt.Sprintf("Error saving: %v", err)
			} else {
				m.dirty = false
				m.quitWarn = false
				m.status = fmt.Sprintf("Saved %d bytes to %s", len(m.textarea.Value()), m.filename)
			}
			return m, nil

		case tea.KeyCtrlO:
			m.pickingFile = !m.pickingFile
			m.searching = false
			m.previewing = false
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
			if m.previewing {
				m.textarea.Blur()
				m.preview.SetContent(m.highlightCode())
				m.preview.GotoTop()
				m.status = "SYNTAX PREVIEW (Up/Down/PgUp/PgDn to scroll • Ctrl+P or Esc to edit)"
			} else {
				m.textarea.Focus()
				m.status = m.defaultStatus()
				return m, textarea.Blink
			}
			return m, nil

		case tea.KeyCtrlF:
			m.previewing = false
			m.pickingFile = false
			m.searching = true
			m.textarea.Blur()
			m.searchInput.Focus()
			m.status = "Type to search • Enter: Next match • Esc: Back to editor"
			return m, textinput.Blink
		}

		// Controls when File Picker is open
		if m.pickingFile {
			if msg.Type == tea.KeyEsc {
				m.pickingFile = false
				m.textarea.Focus()
				m.status = m.defaultStatus()
				return m, textarea.Blink
			}
		}

		// Controls when Syntax Preview is open
		if m.previewing {
			if msg.Type == tea.KeyEsc {
				m.previewing = false
				m.textarea.Focus()
				m.status = m.defaultStatus()
				return m, textarea.Blink
			}
			m.preview, cmd = m.preview.Update(msg)
			return m, cmd
		}

		// Controls when Search bar is open
		if m.searching {
			switch msg.Type {
			case tea.KeyEsc:
				m.searching = false
				m.searchInput.Blur()
				m.textarea.Focus()
				m.status = m.defaultStatus()
				return m, textarea.Blink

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
	if m.previewing {
		modeLabel = "SYNTAX PREVIEW"
	} else if m.pickingFile {
		modeLabel = "OPEN FILE"
	}

	statusBar := statusStyle.Render(
		fmt.Sprintf(" [%s] %s%s  |  Ln %d", modeLabel, m.filename, modFlag, m.textarea.Line()+1),
	)

	var body string
	if m.pickingFile {
		header := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			Render(" Browse: " + m.filepicker.CurrentDirectory)
		body = header + "\n\n" + m.filepicker.View()
	} else if m.previewing {
		body = m.preview.View()
	} else {
		body = m.textarea.View()
	}

	bottomBar := m.status
	if m.searching {
		bottomBar = m.searchInput.View()
	}

	return fmt.Sprintf("%s\n%s\n%s", body, statusBar, bottomBar)
}

func main() {
	filename := "untitled.txt"
	if len(os.Args) > 1 {
		filename = os.Args[1]
	}

	p := tea.NewProgram(initialModel(filename), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
