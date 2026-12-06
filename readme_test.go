package rrn_test

import (
	"errors"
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
		t.Fatal(err)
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
		t.Fatal(err)
	}
	if string(source) != want {
		t.Fatalf("README.md's quick start differs from example_test.go:\n%s", diff(string(source), want))
	}
}

// TestHomeExampleIsTheExample keeps the first example of docs/home.toml the
// code that CI runs: it is the whole of example_test.go.
func TestHomeExampleIsTheExample(t *testing.T) {
	home, err := os.ReadFile("docs/home.toml")
	if err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	if string(source) != block[:end+1] {
		t.Fatalf("docs/home.toml's first example differs from example_test.go:\n%s", diff(string(source), block[:end+1]))
	}
}

// TestReadmeSnippets holds the README's other Go snippets to what they print.
func TestReadmeSnippets(t *testing.T) {
	n := rrn.MustParse("83091799708")
	if got := fmt.Sprint(n); got != "xx.xx.xx-xxx.xx" {
		t.Errorf("fmt.Sprint(n) = %q, want the redacted form", got)
	}
	if n.HumanFormat() != "83.09.17-997.08" || n.Digits() != "83091799708" {
		t.Errorf("HumanFormat = %q, Digits = %q", n.HumanFormat(), n.Digits())
	}

	created, err := rrn.Create(rrn.BornOn(2004, time.June, 30), 998, rrn.KindRijksregisternummer)
	if err != nil || created.HumanFormat() != "04.06.30-998.03" {
		t.Errorf("Create = %s, %v; want 04.06.30-998.03", created.HumanFormat(), err)
	}
	if _, err := rrn.ParseDigits("83091799709"); !errors.Is(err, rrn.ErrInvalidChecksum) {
		t.Errorf("ParseDigits of a wrong check digit: %v, want ErrInvalidChecksum", err)
	}
}

func diff(a, b string) string {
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
			return fmt.Sprintf("example_test.go has %q\nREADME.md has       %q", left, right)
		}
	}
	return ""
}
