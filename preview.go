package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2/quick"
	"github.com/charmbracelet/lipgloss"
)

type previewMode int

const (
	previewSmart previewMode = iota
	previewSyntax
	previewStats
)

func (p previewMode) String() string {
	switch p {
	case previewSmart:
		return "SMART"
	case previewSyntax:
		return "SYNTAX"
	case previewStats:
		return "STATS"
	default:
		return "SMART"
	}
}

func (p previewMode) Next() previewMode {
	return (p + 1) % 3
}

func normalizeTypeName(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	ext = strings.TrimPrefix(ext, ".")
	return ext
}

func detectBufferType(filename, explicitExt, content string) string {
	if norm := normalizeTypeName(explicitExt); norm != "" {
		return norm
	}
	if filename != "" && filename != "[stdin]" {
		if norm := normalizeTypeName(filepath.Ext(filename)); norm != "" {
			return norm
		}
	}

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "txt"
	}

	if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed)) {
		return "json"
	}

	if strings.HasPrefix(trimmed, "diff --git") ||
		(strings.Contains(trimmed, "\n@@ ") && (strings.Contains(trimmed, "--- ") || strings.Contains(trimmed, "+++ "))) {
		return "diff"
	}

	if looksLikeCSV(trimmed) {
		return "csv"
	}

	if looksLikeMarkdown(trimmed) {
		return "md"
	}

	return "txt"
}

func looksLikeCSV(trimmed string) bool {
	var sample []string
	for _, line := range strings.Split(trimmed, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sample = append(sample, line)
		if len(sample) == 5 {
			break
		}
	}
	if len(sample) < 2 {
		return false
	}

	r := csv.NewReader(strings.NewReader(strings.Join(sample, "\n")))
	records, err := r.ReadAll()
	if err != nil || len(records) < 2 {
		return false
	}
	cols := len(records[0])
	if cols < 2 {
		return false
	}
	for _, rec := range records[1:] {
		if len(rec) != cols {
			return false
		}
	}
	return true
}

func looksLikeMarkdown(trimmed string) bool {
	listCount := 0
	for _, line := range strings.Split(trimmed, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "# ") || strings.HasPrefix(t, "## ") || strings.HasPrefix(t, "### ") {
			return true
		}
		if strings.HasPrefix(t, "```") {
			return true
		}
		if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
			listCount++
			if listCount >= 2 {
				return true
			}
		}
	}
	return false
}

func highlightWithChroma(content, lexer string) string {
	if lexer == "" {
		lexer = "plaintext"
	}
	var buf bytes.Buffer
	if err := quick.Highlight(&buf, content, lexer, "terminal256", "monokai"); err != nil {
		return content
	}
	return buf.String()
}

func jsonErrorLocation(content string, offset int64) (line, col int) {
	if offset <= 1 {
		return 1, 1
	}
	limit := int(offset - 1)
	if limit > len(content) {
		limit = len(content)
	}
	line = 1
	col = 1
	for i := 0; i < limit; i++ {
		if content[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func renderJSONPreview(content string, width int) (header, body string) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "JSON • empty buffer", ""
	}

	var parsed any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		errLine := 1
		errCol := 1
		var syntaxErr *json.SyntaxError
		if errors.As(err, &syntaxErr) {
			errLine, errCol = jsonErrorLocation(content, syntaxErr.Offset)
		}
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
		gutterErrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
		gutterStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

		header = errStyle.Render(fmt.Sprintf("JSON INVALID at Ln %d, Col %d: %v", errLine, errCol, err))
		lines := strings.Split(content, "\n")
		numWidth := len(strconv.Itoa(len(lines)))
		var b strings.Builder
		for i, ln := range lines {
			lineNo := i + 1
			if lineNo == errLine {
				b.WriteString(gutterErrStyle.Render(fmt.Sprintf(">>> %*d | %s", numWidth, lineNo, ln)))
			} else {
				b.WriteString(gutterStyle.Render(fmt.Sprintf("    %*d | ", numWidth, lineNo)))
				b.WriteString(ln)
			}
			if i < len(lines)-1 {
				b.WriteByte('\n')
			}
		}
		return header, b.String()
	}

	var pretty bytes.Buffer
	_ = json.Indent(&pretty, []byte(trimmed), "", "  ")
	prettyStr := pretty.String()

	meta := fmt.Sprintf("%T", parsed)
	switch v := parsed.(type) {
	case map[string]any:
		meta = fmt.Sprintf("Object (%d keys)", len(v))
	case []any:
		meta = fmt.Sprintf("Array (%d items)", len(v))
	}
	lineCount := strings.Count(prettyStr, "\n") + 1
	okStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	header = okStyle.Render(fmt.Sprintf("JSON VALID • %s • %d lines", meta, lineCount))
	return header, highlightWithChroma(prettyStr, "json")
}

func renderCSVPreview(content string, delimiter rune, width int) (header, body string) {
	label := "CSV"
	if delimiter == '\t' {
		label = "TSV"
	}
	if strings.TrimSpace(content) == "" {
		return label + " TABLE • empty buffer", ""
	}
	if width <= 0 {
		width = 80
	}

	r := csv.NewReader(strings.NewReader(content))
	r.Comma = delimiter
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
		return errStyle.Render(fmt.Sprintf("%s PARSE ERROR: %v", label, err)), content
	}
	if len(records) == 0 {
		return label + " TABLE • 0 rows", ""
	}

	maxCols := 0
	for _, rec := range records {
		if len(rec) > maxCols {
			maxCols = len(rec)
		}
	}
	if maxCols == 0 {
		return label + " TABLE • 0 cols", ""
	}

	colWidths := make([]int, maxCols)
	for _, rec := range records {
		for c, cell := range rec {
			w := utf8.RuneCountInString(cell)
			if w > colWidths[c] {
				colWidths[c] = w
			}
		}
	}

	maxAllowed := max(8, (width-maxCols*3)/maxCols)
	if maxAllowed < 12 {
		maxAllowed = 12
	}
	for c := range colWidths {
		if colWidths[c] > maxAllowed {
			colWidths[c] = maxAllowed
		}
		if colWidths[c] < 1 {
			colWidths[c] = 1
		}
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	sepStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	formatCell := func(val string, w int) string {
		rLen := utf8.RuneCountInString(val)
		if rLen > w {
			runes := []rune(val)
			if w > 1 {
				return string(runes[:w-1]) + "…"
			}
			return string(runes[:w])
		}
		return val + strings.Repeat(" ", w-rLen)
	}

	var b strings.Builder
	for rowIdx, rec := range records {
		var rowParts []string
		for c := 0; c < maxCols; c++ {
			cell := ""
			if c < len(rec) {
				cell = rec[c]
			}
			rowParts = append(rowParts, formatCell(cell, colWidths[c]))
		}
		line := strings.Join(rowParts, " │ ")
		if rowIdx == 0 {
			b.WriteString(headerStyle.Render(line))
			b.WriteByte('\n')
			var sepParts []string
			for c := 0; c < maxCols; c++ {
				sepParts = append(sepParts, strings.Repeat("─", colWidths[c]))
			}
			b.WriteString(sepStyle.Render(strings.Join(sepParts, "─┼─")))
		} else {
			b.WriteString(line)
		}
		if rowIdx < len(records)-1 {
			b.WriteByte('\n')
		}
	}

	// Compute numeric column stats for data rows (rows 1..n-1)
	if len(records) > 1 {
		var statsLines []string
		for c := 0; c < maxCols; c++ {
			var count int
			var sum, minVal, maxVal float64
			allNumeric := true
			for _, rec := range records[1:] {
				if c >= len(rec) {
					continue
				}
				val := strings.TrimSpace(rec[c])
				if val == "" {
					continue
				}
				num, parseErr := strconv.ParseFloat(val, 64)
				if parseErr != nil {
					allNumeric = false
					break
				}
				if count == 0 || num < minVal {
					minVal = num
				}
				if count == 0 || num > maxVal {
					maxVal = num
				}
				sum += num
				count++
			}
			if allNumeric && count > 0 {
				colName := fmt.Sprintf("col%d", c+1)
				if c < len(records[0]) && strings.TrimSpace(records[0][c]) != "" {
					colName = strings.TrimSpace(records[0][c])
				}
				statsLines = append(statsLines, fmt.Sprintf("  %-16s count=%d  min=%g  max=%g  avg=%.2f",
					colName, count, minVal, maxVal, sum/float64(count)))
			}
		}
		if len(statsLines) > 0 {
			b.WriteString("\n\n")
			b.WriteString(headerStyle.Render("Column Stats"))
			b.WriteByte('\n')
			b.WriteString(strings.Join(statsLines, "\n"))
		}
	}

	dataRows := max(0, len(records)-1)
	okStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	header = okStyle.Render(fmt.Sprintf("%s TABLE • %d rows × %d cols", label, dataRows, maxCols))
	return header, b.String()
}

func renderMarkdownPreview(content string, width int) (header, body string) {
	if width <= 0 {
		width = 80
	}
	h1Style := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")).Underline(true)
	h2Style := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	h3Style := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	quoteStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Italic(true)
	hrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	codeInlineStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("222")).Background(lipgloss.Color("236"))
	fenceBorderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	lines := strings.Split(content, "\n")
	var out []string
	inCode := false
	codeLang := ""
	var codeBuf []string

	styleInlineCode := func(s string) string {
		if !strings.Contains(s, "`") {
			return s
		}
		var res strings.Builder
		parts := strings.Split(s, "`")
		for i, part := range parts {
			if i%2 == 1 && i < len(parts)-1 {
				res.WriteString(codeInlineStyle.Render(" " + part + " "))
			} else {
				if i%2 == 1 {
					res.WriteByte('`')
				}
				res.WriteString(part)
			}
		}
		return res.String()
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if !inCode {
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				codeBuf = nil
				label := "code"
				if codeLang != "" {
					label = codeLang
				}
				out = append(out, fenceBorderStyle.Render("┌─ "+label))
			} else {
				highlighted := highlightWithChroma(strings.Join(codeBuf, "\n"), codeLang)
				for _, cl := range strings.Split(strings.TrimRight(highlighted, "\n"), "\n") {
					out = append(out, fenceBorderStyle.Render("│ ")+cl)
				}
				out = append(out, fenceBorderStyle.Render("└─"))
				inCode = false
				codeLang = ""
				codeBuf = nil
			}
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, line)
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "### "):
			out = append(out, h3Style.Render("   "+strings.TrimPrefix(trimmed, "### ")))
		case strings.HasPrefix(trimmed, "## "):
			out = append(out, h2Style.Render(strings.TrimPrefix(trimmed, "## ")))
		case strings.HasPrefix(trimmed, "# "):
			out = append(out, h1Style.Render(strings.ToUpper(strings.TrimPrefix(trimmed, "# "))))
		case trimmed == "---" || trimmed == "***" || trimmed == "___":
			out = append(out, hrStyle.Render(strings.Repeat("─", min(width, 60))))
		case strings.HasPrefix(trimmed, "> "):
			out = append(out, quoteStyle.Render("│ "+strings.TrimPrefix(trimmed, "> ")))
		case strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] "):
			out = append(out, "  ☑ "+styleInlineCode(trimmed[6:]))
		case strings.HasPrefix(trimmed, "- [ ] "):
			out = append(out, "  ☐ "+styleInlineCode(trimmed[6:]))
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* "):
			out = append(out, "  • "+styleInlineCode(trimmed[2:]))
		default:
			out = append(out, styleInlineCode(line))
		}
	}

	if inCode && len(codeBuf) > 0 {
		highlighted := highlightWithChroma(strings.Join(codeBuf, "\n"), codeLang)
		for _, cl := range strings.Split(strings.TrimRight(highlighted, "\n"), "\n") {
			out = append(out, fenceBorderStyle.Render("│ ")+cl)
		}
	}

	hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Bold(true)
	header = hdrStyle.Render(fmt.Sprintf("MARKDOWN PREVIEW • %d lines", len(lines)))
	return header, strings.Join(out, "\n")
}

func renderDiffPreview(content string) (header, body string) {
	addStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	delStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	hunkStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	fileStyle := lipgloss.NewStyle().Bold(true)

	lines := strings.Split(content, "\n")
	adds, dels := 0, 0
	out := make([]string, len(lines))
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "diff --git"):
			out[i] = fileStyle.Render(line)
		case strings.HasPrefix(line, "@@"):
			out[i] = hunkStyle.Render(line)
		case strings.HasPrefix(line, "+"):
			adds++
			out[i] = addStyle.Render(line)
		case strings.HasPrefix(line, "-"):
			dels++
			out[i] = delStyle.Render(line)
		default:
			out[i] = line
		}
	}

	hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	header = hdrStyle.Render(fmt.Sprintf("DIFF PREVIEW • +%d / -%d", adds, dels))
	return header, strings.Join(out, "\n")
}

func renderStatsPreview(content, filename, bufType string, width int) (header, body string) {
	lines, _ := splitBufferLines(content)
	words := len(strings.Fields(content))
	chars := utf8.RuneCountInString(content)
	longest := 0
	for _, l := range lines {
		if w := utf8.RuneCountInString(l); w > longest {
			longest = w
		}
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	var b strings.Builder
	b.WriteString(titleStyle.Render("Buffer Statistics"))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "  Source:       %s\n", filename)
	fmt.Fprintf(&b, "  Type:         %s\n", strings.ToUpper(bufType))
	fmt.Fprintf(&b, "  Lines:        %d\n", len(lines))
	fmt.Fprintf(&b, "  Words:        %d\n", words)
	fmt.Fprintf(&b, "  Characters:   %d\n", chars)
	fmt.Fprintf(&b, "  Bytes:        %d\n", len(content))
	fmt.Fprintf(&b, "  Longest line: %d chars\n", longest)

	var outline []string
	switch bufType {
	case "go":
		fset := token.NewFileSet()
		if f, err := parser.ParseFile(fset, filename, content, 0); err == nil {
			for _, decl := range f.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					pos := fset.Position(d.Pos())
					outline = append(outline, fmt.Sprintf("  Ln %-4d func %s", pos.Line, d.Name.Name))
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if ts, ok := spec.(*ast.TypeSpec); ok {
							pos := fset.Position(ts.Pos())
							outline = append(outline, fmt.Sprintf("  Ln %-4d type %s", pos.Line, ts.Name.Name))
						}
					}
				}
			}
		}
	case "md", "markdown":
		for i, l := range lines {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "#") {
				outline = append(outline, fmt.Sprintf("  Ln %-4d %s", i+1, t))
			}
		}
	case "json":
		var raw any
		if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &raw); err == nil {
			switch v := raw.(type) {
			case map[string]any:
				keys := make([]string, 0, len(v))
				for k := range v {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					outline = append(outline, fmt.Sprintf("  .%s (%T)", k, v[k]))
				}
			case []any:
				outline = append(outline, fmt.Sprintf("  Array with %d items", len(v)))
			}
		}
	}

	if len(outline) > 0 {
		b.WriteByte('\n')
		b.WriteString(titleStyle.Render("Structural Outline"))
		b.WriteByte('\n')
		b.WriteString(strings.Join(outline, "\n"))
	}

	hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	header = hdrStyle.Render(fmt.Sprintf("STATS & OUTLINE • %s • %d lines", strings.ToUpper(bufType), len(lines)))
	return header, b.String()
}

func renderSmartPreview(content, filename, bufType string, mode previewMode, width int) (header, body string) {
	if bufType == "" {
		bufType = "txt"
	}

	switch mode {
	case previewStats:
		return renderStatsPreview(content, filename, bufType, width)
	case previewSyntax:
		hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
		lineCount := strings.Count(content, "\n") + 1
		if content == "" {
			lineCount = 0
		}
		return hdrStyle.Render(fmt.Sprintf("SYNTAX HIGHLIGHT • %s • %d lines", strings.ToUpper(bufType), lineCount)),
			highlightWithChroma(content, bufType)
	default:
		switch bufType {
		case "json":
			return renderJSONPreview(content, width)
		case "csv":
			return renderCSVPreview(content, ',', width)
		case "tsv":
			return renderCSVPreview(content, '\t', width)
		case "md", "markdown":
			return renderMarkdownPreview(content, width)
		case "diff", "patch":
			return renderDiffPreview(content)
		default:
			hdrStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
			lineCount := strings.Count(content, "\n") + 1
			if content == "" {
				lineCount = 0
			}
			return hdrStyle.Render(fmt.Sprintf("SYNTAX PREVIEW • %s • %d lines", strings.ToUpper(bufType), lineCount)),
				highlightWithChroma(content, bufType)
		}
	}
}
