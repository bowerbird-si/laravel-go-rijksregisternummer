package rrn_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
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
//   - every other number the format rejects is one the register never
//     assigns, for one of four reasons: a wrong check digit, a sequence of
//     000 or 999, a month outside the four bands, or a date that does not
//     exist with a day of 31 or less. A day above 31 is no reason: the
//     register issues such numbers to a person whose birth date is unknown.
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
//  3. No tracked file builds a birthday from a date before 2090, or from an
//     unknown year, outside the exceptions below. In a test file every call
//     counts. In any other file, a guide or the README, a Go call counts when
//     all its arguments are literals, and PHP's create counts with a date
//     literal: what it flags there is the number PHP would make.
//
// The scan reads every byte of every tracked file. It finds 11 digits in a row,
// also when dots, dashes, spaces or slashes are between them, in every window
// of a longer run of digits, written as a decimal digit of any script, and
// behind the escapes of Go and JSON source, in code, comments and docs alike.
// It does not find a number that is split across lines, built at run time
// from parts, written in hexadecimal, or encoded in another way. When it fails
// it prints the place and a category, never the number.

// firstSafeYear and lastSafeYear are the birth years of a valid made-up
// number. Nobody is born in them yet. Review before the first one.
const firstSafeYear, lastSafeYear = 2090, 2099

// inventoryFile is written by the fixtures' owner and maps every number to its
// inputs.
const inventoryFile = "testdata/conformance/synthetic.json"

// scanExempt holds tracked files whose digit runs are machine-generated, not
// identifiers: module hashes and the fixtures' commit.
var scanExempt = map[string]bool{"go.sum": true, "testdata/conformance/SOURCE": true}

// birthdayExempt holds the test files that do not have to follow the third
// rule, each with the reason. Neither makes a number.
var birthdayExempt = map[string]string{
	"number_internal_test.go": "compares birthdays as values, and makes no number",
	"synthetic_test.go":       "holds, as text, the calls the scan is checked with, and makes no number",
}

// birthdayExceptions would hold a call with a date before 2090, or without a
// year, that stays in a tracked file. The key is the file and the call, and
// the value is why its input can be nobody's number: a date that does not
// exist, a sequence of 000 or 999, or a kind PHP refuses. Add an entry with a
// reason of that kind only, never to make the scan pass. There are none.
var birthdayExceptions = map[string]string{}

// inventoryExceptions would hold a number of the inventory that breaks the
// rule with a reason from the register itself. There are none.
var inventoryExceptions = map[string]string{}

// caseDerived holds the derived inventory values that come from the input of
// a fixture case instead of an inventory number, each with the case's id.
var caseDerived = map[string]string{
	"the input of case create-sequence-1000": "create-sequence-1000",
}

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
		// A number the format rejects is relied on for one of four reasons
		// only: see reliedUpon.
		if _, isNumber := atoiOrZero(value); isNumber && len(value) == 11 && formatError(value) != nil {
			if reason, ok := reliedUpon(value); !ok {
				t.Errorf("inventory entry %q is invalid as %s, and the rule relies on no other reason", key, reason)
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
	cases := caseIDs(t, "create")
	for key, d := range inv.Derived {
		text, _ := d.Value.(string)
		check(key, text)
		// A value derived from a number carries that number and no other.
		// The number is one of the inventory, or the input of one named
		// case: anything else is a base the scan cannot check.
		base, ok := inv.Numbers[d.Of]
		if !ok {
			if id, intentional := caseDerived[d.Of]; !intentional || !cases[id] {
				t.Errorf("inventory value %q derives from %q, which is neither an inventory number nor the input of a listed case", key, d.Of)
			}
			continue
		}
		for _, digits := range validWindows(text) {
			if !slices.Contains(validWindows(base.Value), digits) {
				t.Errorf("inventory value %q carries a valid number that is not the one it derives from", key)
			}
		}
	}

	// 2. Every valid number-shaped value in a tracked file, and in a file
	// name, is in the inventory. 3. No file builds a birthday the rule
	// forbids.
	files := trackedFiles(t)
	var checked int
	used := map[string]bool{}
	for ordinal, path := range files {
		if scanExempt[path] {
			continue
		}
		// A file name is checked like the content of the file. When it holds
		// a valid number that is not listed, the file is named by its place
		// in the list from then on: the name may be the number itself.
		place := path
		for _, digits := range numberShapes(digitsAsRead(path)) {
			if !listed[digits] {
				place = fmt.Sprintf("tracked file %d of the alphabetical list", ordinal+1)
				t.Errorf("%s: its name holds a valid number that the inventory does not list", place)
				break
			}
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
				t.Errorf("%s:%d:%d: a valid number that the inventory does not list", place, line, column)
			}
		}
		_, exempt := birthdayExempt[path]
		for offset, problem := range birthdayProblems(string(data), strings.HasSuffix(path, "_test.go")) {
			key := path + "|" + problem.call
			if _, excused := birthdayExceptions[key]; excused {
				used[key] = true
				continue
			}
			if exempt {
				continue
			}
			line, column := lineColumn(string(data), offset)
			t.Errorf("%s:%d:%d: %s (%s)", place, line, column, problem.category, problem.call)
		}
	}
	// An exception that nothing uses any more hides nothing, and is removed.
	for key := range birthdayExceptions {
		if !used[key] {
			t.Errorf("birthdayExceptions has %q, and no tracked file builds that birthday any more", key)
		}
	}
	// The scan must see the numbers the repository uses, or it scans nothing.
	if checked < len(listed)/2 {
		t.Errorf("the scan found %d valid numbers in %d tracked files, where the inventory lists %d: it does not cover the repository", checked, len(files), len(listed))
	}
	t.Logf("%d tracked files, %d valid numbers, %d in the inventory", len(files), checked, len(listed))
}

// trackedFiles lists the files git tracks, at the repository root, in
// alphabetical order.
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
	sort.Strings(files)
	return files
}

// caseIDs gives the ids of the cases of a fixture group.
func caseIDs(t *testing.T, group string) map[string]bool {
	t.Helper()
	ids := map[string]bool{}
	for _, c := range readGroup(t, group) {
		ids[c.ID] = true
	}
	return ids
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

// digitsAsRead is text with every digit where the scan can read it: a decimal
// digit of any script, and a digit behind a Go or JSON escape (\uXXXX,
// \UXXXXXXXX, \xXX and the three-digit octal form), become an ASCII digit at
// the byte where it started. An escaped separator becomes that separator. The
// other bytes of an escape become 0, which joins digits like a separator
// does. The length does not change, so offsets hold.
func digitsAsRead(text string) string {
	out := []byte(text)
	for i, r := range text {
		if r < utf8.RuneSelf {
			continue
		}
		value, isDigit := digitValue(r)
		if !isDigit {
			continue
		}
		out[i] = '0' + value
		for j := i + 1; j < i+utf8.RuneLen(r); j++ {
			out[j] = 0
		}
	}
	for i := 0; i < len(out); i++ {
		if out[i] != '\\' || i+1 >= len(out) {
			continue
		}
		var digits string
		base := 16
		switch out[i+1] {
		case 'u':
			digits = sliceOf(out, i+2, 4)
		case 'U':
			digits = sliceOf(out, i+2, 8)
		case 'x':
			digits = sliceOf(out, i+2, 2)
		case '0':
			// An octal escape is three digits. A digit or a separator is a
			// byte of the ASCII range, so its first digit is a 0.
			digits, base = sliceOf(out, i+1, 3), 8
		default:
			continue
		}
		if digits == "" {
			continue
		}
		n, err := strconv.ParseUint(digits, base, 32)
		if err != nil {
			continue
		}
		r := rune(n)
		value, isDigit := digitValue(r)
		switch {
		case isDigit:
			out[i] = '0' + value
		case r == '.' || r == '-' || r == ' ' || r == '/':
			out[i] = byte(r)
		default:
			continue
		}
		// The escape is the backslash and its digits, with a kind letter
		// before them in every form but the octal one.
		end := i + 1 + len(digits)
		if out[i+1] != '0' {
			end++
		}
		for j := i + 1; j < end; j++ {
			out[j] = 0
		}
	}
	return string(out)
}

// digitValue gives the value of a decimal digit of any script (Unicode
// category Nd): ASCII, Arabic-Indic in both forms, Devanagari, and so on.
func digitValue(r rune) (byte, bool) {
	if r >= '0' && r <= '9' {
		return byte(r - '0'), true
	}
	if !unicode.IsDigit(r) {
		return 0, false
	}
	// A script writes its ten digits as ten consecutive code points.
	zero := r
	for unicode.IsDigit(zero) {
		zero--
	}
	return byte(r - zero - 1), true
}

// sliceOf gives the n bytes of out that start at from, or "" where out ends.
func sliceOf(out []byte, from, n int) string {
	if from+n > len(out) {
		return ""
	}
	return string(out[from : from+n])
}

var (
	// In a test file, every call that builds a birthday counts, whatever its
	// other arguments are.
	testBornWithYear = regexp.MustCompile(`\bBorn(?:On|InYear)\(\s*([0-9]+)`)
	testBornUnknown  = regexp.MustCompile(`\bBornUnknown\(`)
	// In any other file, a Go call counts when every argument is a literal:
	// an example that makes a number. Prose that names the functions, with a
	// parameter in the place of an argument, is not one.
	docBornOn      = regexp.MustCompile(`\bBornOn\(\s*([0-9]+)\s*,\s*[\w.]+\s*,\s*[0-9]+\s*\)`)
	docBornInYear  = regexp.MustCompile(`\bBornInYear\(\s*([0-9]+)\s*,\s*[0-9]+\s*\)`)
	docBornUnknown = regexp.MustCompile(`\bBornUnknown\(\s*[0-9]+\s*\)`)
	// PHP's create, with a date literal and, when written, a sequence.
	phpCreate = regexp.MustCompile(`\bcreate\(\s*['"]([0-9]{4})-([0-9]{2})-([0-9]{2})['"]\s*(?:,\s*(-?[0-9]+))?`)
)

// birthdayProblem is a call the third rule forbids.
type birthdayProblem struct {
	call     string
	category string
}

// birthdayProblems gives where source builds a birthday the third rule
// forbids, with the call and the category. A year written as 0 is no birthday.
// A year after 2099 has not happened when the safe years have.
//
// In a test file every call counts. In any other file, a Go call counts when
// all its arguments are literals, and PHP's create counts with a date
// literal: what it flags there is the number PHP would make, read as the
// register's format reads it. PHP takes the last two digits of a four-digit
// year, so a call with 1899 or 2199 makes the number of 1999 or 2099.
func birthdayProblems(source string, testFile bool) map[int]birthdayProblem {
	found := map[int]birthdayProblem{}
	before := "a birthday built from a date before " + strconv.Itoa(firstSafeYear) + ", which the register assigns numbers for"
	unknown := "a birthday built from an unknown year: those series are in use"
	if testFile {
		for _, where := range testBornWithYear.FindAllStringSubmatchIndex(source, -1) {
			if year, _ := strconv.Atoi(source[where[2]:where[3]]); year != 0 && year < firstSafeYear {
				found[where[0]] = birthdayProblem{source[where[0]:where[1]], before}
			}
		}
		for _, where := range testBornUnknown.FindAllStringIndex(source, -1) {
			found[where[0]] = birthdayProblem{source[where[0]:where[1]], unknown}
		}
		return found
	}
	for _, pattern := range []*regexp.Regexp{docBornOn, docBornInYear} {
		for _, where := range pattern.FindAllStringSubmatchIndex(source, -1) {
			if year, _ := strconv.Atoi(source[where[2]:where[3]]); year != 0 && year < firstSafeYear {
				found[where[0]] = birthdayProblem{source[where[0]:where[1]], before}
			}
		}
	}
	for _, where := range docBornUnknown.FindAllStringIndex(source, -1) {
		found[where[0]] = birthdayProblem{source[where[0]:where[1]], unknown}
	}
	for _, where := range phpCreate.FindAllStringSubmatchIndex(source, -1) {
		year, _ := strconv.Atoi(source[where[2]:where[3]])
		month, _ := strconv.Atoi(source[where[4]:where[5]])
		day, _ := strconv.Atoi(source[where[6]:where[7]])
		// Without a written sequence, take the lowest one the register
		// assigns: the call is a complete recipe for a number.
		sequence := 1
		if where[8] >= 0 {
			sequence, _ = strconv.Atoi(source[where[8]:where[9]])
		}
		for _, kind := range []int{1, 2, 4, 5} {
			if reason, breaks := breaksRule(createOracle(year, month, day, sequence, kind, month == 0)); breaks {
				found[where[0]] = birthdayProblem{source[where[0]:where[1]], "a number PHP makes for " + reason}
				break
			}
		}
	}
	return found
}

// The scan is a guard, so its own reading is checked: with one number of the
// inventory, written in every spelling the scan claims to read, and with
// calls that make a number for a date that has passed, in a guide and in
// PHP.
func TestTheScanReadsEverySpelling(t *testing.T) {
	digits := pick(t, keyMale).Value
	eastern := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return 0x06f0 + (r - '0')
		}
		return r
	}, digits)
	first := digits[0]
	spellings := map[string]string{
		"with dots":            human(digits),
		"Eastern Arabic-Indic": eastern,
		"Devanagari":           strings.Map(func(r rune) rune { return 0x0966 + (r - '0') }, digits),
		"octal escapes":        `\` + fmt.Sprintf("%03o", first) + digits[1:],
		"an escaped separator": digits[:4] + `\x2d` + digits[4:],
		"a JSON escape":        `\u` + fmt.Sprintf("%04x", first) + digits[1:],
		"a hex escape":         `\x` + fmt.Sprintf("%02x", first) + digits[1:],
	}
	for name, text := range spellings {
		shapes := numberShapes(digitsAsRead("n = " + text + ";"))
		if len(shapes) != 1 || shapes[4] != digits {
			t.Errorf("%s: the scan does not read the number (%d shapes found)", name, len(shapes))
		}
	}
}

func TestTheScanSeesTheCallsThatMakeANumber(t *testing.T) {
	seen := map[string]bool{}
	for offset, problem := range birthdayProblems(`rrn.Create(rrn.BornOn(1983, time.September, 17), 997, rrn.KindRijksregisternummer)
rrn.Create(rrn.BornInYear(1983, 99), 1, rrn.KindRijksregisternummer)
rrn.Create(rrn.BornUnknown(37), 1, rrn.KindRijksregisternummer)
RijksregisternummerHelper::create('1983-09-17', 997, RijksregisternummerHelper::TYPE_RIJKSREGISTERNUMMER)
Rijksregisternummer::create('2000-02-29')`, false) {
		_ = offset
		seen[problem.call] = true
	}
	for _, call := range []string{
		"BornOn(1983, time.September, 17)", "BornInYear(1983, 99)", "BornUnknown(37)",
		"create('1983-09-17', 997", "create('2000-02-29'",
	} {
		if !seen[call] {
			t.Errorf("the scan does not flag %s", call)
		}
	}
	// Prose and recipes for numbers the register never assigns.
	quiet := `| rrn.BornUnknown(dayDigits) | The same as BornInYear(1900, dayDigits) | '0000-00-DD' |
rrn.Create(rrn.BornOn(2093, time.September, 17), 2, rrn.KindRijksregisternummer)
create('2093-02-30', 1)
create('2093-09-17', 0) or create('2093-09-17', 999)
create('1899-02-30', 998)
create('2199-10-19', 2)
create('2093-09-17', -997)`
	for offset, problem := range birthdayProblems(quiet, false) {
		t.Errorf("the scan flags %q at %d in prose and recipes for numbers the register never assigns", problem.call, offset)
	}
	// In a test file every call counts, with a variable for the month.
	if len(birthdayProblems("rrn.BornOn(1983, m, d)", true)) != 1 || len(birthdayProblems("rrn.BornOn(2093, m, d)", true)) != 0 {
		t.Error("in a test file, the scan does not follow the year of every call")
	}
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

// reliedUpon says why the rule relies on a number the format rejects, and
// false when it relies on nothing about it. A number with a day above 31 may
// be somebody's: the register issues those for a person whose birth date is
// unknown, and PHP's rejection of them is wider than the register's.
func reliedUpon(d string) (reason string, ok bool) {
	switch formatError(d) {
	default:
		return "a number the format accepts", false
	case rrn.ErrInvalidChecksum:
		return "a number with a wrong check digit", true
	case rrn.ErrInvalidMonth:
		return "a number with a month outside the four bands", true
	case rrn.ErrSequenceOutOfRange:
		return "a number with a sequence of 000 or 999", true
	case rrn.ErrInvalidDate:
		if atoi(d[4:6]) <= 31 {
			return "a number for a date that does not exist, with a day of 31 or less", true
		}
		return "a number with a day above 31, which the register issues for a person whose birth date is unknown", false
	}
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
