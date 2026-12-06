package main

import (
	"fmt"
	"os"
	"strings"

	"https://github.com"
	tea "https://github.com"
	"https://github.com"
)

type model struct {
	textarea textarea.Model
	filename string
	status   string
	dirty    bool
	quitWarn bool
	width    int
	height   int
}

func initialModel(filename string) model {
	ta := textarea.New()
	ta.Placeholder = "Start typing..."
	ta.ShowLineNumbers = true
	ta.Focus()

	// Load existing file if present
	if data, err := os.ReadFile(filename); err == nil {
		// Normalize Windows CRLF to LF for smooth editing
		clean := strings.ReplaceAll(string(data), "\r\n", "\n")
		ta.SetValue(clean)
	}

	return model{
		textarea: ta,
		filename: filename,
		status:   "Ctrl+S: Save  |  Ctrl+Q: Quit",
	}
}

func (m model) Init() tea.Cmd {
	return textarea.Blink
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Reserve 2 rows at the bottom for status and help bars
		m.textarea.SetWidth(msg.Width)
		m.textarea.SetHeight(max(1, msg.Height-2))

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
		}

		// Reset quit warning on any other key press
		m.quitWarn = false
		m.status = "Ctrl+S: Save  |  Ctrl+Q: Quit"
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

	return fmt.Sprintf("%s\n%s\n%s", m.textarea.View(), statusBar, m.status)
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
