package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const defaultShellTimeout = 15 * time.Second

type pipeResult struct {
	cmd       string
	output    string
	stderr    string
	exitCode  int
	duration  time.Duration
	err       error
	isBuiltin bool
}

func isBuiltinPipe(cmdStr string) bool {
	return strings.HasPrefix(strings.TrimSpace(cmdStr), ":")
}

func builtinPipeHelp() string {
	return strings.TrimSpace(`PIPE WORKBENCH (Ctrl+R)
Type a built-in :transform for instant live preview, or any shell command (PowerShell/sh):

Built-in Transforms (instant, zero-process):
  :sort                 Sort lines ascending
  :rsort                Sort lines descending
  :uniq                 Remove duplicate lines (keeps first order)
  :reverse              Reverse line order
  :trim                 Trim whitespace on every line
  :nonempty             Drop blank / whitespace-only lines
  :upper / :lower       Convert buffer to UPPERCASE / lowercase
  :numbers              Prefix lines with 1: , 2: , ...
  :grep <pattern>       Keep lines matching regex (case-insensitive)
  :grepv <pattern>      Drop lines matching regex (case-insensitive)
  :replace <old> <new>  Replace text (supports quotes and \n, \t)
  :head [n] / :tail [n] First or last n lines (default 10)
  :json / :minify       Pretty-print or compact JSON
  :keys                 List sorted top-level JSON keys
  :wc                   Count lines, words, chars, and bytes

Shell Pipe Examples (press Enter or Tab to run, Enter again to apply):
  jq '.items[] | .name'
  Sort-Object | Get-Unique
  findstr /i "error"
  python -c "import sys; print(sys.stdin.read().upper())"

Controls:
  Enter (built-in) : Apply previewed transform to editor (Ctrl+Z to undo)
  Enter (shell)    : 1st Enter runs & previews • 2nd Enter applies to editor
  Tab              : Preview shell command without applying
  Up / Down        : Navigate pipe command history
  PgUp / PgDn      : Scroll preview output
  Esc              : Cancel and return to editor`)
}

// splitArgs splits a command string respecting single quotes, double quotes, and backslash escapes.
func splitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inArg := false
	var quote rune

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			if r == '\\' && quote == '"' && i+1 < len(runes) {
				next := runes[i+1]
				if next == '"' || next == '\\' {
					cur.WriteRune(next)
					i++
					continue
				}
			}
			if r == quote {
				quote = 0
				continue
			}
			cur.WriteRune(r)
			continue
		}

		switch {
		case r == '"' || r == '\'':
			quote = r
			inArg = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteRune(r)
			inArg = true
		}
	}

	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote (%c)", quote)
	}
	if inArg {
		args = append(args, cur.String())
	}
	return args, nil
}

func unescapeTextArg(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func splitBufferLines(s string) (lines []string, hadTrailingNL bool) {
	if s == "" {
		return nil, false
	}
	hadTrailingNL = strings.HasSuffix(s, "\n")
	if hadTrailingNL {
		s = strings.TrimSuffix(s, "\n")
	}
	if s == "" {
		return []string{""}, hadTrailingNL
	}
	return strings.Split(s, "\n"), hadTrailingNL
}

func joinBufferLines(lines []string, trailingNL bool) string {
	if len(lines) == 0 {
		return ""
	}
	out := strings.Join(lines, "\n")
	if trailingNL {
		out += "\n"
	}
	return out
}

func runBuiltinPipe(cmdStr, input string) pipeResult {
	start := time.Now()
	trimmed := strings.TrimSpace(cmdStr)
	res := pipeResult{
		cmd:       trimmed,
		isBuiltin: true,
	}

	args, err := splitArgs(trimmed)
	if err != nil {
		res.exitCode = 1
		res.err = err
		res.duration = time.Since(start)
		return res
	}
	if len(args) == 0 {
		res.exitCode = 1
		res.err = errors.New("empty command")
		res.duration = time.Since(start)
		return res
	}

	name := strings.ToLower(args[0])
	rest := args[1:]

	out, err := execBuiltinTransform(name, rest, input)
	res.duration = time.Since(start)
	if err != nil {
		res.exitCode = 1
		res.err = err
		res.stderr = err.Error()
		return res
	}
	res.output = out
	return res
}

func execBuiltinTransform(name string, args []string, input string) (string, error) {
	switch name {
	case ":sort", ":rsort":
		lines, trailing := splitBufferLines(input)
		if name == ":sort" {
			sort.Strings(lines)
		} else {
			sort.Slice(lines, func(i, j int) bool { return lines[i] > lines[j] })
		}
		return joinBufferLines(lines, trailing), nil

	case ":uniq":
		lines, trailing := splitBufferLines(input)
		seen := make(map[string]struct{}, len(lines))
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			if _, ok := seen[line]; !ok {
				seen[line] = struct{}{}
				out = append(out, line)
			}
		}
		return joinBufferLines(out, trailing), nil

	case ":reverse":
		lines, trailing := splitBufferLines(input)
		for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
			lines[i], lines[j] = lines[j], lines[i]
		}
		return joinBufferLines(lines, trailing), nil

	case ":trim":
		lines, trailing := splitBufferLines(input)
		for i, line := range lines {
			lines[i] = strings.TrimSpace(line)
		}
		return joinBufferLines(lines, trailing), nil

	case ":nonempty":
		lines, trailing := splitBufferLines(input)
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				out = append(out, line)
			}
		}
		return joinBufferLines(out, trailing && len(out) > 0), nil

	case ":upper":
		return strings.ToUpper(input), nil

	case ":lower":
		return strings.ToLower(input), nil

	case ":numbers":
		lines, trailing := splitBufferLines(input)
		if len(lines) == 0 {
			return "", nil
		}
		width := len(strconv.Itoa(len(lines)))
		for i, line := range lines {
			lines[i] = fmt.Sprintf("%*d: %s", width, i+1, line)
		}
		return joinBufferLines(lines, trailing), nil

	case ":grep", ":grepv":
		if len(args) == 0 {
			return "", fmt.Errorf("usage: %s <pattern>", name)
		}
		pattern := strings.Join(args, " ")
		invert := name == ":grepv"
		return filterLines(input, pattern, invert), nil

	case ":replace":
		if len(args) < 2 {
			return "", errors.New("usage: :replace <old> <new>")
		}
		oldText := unescapeTextArg(args[0])
		newText := unescapeTextArg(args[1])
		return strings.ReplaceAll(input, oldText, newText), nil

	case ":head", ":tail":
		n := 10
		if len(args) > 0 {
			parsed, err := strconv.Atoi(args[0])
			if err != nil || parsed < 0 {
				return "", fmt.Errorf("usage: %s [non-negative count]", name)
			}
			n = parsed
		}
		lines, trailing := splitBufferLines(input)
		if n == 0 || len(lines) == 0 {
			return "", nil
		}
		if n > len(lines) {
			n = len(lines)
		}
		if name == ":head" {
			return joinBufferLines(lines[:n], trailing), nil
		}
		return joinBufferLines(lines[len(lines)-n:], trailing), nil

	case ":json", ":minify":
		trimmed := strings.TrimSpace(input)
		if trimmed == "" {
			return "", errors.New("buffer is empty")
		}
		var buf bytes.Buffer
		var err error
		if name == ":json" {
			err = json.Indent(&buf, []byte(trimmed), "", "  ")
		} else {
			err = json.Compact(&buf, []byte(trimmed))
		}
		if err != nil {
			var syntaxErr *json.SyntaxError
			if errors.As(err, &syntaxErr) {
				ln, col := jsonErrorLocation(trimmed, syntaxErr.Offset)
				return "", fmt.Errorf("invalid JSON at Ln %d, Col %d: %v", ln, col, err)
			}
			return "", fmt.Errorf("invalid JSON: %v", err)
		}
		if strings.HasSuffix(input, "\n") {
			buf.WriteByte('\n')
		}
		return buf.String(), nil

	case ":keys":
		return extractJSONKeys(input)

	case ":wc":
		lines, _ := splitBufferLines(input)
		words := len(strings.Fields(input))
		chars := utf8.RuneCountInString(input)
		return fmt.Sprintf("Lines: %d | Words: %d | Chars: %d | Bytes: %d\n", len(lines), words, chars, len(input)), nil

	default:
		return "", fmt.Errorf("unknown built-in %q (try :sort, :rsort, :uniq, :reverse, :trim, :nonempty, :upper, :lower, :numbers, :grep, :grepv, :replace, :head, :tail, :json, :minify, :keys, :wc)", name)
	}
}

func filterLines(input, pattern string, invert bool) string {
	lines, trailing := splitBufferLines(input)
	re, reErr := regexp.Compile("(?i)" + pattern)
	lowerPat := strings.ToLower(pattern)

	out := make([]string, 0, len(lines))
	for _, line := range lines {
		var matched bool
		if reErr == nil {
			matched = re.MatchString(line)
		} else {
			matched = strings.Contains(strings.ToLower(line), lowerPat)
		}
		if invert {
			matched = !matched
		}
		if matched {
			out = append(out, line)
		}
	}
	return joinBufferLines(out, trailing && len(out) > 0)
}

func extractJSONKeys(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", errors.New("buffer is empty")
	}
	var raw any
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		var syntaxErr *json.SyntaxError
		if errors.As(err, &syntaxErr) {
			ln, col := jsonErrorLocation(trimmed, syntaxErr.Offset)
			return "", fmt.Errorf("invalid JSON at Ln %d, Col %d: %v", ln, col, err)
		}
		return "", fmt.Errorf("invalid JSON: %v", err)
	}

	keySet := make(map[string]struct{})
	switch v := raw.(type) {
	case map[string]any:
		for k := range v {
			keySet[k] = struct{}{}
		}
	case []any:
		for _, item := range v {
			if obj, ok := item.(map[string]any); ok {
				for k := range obj {
					keySet[k] = struct{}{}
				}
			}
		}
	default:
		return "", fmt.Errorf("JSON root is %T, expected object or array of objects", raw)
	}

	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "", nil
	}
	return strings.Join(keys, "\n") + "\n", nil
}

func runShellPipe(ctx context.Context, cmdStr, input string) pipeResult {
	start := time.Now()
	trimmed := strings.TrimSpace(cmdStr)
	res := pipeResult{cmd: trimmed}
	if trimmed == "" {
		res.exitCode = 1
		res.err = errors.New("empty command")
		return res
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		runCtx, cancel = context.WithTimeout(ctx, defaultShellTimeout)
		defer cancel()
	}

	cmd := shellCommand(runCtx, trimmed)
	cmd.Stdin = strings.NewReader(input)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res.duration = time.Since(start)
	res.output = strings.ReplaceAll(stdout.String(), "\r\n", "\n")
	res.stderr = strings.ReplaceAll(stderr.String(), "\r\n", "\n")

	if err != nil {
		res.err = err
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			res.exitCode = 124
			res.err = fmt.Errorf("command timed out: %w", runCtx.Err())
			return res
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.exitCode = exitErr.ExitCode()
		} else {
			res.exitCode = 1
		}
	}
	return res
}

func summarizeLineDiff(before, after string) (beforeLines, afterLines, changedLines int) {
	bLines, _ := splitBufferLines(before)
	aLines, _ := splitBufferLines(after)
	beforeLines = len(bLines)
	afterLines = len(aLines)

	minLen := min(beforeLines, afterLines)
	for i := 0; i < minLen; i++ {
		if bLines[i] != aLines[i] {
			changedLines++
		}
	}
	if beforeLines > afterLines {
		changedLines += beforeLines - afterLines
	} else {
		changedLines += afterLines - beforeLines
	}
	return beforeLines, afterLines, changedLines
}
