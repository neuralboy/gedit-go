package main

import (
	"strings"
	"testing"
)

func TestDetectBufferType(t *testing.T) {
	if got := detectBufferType("notes.txt", "json", "plain"); got != "json" {
		t.Fatalf("explicit ext should win, got %q", got)
	}
	if got := detectBufferType("data.csv", "", "plain"); got != "csv" {
		t.Fatalf("filename ext should win over content, got %q", got)
	}
	if got := detectBufferType("[stdin]", "", `{"a": 1, "b": [2, 3]}`); got != "json" {
		t.Fatalf("expected json detection, got %q", got)
	}
	if got := detectBufferType("[stdin]", "", "name,age\nAlice,30\nBob,25\n"); got != "csv" {
		t.Fatalf("expected csv detection, got %q", got)
	}
	if got := detectBufferType("[stdin]", "", "# Title\n\n- item 1\n- item 2\n"); got != "md" {
		t.Fatalf("expected markdown detection, got %q", got)
	}
	if got := detectBufferType("[stdin]", "", "diff --git a/foo.go b/foo.go\n--- a/foo.go\n+++ b/foo.go\n@@ -1 +1 @@\n-old\n+new\n"); got != "diff" {
		t.Fatalf("expected diff detection, got %q", got)
	}
	if got := detectBufferType("[stdin]", "", "just some plain words"); got != "txt" {
		t.Fatalf("expected txt fallback, got %q", got)
	}
}

func TestRenderJSONPreview(t *testing.T) {
	hdr, body := renderJSONPreview(`{"name":"gedit","count":2}`, 80)
	if !strings.Contains(hdr, "JSON VALID") || !strings.Contains(hdr, "Object (2 keys)") {
		t.Fatalf("unexpected valid JSON header: %q", hdr)
	}
	if !strings.Contains(body, "gedit") {
		t.Fatalf("expected formatted JSON body to contain content, got %q", body)
	}

	hdrArr, _ := renderJSONPreview(`[1, 2, 3]`, 80)
	if !strings.Contains(hdrArr, "Array (3 items)") {
		t.Fatalf("unexpected array JSON header: %q", hdrArr)
	}

	badJSON := "{\n  \"a\": 1,\n  \"b\": ,\n  \"c\": 3\n}"
	badHdr, badBody := renderJSONPreview(badJSON, 80)
	if !strings.Contains(badHdr, "JSON INVALID at Ln 3, Col 8") {
		t.Fatalf("expected Ln 3, Col 8 error pointer, got %q", badHdr)
	}
	if !strings.Contains(badBody, ">>> 3 |") {
		t.Fatalf("expected offending line marker in body, got %q", badBody)
	}
}

func TestRenderCSVPreview(t *testing.T) {
	csvData := "name,score\nAlice,10\nBob,20\nCarol,30\n"
	hdr, body := renderCSVPreview(csvData, ',', 80)
	if !strings.Contains(hdr, "CSV TABLE") || !strings.Contains(hdr, "3 rows × 2 cols") {
		t.Fatalf("unexpected CSV header: %q", hdr)
	}
	if !strings.Contains(body, "Alice") || !strings.Contains(body, "Column Stats") {
		t.Fatalf("expected aligned rows and Column Stats, got %q", body)
	}
	if !strings.Contains(body, "min=10") || !strings.Contains(body, "max=30") || !strings.Contains(body, "avg=20.00") {
		t.Fatalf("expected numeric stats min=10 max=30 avg=20.00, got %q", body)
	}
}

func TestRenderMarkdownPreview(t *testing.T) {
	md := "# Heading\n- [x] done\n- [ ] todo\n```go\nfunc hi() {}\n```\n"
	hdr, body := renderMarkdownPreview(md, 80)
	if !strings.Contains(hdr, "MARKDOWN PREVIEW") {
		t.Fatalf("unexpected markdown header: %q", hdr)
	}
	if !strings.Contains(body, "☑ done") || !strings.Contains(body, "☐ todo") || !strings.Contains(body, "┌─ go") {
		t.Fatalf("expected rendered checkboxes and code fence, got %q", body)
	}
}

func TestRenderStatsPreview(t *testing.T) {
	goSrc := "package demo\n\ntype Config struct{}\n\nfunc Run() {}\n"
	hdr, body := renderStatsPreview(goSrc, "demo.go", "go", 80)
	if !strings.Contains(hdr, "STATS & OUTLINE") || !strings.Contains(hdr, "GO") {
		t.Fatalf("unexpected stats header: %q", hdr)
	}
	if !strings.Contains(body, "type Config") || !strings.Contains(body, "func Run") {
		t.Fatalf("expected Go AST outline in stats preview, got %q", body)
	}
}
