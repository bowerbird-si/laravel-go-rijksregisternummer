package rrn_test

import (
	"encoding/json"
	"os"
	"os/exec"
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
//   - a valid number with a complete birth date is for a birthday nobody has
//     yet: a year from firstSafeYear on. That is a guarantee for a time, not
//     for good: review it before that year.
//   - a valid number with an incomplete birth date, the month unknown, has a
//     year in the 2090s: the register is not at those years.
//   - every other number-shaped value is one the register never assigns: wrong
//     check digits, a sequence of 000 or 999, a date that does not exist, a
//     month outside the four bands.
//   - no valid number of the series for an unknown birth year: those series are
//     in use.
//
// A top sequence number such as 997 is not a guarantee: the register documents
// days on which it ran out of sequence numbers, and its list changes.
//
// Two checks keep it so, and neither uses the package's own parser, so a bug
// in it cannot hide a number:
//
//  1. The inventory, testdata/conformance/synthetic.json, obeys the rule number
//     by number, and each of its numbers is the one its declared inputs make.
//  2. Every valid number-shaped value in every tracked file is in the
//     inventory.
//
// The scan reads every byte of every tracked file. It finds 11 digits in a row,
// also when dots, dashes, spaces or slashes are between them, in every window
// of a longer run of digits, in code, comments and docs alike. It does not
// find a number that is split across lines, built at run time, encoded, or
// written with other characters between its digits. When it fails it prints
// the place, never the number.

// firstSafeYear is the first birth year of a valid made-up number with a
// complete birth date. Nobody is born in it yet. Review before that year.
const firstSafeYear = 2090

// inventoryFile is written by the fixtures' owner and maps every number to its
// inputs.
const inventoryFile = "testdata/conformance/synthetic.json"

// scanExempt holds tracked files whose digit runs are machine-generated, not
// identifiers: module hashes and the fixtures' commit.
var scanExempt = map[string]bool{"go.sum": true, "testdata/conformance/SOURCE": true}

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
		if want, ok := madeNumber(n); !ok || want != n.Value {
			t.Errorf("inventory number %q is not the number its inputs make", key)
			continue
		}
		check(key, n.Value)
	}
	for key, d := range inv.Derived {
		text, _ := d.Value.(string)
		check(key, text)
	}

	// 2. Every valid number-shaped value in a tracked file is in the inventory.
	files := trackedFiles(t)
	var checked int
	for _, path := range files {
		if scanExempt[path] {
			continue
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
		for offset, digits := range numberShapes(string(data)) {
			checked++
			if !listed[digits] {
				line, column := lineColumn(string(data), offset)
				t.Errorf("%s:%d:%d: a valid number that the inventory does not list", path, line, column)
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

func isSeparator(b byte) bool { return b == '.' || b == '-' || b == ' ' || b == '/' }

// validWindows returns the valid 11-digit windows of a value of the inventory.
func validWindows(value string) []string {
	var windows []string
	for _, digits := range numberShapes(value) {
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
	if band(mm) == 0 {
		// The month is unknown; the year is unknown too when its digits are 00.
		if yy == 0 {
			return "an unknown birth year: those series are in use", true
		}
		if year := century(yy, bornLater(d)); year < 2090 || year > 2099 {
			return "an incomplete birth date outside the 2090s", true
		}
		return "", false
	}
	if year := century(yy, bornLater(d)); year < firstSafeYear {
		return "a complete birth date before " + strconv.Itoa(firstSafeYear) + ": the register assigns numbers for every past day", true
	}
	return "", false
}

// madeNumber is the number the register's format makes for the declared
// inputs: the birthday as YYYY-MM-DD (month 00 unknown, year 0000 unknown), the
// sequence and the type. A birthday that is not a date counts as zeros.
func madeNumber(n inventoryNumber) (string, bool) {
	year, month, day := 0, 0, 0
	isDate := false
	if parts := strings.Split(n.Birthday, "-"); len(parts) == 3 {
		var ok [3]bool
		year, ok[0] = atoiOrZero(parts[0])
		month, ok[1] = atoiOrZero(parts[1])
		day, ok[2] = atoiOrZero(parts[2])
		isDate = ok[0] && ok[1] && ok[2]
	}
	if !isDate {
		year, month, day = 0, 0, 0
	}
	if createError(isDate, year, month, day, n.Sequence, n.Type, month == 0) != nil {
		return "", false
	}
	return createOracle(year, month, day, n.Sequence, n.Type, month == 0), true
}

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
