package rrn_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// No real person's register number appears in this repository. A register
// number is made from a birthday, a sequence and a kind, and a made-up one can
// still be somebody's: the register has assigned numbers for every past day.
// So every number in the repository follows one rule, shared with the Rust
// port that owns the fixtures:
//
//   - every valid number is for a birth date that has not happened yet: a
//     year from 2090 to 2099, complete or not. The sequence plays no part.
//     That is a guarantee for a time, not for good: review it before 2090.
//   - every other number-shaped value is one the register never assigns: a
//     date that does not exist, a sequence of 000 or 999, a month outside the
//     four bands, or wrong check digits.
//   - no valid number of the series for an unknown birth year: those series
//     are in use.
//
// A top sequence number such as 997 is not a guarantee: the register documents
// days on which it ran out of sequence numbers, and its list changes.
//
// Three checks keep it so, and none uses the package's own parser, so a bug in
// it cannot hide a number:
//
//  1. The inventory, testdata/conformance/synthetic.json, obeys the rule number
//     by number. Each number is the one its declared inputs make, and each
//     value derived from a number carries no other valid number.
//  2. Every valid number-shaped value in every tracked file, and in every
//     file name, is in the inventory.
//  3. No test file builds a birthday from a date that has passed, or from an
//     unknown year, outside the one test file that compares birthdays as
//     values and makes no number.
//
// The scan reads every byte of every tracked file. It finds 11 digits in a row,
// also when dots, dashes, spaces or slashes are between them, in every window
// of a longer run of digits, written in ASCII or in Arabic-Indic digits, and
// behind the escapes of Go and JSON source, in code, comments and docs alike.
// It does not find a number that is split across lines, built at run time, or
// encoded in another way. When it fails it prints the place and a category,
// never the number.

// firstSafeYear and lastSafeYear are the birth years of a valid made-up
// number. Nobody is born in them yet. Review before the first one.
const firstSafeYear, lastSafeYear = 2090, 2099

// inventoryFile is written by the fixtures' owner and maps every number to its
// inputs.
const inventoryFile = "testdata/conformance/synthetic.json"

// scanExempt holds tracked files whose digit runs are machine-generated, not
// identifiers: module hashes and the fixtures' commit.
var scanExempt = map[string]bool{"go.sum": true, "testdata/conformance/SOURCE": true}

// birthdayExempt holds the test file that does not have to follow the third
// rule, with the reason. It compares birthdays as values; no number is made.
var birthdayExempt = map[string]string{
	"number_internal_test.go": "compares birthdays as values, and makes no number",
}

// inventoryExceptions would hold a number of the inventory that breaks the
// rule with a reason from the register itself. There are none.
var inventoryExceptions = map[string]string{}

type inventoryNumber struct {
	Value    string `json:"value"`
	Birthday string `json:"birthday"`
	Sequence int    `json:"sequence"`
	Type     int    `json:"type"`
	IsValid  string `json:"isValid"`
}

type inventoryDerived struct {
	Of    string      `json:"of"`
	How   string      `json:"how"`
	Value interface{} `json:"value"`
}

type inventory struct {
	Numbers map[string]inventoryNumber  `json:"numbers"`
	Derived map[string]inventoryDerived `json:"derived"`
}

func TestNoRealPersonsNumber(t *testing.T) {
	raw, err := os.ReadFile(inventoryFile)
	if err != nil {
		t.Fatalf("read the inventory (run scripts/kit parity sync): %v", err)
	}
	var inv inventory
	if err := json.Unmarshal(raw, &inv); err != nil {
		t.Fatalf("decode the inventory: %v", err)
	}
	if len(inv.Numbers) == 0 {
		t.Fatal("the inventory has no numbers")
	}

	// 1. The inventory obeys the rule, from its declared inputs.
	listed := map[string]bool{}
	check := func(key string, value string) {
		t.Helper()
		for _, digits := range validWindows(value) {
			listed[digits] = true
			if reason, breaks := breaksRule(digits); breaks {
				if _, excused := inventoryExceptions[key]; !excused {
					t.Errorf("inventory entry %q breaks the rule: %s", key, reason)
				}
			}
		}
	}
	for key, n := range inv.Numbers {
		if madeNumber(n) != n.Value {
			t.Errorf("inventory number %q is not the number its inputs make", key)
			continue
		}
		check(key, n.Value)
	}
	for key, d := range inv.Derived {
		text, _ := d.Value.(string)
		check(key, text)
		// A value derived from a number carries that number and no other.
		if base, ok := inv.Numbers[d.Of]; ok {
			for _, digits := range validWindows(text) {
				if !slices.Contains(validWindows(base.Value), digits) {
					t.Errorf("inventory value %q carries a valid number that is not the one it derives from", key)
				}
			}
		}
	}

	// 2. Every valid number-shaped value in a tracked file, and in a file
	// name, is in the inventory. 3. No birthday is built from a passed date.
	files := trackedFiles(t)
	var checked int
	for _, path := range files {
		if scanExempt[path] {
			continue
		}
		for offset := range numberShapes(digitsAsRead(path)) {
			t.Errorf("%s (file name, byte %d): a valid number that the inventory does not list", path, offset)
		}
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		// A symbolic link (the kit's .claude/skills) and a submodule are not
		// files of this repository: their content is tracked where they point.
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for offset, digits := range numberShapes(digitsAsRead(string(data))) {
			checked++
			if !listed[digits] {
				line, column := lineColumn(string(data), offset)
				t.Errorf("%s:%d:%d: a valid number that the inventory does not list", path, line, column)
			}
		}
		if strings.HasSuffix(path, "_test.go") {
			if _, exempt := birthdayExempt[path]; !exempt {
				for offset, category := range passedBirthdays(string(data)) {
					line, column := lineColumn(string(data), offset)
					t.Errorf("%s:%d:%d: %s", path, line, column, category)
				}
			}
		}
	}
	// The scan must see the numbers the repository uses, or it scans nothing.
	if checked < len(listed)/2 {
		t.Errorf("the scan found %d valid numbers in %d tracked files, where the inventory lists %d: it does not cover the repository", checked, len(files), len(listed))
	}
	t.Logf("%d tracked files, %d valid numbers, %d in the inventory", len(files), checked, len(listed))
}

// trackedFiles lists the files git tracks, at the repository root.
func trackedFiles(t *testing.T) []string {
	t.Helper()
	if _, err := os.Stat(".git"); err != nil {
		t.Skip("not a git checkout: the scan needs the list of tracked files")
	}
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var files []string
	for _, path := range strings.Split(string(out), "\x00") {
		if path != "" {
			files = append(files, path)
		}
	}
	if len(files) == 0 {
		t.Fatal("git tracks no files here")
	}
	return files
}

// numberShapes returns every valid 11-digit window of text, with the offset of
// its first digit. A window's digits may have dots, dashes, spaces or slashes
// between them in text, as the parser accepts.
func numberShapes(text string) map[int]string {
	shapes := map[int]string{}
	for start := 0; start < len(text); {
		if !isDigit(text[start]) {
			start++
			continue
		}
		// A run of digits and separators: collect the digits and where they are.
		var digits []byte
		var offsets []int
		end := start
		for ; end < len(text) && (isDigit(text[end]) || isSeparator(text[end])); end++ {
			if isDigit(text[end]) {
				digits = append(digits, text[end])
				offsets = append(offsets, end)
			}
		}
		for k := range max(0, len(digits)-10) {
			if window := string(digits[k : k+11]); formatError(window) == nil {
				shapes[offsets[k]] = window
			}
		}
		start = end
	}
	return shapes
}

func isSeparator(b byte) bool { return b == '.' || b == '-' || b == ' ' || b == '/' || b == 0 }

// digitsAsRead is text with every digit where the scan can read it: an
// Arabic-Indic digit (U+0660 to U+0669, two bytes) and a digit behind a Go or
// JSON escape (\uXXXX, \UXXXXXXXX, \xXX) become an ASCII digit at the byte
// where it started. The other bytes of the escape become 0, which joins digits
// like a separator does. The length does not change, so offsets hold.
func digitsAsRead(text string) string {
	out := []byte(text)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == 0xd9 && out[i+1] >= 0xa0 && out[i+1] <= 0xa9 {
			out[i] = '0' + out[i+1] - 0xa0
			out[i+1] = 0
		}
	}
	for i := 0; i < len(out); i++ {
		if out[i] != '\\' || i+1 >= len(out) {
			continue
		}
		var width int
		switch out[i+1] {
		case 'u':
			width = 4
		case 'U':
			width = 8
		case 'x':
			width = 2
		default:
			continue
		}
		if i+2+width > len(out) {
			continue
		}
		n, err := strconv.ParseUint(string(out[i+2:i+2+width]), 16, 32)
		if err != nil {
			continue
		}
		var digit byte
		switch r := rune(n); {
		case r >= '0' && r <= '9':
			digit = byte(r)
		case r >= 0x0660 && r <= 0x0669:
			digit = '0' + byte(r-0x0660)
		default:
			continue
		}
		out[i] = digit
		for j := i + 1; j < i+2+width; j++ {
			out[j] = 0
		}
	}
	return string(out)
}

var (
	bornWithYear = regexp.MustCompile(`\bBorn(?:On|InYear)\(\s*([0-9]+)`)
	bornUnknown  = regexp.MustCompile(`\bBornUnknown\(`)
)

// passedBirthdays gives the offsets where a test file builds a birthday from a
// date that has passed, or from an unknown year, with the category. A year
// written as 0 is no birthday, and a year after the 2090s has not happened.
func passedBirthdays(source string) map[int]string {
	found := map[int]string{}
	for _, where := range bornWithYear.FindAllStringSubmatchIndex(source, -1) {
		if year, _ := strconv.Atoi(source[where[2]:where[3]]); year != 0 && year < firstSafeYear {
			found[where[0]] = "a birthday built from a date that has passed"
		}
	}
	for _, where := range bornUnknown.FindAllStringIndex(source, -1) {
		found[where[0]] = "a birthday built from an unknown year"
	}
	return found
}

// validWindows returns the valid 11-digit windows of a value of the inventory.
func validWindows(value string) []string {
	var windows []string
	for _, digits := range numberShapes(digitsAsRead(value)) {
		windows = append(windows, digits)
	}
	return windows
}

// breaksRule reports whether a valid number could be somebody's, and says
// why. It reads the digits as the register's format does.
func breaksRule(d string) (reason string, breaks bool) {
	if formatError(d) != nil {
		return "", false
	}
	yy, mm := atoi(d[0:2]), atoi(d[2:4])
	if band(mm) == 0 && yy == 0 {
		return "an unknown birth year: those series are in use", true
	}
	if year := century(yy, bornLater(d)); year < firstSafeYear || year > lastSafeYear {
		return "a birth date outside " + strconv.Itoa(firstSafeYear) + " to " + strconv.Itoa(lastSafeYear) +
			": the register assigns numbers for every date that has passed", true
	}
	return "", false
}

// madeNumber is the number PHP's create makes for the declared inputs, worked
// out without the package: the birthday as YYYY-MM-DD (month 00 unknown, year
// 0000 unknown), the sequence and the type. PHP makes a number of any input,
// so this does too; a birthday that is not a date counts as zeros.
func madeNumber(n inventoryNumber) string {
	year, month, day, monthUnknown, _ := birthParts(n.Birthday)
	return createOracle(year, month, day, n.Sequence, n.Type, monthUnknown)
}

// atoiOrZero reads the digits of d, and says whether d was made of digits.
func atoiOrZero(d string) (int, bool) {
	if d == "" {
		return 0, false
	}
	for i := range len(d) {
		if !isDigit(d[i]) {
			return 0, false
		}
	}
	return atoi(d), true
}

// lineColumn gives the 1-based line and column of a byte offset.
func lineColumn(text string, offset int) (int, int) {
	before := text[:offset]
	return 1 + strings.Count(before, "\n"), offset - strings.LastIndex(before, "\n")
}
