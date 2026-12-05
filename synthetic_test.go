package rrn_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// No real person's number appears in this repository. A register number is
// made from a birthday, a sequence and a kind, and a made-up one can still
// be somebody's. So every number in the repository's own files follows the
// rule the two ports share:
//
//   - a complete birth date and sequence 997 or 998. The register numbers a
//     day's births in order and by gender, so 997 or 998 needs about 500
//     births of one gender on one day, which never happened in Belgium;
//   - or a birthday from 2060 on, with any sequence: nobody is born then;
//   - an incomplete birth date only with a year in the 2090s.
//
// The shared fixtures under testdata/ follow the same rule and are checked by
// their owner. This test scans every other file for a number that is valid
// and breaks the rule.
func TestNoRealPersonsNumber(t *testing.T) {
	var (
		digits = regexp.MustCompile(`[0-9]{11}`)
		human  = regexp.MustCompile(`[0-9]{2}\.[0-9]{2}\.[0-9]{2}-[0-9]{3}\.[0-9]{2}`)
	)
	var found, checked int
	var problems []string

	// The repository root: tests run in the package directory.
	root := "."
	skip := map[string]bool{".git": true, "testdata": true, ".agents": true, ".claude": true, ".github": true}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		found++
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)

		candidates := digits.FindAllString(text, -1)
		for _, m := range human.FindAllStringSubmatchIndex(text, -1) {
			candidates = append(candidates, strings.ReplaceAll(strings.ReplaceAll(text[m[0]:m[1]], ".", ""), "-", ""))
		}
		for _, candidate := range candidates {
			if len(candidate) != 11 {
				continue
			}
			checked++
			if !rrn.ValidDigits(candidate) {
				continue // not a number: nobody's
			}
			if !madeUp(t, candidate) {
				line := 1 + strings.Count(text[:max(0, strings.Index(text, candidate))], "\n")
				problems = append(problems, path+":"+strconv.Itoa(line)+" "+candidate)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("valid numbers that do not follow the made-up rule:\n%s", strings.Join(problems, "\n"))
	}
	// The scan must see the numbers the tests use, or it scans nothing.
	if checked < 50 {
		t.Errorf("only %d candidate numbers in %d files: the scan does not cover the repository", checked, found)
	}
	t.Logf("%d candidate numbers in %d files", checked, found)
}

// madeUp reports whether a valid number follows the rule: it cannot be a real
// person's.
func madeUp(t *testing.T, digits string) bool {
	t.Helper()
	n, err := rrn.ParseDigits(digits)
	if err != nil {
		return true
	}
	seq := n.SequenceNumber()
	if seq == 997 || seq == 998 {
		return true
	}
	year, knownYear := n.BirthYear()
	_, knownMonth := n.BirthMonth()
	switch {
	case !knownYear:
		return false
	case knownMonth && year >= 2060:
		return true
	case !knownMonth && year >= 2090:
		return true
	}
	return false
}
