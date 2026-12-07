package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestGoToLineWorkflow(t *testing.T) {
	m := initialModel("lines.txt", "one\ntwo\nthree\nfour\nfive", "", true, true, false)
	m.width = 120
	m.height = 30

	// Open Go to Line via Ctrl+G
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlG})
	m = next.(model)
	if !m.goingToLine {
		t.Fatal("expected goingToLine to be true after Ctrl+G")
	}
	if !strings.Contains(m.View(), "[GO TO LINE]") {
		t.Fatal("expected [GO TO LINE] mode badge in View()")
	}

	// Invalid input stays in prompt
	m.gotoInput.SetValue("abc")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if !m.goingToLine {
		t.Fatal("expected goingToLine to remain true on invalid line number")
	}

	// Valid line jump
	m.gotoInput.SetValue("3")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.goingToLine {
		t.Fatal("expected goingToLine to close after valid jump")
	}
	if m.textarea.Line() != 2 {
		t.Fatalf("expected 0-based line 2 (Ln 3), got %d", m.textarea.Line())
	}

	// Out-of-range line clamps to last line
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlG})
	m = next.(model)
	m.gotoInput.SetValue("999")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.textarea.Line() != 4 {
		t.Fatalf("expected clamped line 4 (Ln 5), got %d", m.textarea.Line())
	}

	// Esc cancels cleanly
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlG})
	m = next.(model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.goingToLine {
		t.Fatal("expected goingToLine to be false after Esc")
	}
}

func TestFindAndReplaceWorkflow(t *testing.T) {
	m := initialModel("replace.txt", "foo one\nfoo two\nfoo three", "", true, true, false)
	m.width = 120
	m.height = 30
	m.moveCursorTo(0, 0)

	// Open Find & Replace via Ctrl+H
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	m = next.(model)
	if !m.replacing || m.replaceFocus != 0 {
		t.Fatalf("expected replacing=true and replaceFocus=0, got replacing=%v focus=%d", m.replacing, m.replaceFocus)
	}
	if !strings.Contains(m.View(), "[FIND & REPLACE]") {
		t.Fatal("expected [FIND & REPLACE] mode badge in View()")
	}

	m.replaceFindInput.SetValue("foo")
	// Tab switches to Replace input
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(model)
	if m.replaceFocus != 1 {
		t.Fatalf("expected replaceFocus=1 after Tab, got %d", m.replaceFocus)
	}
	m.replaceWithInput.SetValue("bar")

	// Enter replaces only the next occurrence
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if got := m.textarea.Value(); got != "bar one\nfoo two\nfoo three" {
		t.Fatalf("after single replace got %q", got)
	}

	// Ctrl+A replaces all remaining occurrences and closes overlay
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	m = next.(model)
	if m.replacing {
		t.Fatal("expected replacing to close after Ctrl+A replace all")
	}
	if got := m.textarea.Value(); got != "bar one\nbar two\nbar three" {
		t.Fatalf("after replace all got %q", got)
	}

	// Ctrl+Z undoes replace all
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = next.(model)
	if got := m.textarea.Value(); got != "bar one\nfoo two\nfoo three" {
		t.Fatalf("after Ctrl+Z undo got %q", got)
	}
}

func TestHelpOverlayWorkflow(t *testing.T) {
	m := initialModel("notes.txt", "hello", "", true, true, false)
	m.width = 120
	m.height = 30

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyF1})
	m = next.(model)
	if !m.helping {
		t.Fatal("expected helping=true after F1")
	}
	view := m.View()
	if !strings.Contains(view, "[HELP]") {
		t.Fatal("expected [HELP] badge in View()")
	}
	for _, needle := range []string{"Ctrl+S", "Ctrl+W", "Ctrl+V", "Ctrl+G", "Ctrl+H"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("expected help overlay to document %s", needle)
		}
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.helping {
		t.Fatal("expected helping=false after Esc")
	}
}

func TestLargePastePerformance(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 1200; i++ {
		fmt.Fprintf(&b, "line %04d sample clipboard payload text for performance check\n", i+1)
	}
	largeText := b.String()

	m := initialModel("paste.txt", "", "", false, true, false)
	m.width = 120
	m.height = 30

	start := time.Now()
	next, _ := m.Update(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune(largeText),
		Paste: true,
	})
	elapsed := time.Since(start)
	m = next.(model)

	if elapsed >= 2*time.Second {
		t.Fatalf("large paste took too long: %v (want < 2s)", elapsed)
	}
	if m.textarea.LineCount() < 1200 {
		t.Fatalf("expected >= 1200 lines (no 99-line cap), got %d", m.textarea.LineCount())
	}
	wantWords, wantChars := countWordsAndChars(largeText)
	if m.cachedWords != wantWords || m.cachedChars != wantChars {
		t.Fatalf("cached metrics = (%d, %d), want (%d, %d)", m.cachedWords, m.cachedChars, wantWords, wantChars)
	}
	// Verify View() renders fast using cached metrics
	if !strings.Contains(m.View(), fmt.Sprintf("%d words, %d chars", wantWords, wantChars)) {
		t.Fatal("expected View() status bar to include pasted word and char counts")
	}
}
