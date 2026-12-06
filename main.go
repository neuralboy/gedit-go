package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)
type model struct {
	textarea    textarea.Model
	searchInput textinput.Model
	searching   bool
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

	if data, err := os.ReadFile(filename); err == nil {
		clean := strings.ReplaceAll(string(data), "\r\n", "\n")
		ta.SetValue(clean)
	}

	return model{
		textarea:    ta,
		searchInput: si,
		filename:    filename,
		status:      "Ctrl+S: Save  |  Ctrl+F: Find  |  Ctrl+Q: Quit",
	}
}

func (m model) Init() tea.Cmd {
	return textarea.Blink
}

// jumpToMatch finds the next occurrence of query (case-insensitive) and moves the cursor there.
func (m *model) jumpToMatch(query string) {
	if query == "" {
		return
	}

	content := m.textarea.Value()
	lines := strings.Split(content, "\n")
	lowerQuery := strings.ToLower(query)

	currLine := m.textarea.Line()
	currCol := m.textarea.LineInfo().CharOffset

	// Search from current position forward, wrapping around to the top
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
	// Move vertically to targetLine
	for m.textarea.Line() < targetLine {
		m.textarea.CursorDown()
	}
	for m.textarea.Line() > targetLine {
		m.textarea.CursorUp()
	}
	// Jump directly to the column on that line
	m.textarea.SetCursor(targetCol)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.textarea.SetWidth(msg.Width)
		m.textarea.SetHeight(max(1, msg.Height-2))
		m.searchInput.Width = max(10, msg.Width-10)

	case tea.KeyMsg:
		// Global shortcuts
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

		case tea.KeyCtrlF:
			m.searching = true
			m.textarea.Blur()
			m.searchInput.Focus()
			m.status = "Type to search • Enter: Next match • Esc: Back to editor"
			return m, textinput.Blink
		}

		// Handle keys while search bar is active
		if m.searching {
			switch msg.Type {
			case tea.KeyEsc:
				m.searching = false
				m.searchInput.Blur()
				m.textarea.Focus()
				m.status = "Ctrl+S: Save  |  Ctrl+F: Find  |  Ctrl+Q: Quit"
				return m, textarea.Blink

			case tea.KeyEnter:
				m.jumpToMatch(m.searchInput.Value())
				return m, nil
			}

			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}

		m.quitWarn = false
		m.status = "Ctrl+S: Save  |  Ctrl+F: Find  |  Ctrl+Q: Quit"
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

	statusBar := statusStyle.Render(
		fmt.Sprintf(" %s%s  |  Ln %d", m.filename, modFlag, m.textarea.Line()+1),
	)

	bottomBar := m.status
	if m.searching {
		bottomBar = m.searchInput.View()
	}

	return fmt.Sprintf("%s\n%s\n%s", m.textarea.View(), statusBar, bottomBar)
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
