package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCountWordsAndChars(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantWords int
		wantChars int
	}{
		{name: "empty", input: "", wantWords: 0, wantChars: 0},
		{name: "whitespace and newlines", input: "  hello\tworld \nfoo  ", wantWords: 3, wantChars: 20},
		{name: "unicode runes", input: "hi 🚀", wantWords: 2, wantChars: 4},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			words, chars := countWordsAndChars(tc.input)
			if words != tc.wantWords || chars != tc.wantChars {
				t.Fatalf("countWordsAndChars(%q) = (%d, %d), want (%d, %d)",
					tc.input, words, chars, tc.wantWords, tc.wantChars)
			}
		})
	}
}

func TestViewShowsWordAndCharCounts(t *testing.T) {
	m := initialModel("notes.txt", "hello world test", "", true, true, false)
	m.width = 120
	m.height = 30

	view := m.View()
	if !strings.Contains(view, "3 words, 16 chars") {
		t.Fatalf("expected status bar to show %q, got:\n%s", "3 words, 16 chars", view)
	}
}

func TestSaveAsWorkflow(t *testing.T) {
	m := initialModel("original.txt", "saved body", "", true, true, false)
	m.width = 120
	m.height = 30

	// Open Save As prompt via Ctrl+W
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	m = next.(model)
	if !m.savingAs {
		t.Fatal("expected savingAs to be true after Ctrl+W")
	}
	if m.saveAsInput.Value() != "original.txt" {
		t.Fatalf("expected saveAsInput prefill %q, got %q", "original.txt", m.saveAsInput.Value())
	}
	if !strings.Contains(m.View(), "[SAVE AS]") {
		t.Fatal("expected [SAVE AS] mode badge in View()")
	}

	// Empty path should stay in Save As mode with error status
	m.saveAsInput.SetValue("   ")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if !m.savingAs {
		t.Fatal("expected savingAs to remain true on empty path")
	}
	if !strings.Contains(strings.ToLower(m.status), "empty") {
		t.Fatalf("expected empty-path error status, got %q", m.status)
	}

	// Esc cancels Save As cleanly
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.savingAs {
		t.Fatal("expected savingAs to be false after Esc")
	}

	// Re-open with Ctrl+W and save to nested temp path
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	m = next.(model)
	target := filepath.Join(t.TempDir(), "sub", "renamed.txt")
	m.saveAsInput.SetValue(target)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.savingAs {
		t.Fatalf("expected savingAs to close after save, status=%q", m.status)
	}
	if m.filename != target {
		t.Fatalf("expected filename %q, got %q", target, m.filename)
	}
	if !m.hasFile || m.dirty {
		t.Fatalf("expected hasFile=true and dirty=false, got hasFile=%v dirty=%v", m.hasFile, m.dirty)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("failed reading saved file %q: %v", target, err)
	}
	if string(data) != "saved body" {
		t.Fatalf("saved file content = %q, want %q", string(data), "saved body")
	}
}
