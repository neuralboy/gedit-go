package main

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIsBuiltinPipe(t *testing.T) {
	if !isBuiltinPipe(":sort") {
		t.Fatal("expected :sort to be recognized as built-in")
	}
	if !isBuiltinPipe("  :grep foo") {
		t.Fatal("expected leading whitespace :grep to be recognized as built-in")
	}
	if isBuiltinPipe("jq .") {
		t.Fatal("expected jq to not be recognized as built-in")
	}
}

func TestBuiltinTransforms(t *testing.T) {
	tests := []struct {
		name    string
		cmd     string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "sort",
			cmd:   ":sort",
			input: "banana\napple\ncherry\n",
			want:  "apple\nbanana\ncherry\n",
		},
		{
			name:  "rsort",
			cmd:   ":rsort",
			input: "apple\ncherry\nbanana",
			want:  "cherry\nbanana\napple",
		},
		{
			name:  "uniq preserves first order",
			cmd:   ":uniq",
			input: "b\na\nb\nc\na",
			want:  "b\na\nc",
		},
		{
			name:  "reverse",
			cmd:   ":reverse",
			input: "1\n2\n3",
			want:  "3\n2\n1",
		},
		{
			name:  "trim",
			cmd:   ":trim",
			input: "  hello  \n\tworld\t",
			want:  "hello\nworld",
		},
		{
			name:  "nonempty",
			cmd:   ":nonempty",
			input: "a\n\n   \nb\n",
			want:  "a\nb\n",
		},
		{
			name:  "upper",
			cmd:   ":upper",
			input: "Hello Go",
			want:  "HELLO GO",
		},
		{
			name:  "lower",
			cmd:   ":lower",
			input: "Hello Go",
			want:  "hello go",
		},
		{
			name:  "numbers",
			cmd:   ":numbers",
			input: "a\nb\nc\nd\ne\nf\ng\nh\ni\nj",
			want:  " 1: a\n 2: b\n 3: c\n 4: d\n 5: e\n 6: f\n 7: g\n 8: h\n 9: i\n10: j",
		},
		{
			name:  "grep case insensitive",
			cmd:   ":grep err",
			input: "INFO ok\nERROR boom\nwarn\nerror again",
			want:  "ERROR boom\nerror again",
		},
		{
			name:  "grepv inverse",
			cmd:   ":grepv err",
			input: "INFO ok\nERROR boom\nwarn",
			want:  "INFO ok\nwarn",
		},
		{
			name:  "replace with quotes and newline escape",
			cmd:   `:replace "foo bar" "baz\nqux"`,
			input: "hello foo bar!",
			want:  "hello baz\nqux!",
		},
		{
			name:  "head",
			cmd:   ":head 2",
			input: "1\n2\n3\n4",
			want:  "1\n2",
		},
		{
			name:  "tail",
			cmd:   ":tail 2",
			input: "1\n2\n3\n4",
			want:  "3\n4",
		},
		{
			name:  "json pretty",
			cmd:   ":json",
			input: `{"b":2,"a":1}`,
			want:  "{\n  \"b\": 2,\n  \"a\": 1\n}",
		},
		{
			name:  "minify json",
			cmd:   ":minify",
			input: "{\n  \"a\": 1,\n  \"b\": 2\n}",
			want:  `{"a":1,"b":2}`,
		},
		{
			name:  "keys object",
			cmd:   ":keys",
			input: `{"zebra":1,"alpha":2}`,
			want:  "alpha\nzebra\n",
		},
		{
			name:  "keys array of objects",
			cmd:   ":keys",
			input: `[{"b":1},{"a":2,"b":3}]`,
			want:  "a\nb\n",
		},
		{
			name:  "wc",
			cmd:   ":wc",
			input: "hello world\nfoo",
			want:  "Lines: 2 | Words: 3 | Chars: 15 | Bytes: 15\n",
		},
		{
			name:    "unknown command",
			cmd:     ":doesnotexist",
			input:   "abc",
			wantErr: true,
		},
		{
			name:    "unterminated quote",
			cmd:     `:replace "abc def`,
			input:   "abc",
			wantErr: true,
		},
		{
			name:    "invalid json",
			cmd:     ":json",
			input:   `{"a": }`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := runBuiltinPipe(tc.cmd, tc.input)
			if tc.wantErr {
				if res.err == nil || res.exitCode == 0 {
					t.Fatalf("expected error and non-zero exit code, got err=%v code=%d", res.err, res.exitCode)
				}
				return
			}
			if res.err != nil {
				t.Fatalf("unexpected error: %v", res.err)
			}
			if res.output != tc.want {
				t.Fatalf("got %q, want %q", res.output, tc.want)
			}
		})
	}
}

func TestRunShellPipe(t *testing.T) {
	t.Run("transforms stdin to stdout", func(t *testing.T) {
		cmdStr := "tr a-z A-Z"
		if runtime.GOOS == "windows" {
			cmdStr = "$input | ForEach-Object { $_.ToUpper() }"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		res := runShellPipe(ctx, cmdStr, "hello\nworld")
		if res.err != nil {
			t.Fatalf("unexpected error: %v (stderr=%q)", res.err, res.stderr)
		}
		if res.exitCode != 0 {
			t.Fatalf("expected exit 0, got %d", res.exitCode)
		}
		got := strings.TrimSpace(res.output)
		if got != "HELLO\nWORLD" {
			t.Fatalf("got %q, want %q", got, "HELLO\nWORLD")
		}
	})

	t.Run("captures non-zero exit code", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		res := runShellPipe(ctx, "exit 3", "data")
		if res.err == nil {
			t.Fatal("expected error for non-zero exit")
		}
		if res.exitCode != 3 {
			t.Fatalf("expected exit code 3, got %d", res.exitCode)
		}
	})

	t.Run("respects context timeout", func(t *testing.T) {
		cmdStr := "sleep 3"
		if runtime.GOOS == "windows" {
			cmdStr = "Start-Sleep -Seconds 3"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		res := runShellPipe(ctx, cmdStr, "")
		if res.err == nil {
			t.Fatal("expected timeout error")
		}
		if res.exitCode != 124 {
			t.Fatalf("expected exit code 124 on timeout, got %d (err=%v)", res.exitCode, res.err)
		}
	})
}
