package rrn_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// TestReadmeQuickStartIsTheExample keeps the README's quick start the code that
// CI runs: the Go block under "Quick start" is the whole of example_test.go.
func TestReadmeQuickStartIsTheExample(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md for Quick start (expected a fenced Go example): %v", err)
	}
	_, block, found := strings.Cut(string(readme), "## Quick start\n")
	if !found {
		t.Fatal("README.md has no Quick start section")
	}
	start := strings.Index(block, "```go\n")
	if start < 0 {
		t.Fatal("README.md's Quick start has no Go block")
	}
	end := strings.Index(block[start+6:], "\n```")
	if end < 0 {
		t.Fatal("README.md's Quick start has no Go block")
	}
	want := block[start+6:start+6+end] + "\n"

	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatalf("read example_test.go for Quick start (expected the matching Go source): %v", err)
	}
	if string(source) != want {
		t.Fatalf("README.md's quick start differs from example_test.go:\n%s", diff(string(source), "README.md", want))
	}
}

// TestHomeExampleIsTheExample keeps the first example of docs/home.toml the
// code that CI runs: it is the whole of example_test.go.
func TestHomeExampleIsTheExample(t *testing.T) {
	home, err := os.ReadFile("docs/home.toml")
	if err != nil {
		t.Fatalf("read docs/home.toml for the first example (expected a TOML code block): %v", err)
	}
	_, block, found := strings.Cut(string(home), "code = '''\n")
	if !found {
		t.Fatal("docs/home.toml has no example")
	}
	end := strings.Index(block, "\n'''")
	if end < 0 {
		t.Fatal("docs/home.toml's first example does not end")
	}
	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatalf("read example_test.go for the first home example (expected the matching Go source): %v", err)
	}
	if string(source) != block[:end+1] {
		t.Fatalf("docs/home.toml's first example differs from example_test.go:\n%s", diff(string(source), "docs/home.toml", block[:end+1]))
	}
}

// TestReadmeSnippets holds the README's other Go snippets to what they print.
func TestReadmeSnippets(t *testing.T) {
	n, err := rrn.Parse("93091700377")
	if err != nil {
		t.Fatal("the README's number was not parsed")
	}
	if got := fmt.Sprint(n); got != "xx.xx.xx-xxx.xx" {
		t.Error("fmt.Sprint(n) is not the redacted form")
	}
	if n.HumanFormat() != "93.09.17-003.77" || n.Digits() != "93091700377" {
		t.Error("HumanFormat or Digits is not what the README shows")
	}

	created, err := rrn.Create(rrn.BornOn(2094, time.June, 30), 2, rrn.KindRijksregisternummer)
	if err != nil || created.HumanFormat() != "94.06.30-002.76" {
		t.Error("Create did not give the number the README shows")
	}
	if _, err := rrn.ParseDigits("93091700378"); err != rrn.ErrInvalidChecksum {
		t.Error("ParseDigits of a wrong check digit did not give ErrInvalidChecksum itself")
	}
}

func diff(a, file, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range max(len(x), len(y)) {
		var left, right string
		if i < len(x) {
			left = x[i]
		}
		if i < len(y) {
			right = y[i]
		}
		if left != right {
			return fmt.Sprintf("example_test.go has %q\n%s has %q", left, file, right)
		}
	}
	return ""
}
