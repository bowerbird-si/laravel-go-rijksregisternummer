package rrn_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// No real person's register number appears in this repository. A register
// number is made from a birthday, a sequence and a kind, and a made-up one can
// still be somebody's: the register has assigned numbers for every past day.
// So every number in the repository follows one rule, shared with the Rust
// port that owns the fixtures:
//
//   - every number PHP's isValid accepts is for a birth date that has not
//     happened yet: a year from 2090 to 2099, complete or not. That is a
//     guarantee for a time, not for good: review it before 2090.
//   - every other number-shaped value is one the register never assigns, by
//     the owner's rule, which this file applies with arithmetic of its own:
//     its check digits are wrong on both bases, its sequence is 000 or 999,
//     or every reading of it that has right check digits is for a calendar
//     date that does not exist, with a month of 1 to 12 and a day of 31 or
//     less, or for a year from 2090 on. Nothing else is relied on: not a
//     month outside the four bands, and not a day of 0 or above 31, which
//     the register issues to a person whose birth date is unknown.
//   - every number-shaped value in the repository is in the inventory,
//     testdata/conformance/synthetic.json: a number PHP's create made of
//     made-up inputs, or a value derived from one.
//   - no file builds a birthday from a date before 2090, or from an unknown
//     year, outside the lines that say they make no number.
//
// A top sequence number such as 997 is not a guarantee: the register documents
// days on which it ran out of sequence numbers, and its list changes.
//
// TestNoRealPersonsNumber keeps it so, and reads nothing through the package's
// own parser, so a bug in it cannot hide a number:
//
//  1. The inventory obeys the rule. Each number is the one PHP's create makes
//     of its inputs, with a kind the format knows. Each derived value is the
//     one its named rule makes of its number, or, for the one rule that says
//     so, of the input of the one case it names.
//  2. Every number-shaped value in every tracked file, in every file name and
//     in the text of every symbolic link is in the inventory. One exception:
//     inside a longer run of digits, a value the register never assigns needs
//     no entry.
//  3. No tracked file builds a birthday the port makes a number of, from a
//     date before 2090 or from an unknown year. A line of Go code that holds
//     such a call and makes no number ends with a line comment that starts
//     with "// privacy-scan: makes no number", gives the number of calls it
//     excuses and the reason. The marker counts only as a comment of the Go
//     code, not as text in a string, and its count must be the number of
//     calls starting on its line that it can excuse: a call written in a string is
//     never excused. In a file that is not Go it has no authority, and the
//     text a symbolic link points to is not Go code, whatever the link's
//     name.
//
//     A number is read as Go reads an integer literal, in any base it is
//     written in. In a test file every call counts whose year starts with a
//     digit or with a sign and a digit; an argument that is no literal is
//     taken for a value the port accepts. A list is no call that Go refuses
//     for what its scanner sees: a token Go does not read, a semicolon
//     between the arguments, the operators ++ and -- outside every
//     parenthesis, bracket and brace of an argument, a delimiter left open
//     or closed by another, an argument missing or one too many. An
//     argument that is no whole expression is not seen as such, and counts.
//     In any other file, a guide or the README, a Go call counts when all
//     its arguments are integer literals without a sign, and its month may
//     be the name of a month; a call may end with a comma, as Go allows.
//     PHP's create counts with a date literal. A Go call in a guide is judged
//     by what the port makes of it. What PHP's create flags there is judged
//     from the inputs, as PHP would read them and by the owner's rule, with
//     the kind the call writes or PHP's default, without a number worked out.
//
// A number-shaped value is 11 digits in a row, the yy.mm.dd-nnn.cc form, or,
// inside a longer run, 11 digits with the check digits the format computes;
// a digit may be in any script, behind an escape, or percent-encoded. Two
// things are left alone: a hash of 40 or 64 hexadecimal characters, and the
// time in a Go pseudo-version where a tracked regular file named go.mod or
// go.sum has a version. A symbolic link with such a name is read by its text.
//
// The scan is a backstop, not a proof, and a plain one: it reads text, it
// does not find a number that is split across lines, built at run time or
// encoded in a way it does not decode, and it is reviewed before 2090. A
// finding names the file by its number in the list of `git ls-files`, with
// the line, the byte and fixed words, so that it does not print what it
// found.

// firstSafeYear and lastSafeYear are the birth years of a valid made-up
// number. Nobody is born in them yet. Review before the first one.
const firstSafeYear, lastSafeYear = 2090, 2099

const (
	inventoryFile   = "testdata/conformance/synthetic.json"
	createCasesFile = "testdata/conformance/create.json"
)

// A line of Go code that holds a call the third rule forbids, and makes no
// number anybody could hold, says so at its end: a line comment that starts
// with "// privacy-scan: makes no number", then gives the number of calls it
// excuses and the reason. The count keeps a call added later to the same line
// from being excused with the first. The marker is put together here, so that
// this file does not carry a whole one on a line of its own.
const (
	markerHead = "// privacy-"
	markerTail = "scan: makes no number, "
)

var noNumberMarker = regexp.MustCompile(regexp.QuoteMeta(markerHead+markerTail) + `([0-9]+) calls?: \S.*`)

// A finding is what the scan reports: a place and a category, made as the
// header of this file says.
type finding struct {
	place    string
	category string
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

type createInput struct {
	Birthday string `json:"birthday"`
	Sequence int    `json:"sequence"`
	Type     *int   `json:"type"` // nil for PHP's default, 1
}

func TestNoRealPersonsNumber(t *testing.T) {
	findings := scanRepository(t, ".", firstSafeYear)
	for _, f := range findings {
		t.Errorf("%s: %s", f.place, f.category)
	}
	if len(findings) > 0 {
		t.Log("tracked file N is line N of the output of: git ls-files")
	}
}

// scanRepository runs the three checks on the repository at root and returns
// what it found. The tests of the scan call it on a copy with a later year: a
// number of the inventory then counts as one the register could assign, and no
// number for a passed date has to be made to see the scan report one.
func scanRepository(t *testing.T, root string, firstSafe int) []finding {
	t.Helper()
	var found []finding
	add := func(place, category string) { found = append(found, finding{place, category}) }

	registered := scanInventory(t, root, firstSafe, add)

	seen := 0
	for i, path := range trackedFiles(t, root) {
		// A file is named by its number in the list only. Its path can be a
		// number, or name one: the list of `git ls-files` says which it is.
		file := fmt.Sprintf("tracked file %d", i+1)
		for offset, category := range unlisted(path, registered, firstSafe) {
			add(fmt.Sprintf("%s (name, byte %d)", file, offset), category)
		}
		text, kind := readTracked(t, filepath.Join(root, path), file)
		switch kind {
		case trackedMissing:
			add(file, "is tracked and is missing on disk")
			continue
		case trackedOther:
			add(file, "is neither a regular file nor a symbolic link, so the scan cannot read it")
			continue
		}
		text = moduleText(path, kind, text)
		seen += len(numberShapes(text))
		for offset, category := range unlisted(text, registered, firstSafe) {
			line, column := lineColumn(text, offset)
			add(fmt.Sprintf("%s:%d:%d", file, line, column), category)
		}
		for offset, category := range callFindings(text, path, kind == trackedRegular, firstSafe) {
			line, column := lineColumn(text, offset)
			add(fmt.Sprintf("%s:%d:%d", file, line, column), category)
		}
	}
	// The scan must see the numbers the repository uses, or it scans nothing.
	if seen < len(registered)/2 {
		add("the scan", fmt.Sprintf("found %d number-shaped values where the inventory lists %d: it does not cover the repository", seen, len(registered)))
	}
	return found
}

// The kinds of tracked file.
const (
	trackedOther = iota
	trackedMissing
	trackedRegular
	trackedLink
)

// readTracked gives the text of a tracked file: its content, or for a symbolic
// link the text it points to, which is what git tracks. Its errors say the
// kind of the failure, never the system's message, which holds the path.
func readTracked(t *testing.T, path, place string) (string, int) {
	t.Helper()
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", trackedMissing
	case err != nil:
		t.Fatalf("%s: cannot be examined: %s", place, errKind(err))
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			t.Fatalf("%s: is a symbolic link whose text cannot be read: %s", place, errKind(err))
		}
		return target, trackedLink
	case info.Mode().IsRegular():
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: cannot be read: %s", place, errKind(err))
		}
		return string(data), trackedRegular
	}
	return "", trackedOther
}

func errKind(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "it is not there"
	case errors.Is(err, fs.ErrPermission):
		return "permission is denied"
	case errors.Is(err, fs.ErrInvalid):
		return "its name is not valid"
	}
	return "the system gives another error"
}

// moduleText leaves the time of a Go pseudo-version out of the text of a
// tracked regular file named go.mod or go.sum, and out of the text of no
// other tracked thing: a symbolic link with such a name is read by the text
// it points to, as every link is.
func moduleText(path string, kind int, text string) string {
	if kind != trackedRegular {
		return text
	}
	switch filepath.Base(path) {
	case "go.mod":
		return withoutModTimestamp(text)
	case "go.sum":
		return withoutSumTimestamp(text)
	}
	return text
}

// trackedFiles lists the files git tracks at root, in alphabetical order.
func trackedFiles(t *testing.T, root string) []string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Skip("not a git checkout: the scan needs the list of tracked files")
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git cannot list the tracked files: %s", errKind(err))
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
	slices.Sort(files)
	return files
}

func readInventory(t *testing.T, root string) inventory {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, inventoryFile))
	if err != nil {
		t.Fatalf("the inventory cannot be read (run scripts/kit parity sync): %s", errKind(err))
	}
	var inv inventory
	if err := json.Unmarshal(raw, &inv); err != nil {
		t.Fatal("the inventory cannot be decoded")
	}
	if len(inv.Numbers) == 0 {
		t.Fatal("the inventory has no numbers")
	}
	return inv
}

// createInputs gives the input of every case of the create group by id.
func createInputs(t *testing.T, root string) map[string]createInput {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, createCasesFile))
	if err != nil {
		t.Fatalf("the create cases cannot be read: %s", errKind(err))
	}
	var file struct {
		Cases []struct {
			ID    string      `json:"id"`
			Input createInput `json:"input"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal("the create cases cannot be decoded")
	}
	inputs := make(map[string]createInput, len(file.Cases))
	for _, c := range file.Cases {
		inputs[c.ID] = c.Input
	}
	return inputs
}

// elevenASCII reports whether s is exactly 11 ASCII digits.
func elevenASCII(s string) bool {
	if len(s) != 11 {
		return false
	}
	for i := range len(s) {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

// scanInventory runs the first check, and returns every number-shaped value
// the inventory lists.
func scanInventory(t *testing.T, root string, firstSafe int, add func(place, category string)) map[string]bool {
	t.Helper()
	inv := readInventory(t, root)
	registered := map[string]bool{}
	register := func(text string) {
		for _, s := range numberShapes(text) {
			registered[s.digits] = true
		}
	}

	kinds, categories := map[int]bool{}, map[string]bool{}
	for i, key := range slices.Sorted(maps.Keys(inv.Numbers)) {
		n := inv.Numbers[key]
		row := fmt.Sprintf("inventory row %d", i+1)
		if phpCreate(n.Birthday, n.Sequence, n.Type) != n.Value {
			add(row, "is not the number PHP's create makes of its inputs")
		}
		if _, known := kindOffset(n.Type); !known {
			add(row, "has a type that is no kind of number")
		}
		if !elevenASCII(n.Value) {
			add(row, "is not 11 digits")
			continue
		}
		if (n.IsValid == "valid") != (formatError(n.Value) == nil) {
			add(row, "has an isValid category that disagrees with its number")
		}
		if !unassignable(n.Value, firstSafe) {
			add(row, "is "+assignable(n.Value))
		}
		// A number for a date that has passed, or for an unknown year, is kept
		// as raw digits: the port refuses to build its birthday, so it comes
		// only with a sequence the register never assigns.
		if year, month, day, _, isDate := birthParts(n.Birthday); isDate && passedOrUnknown(year, month, day, firstSafe) &&
			(n.IsValid != "invalid" || n.Sequence >= 1 && n.Sequence <= 998) {
			add(row, "is for a date that has passed or an unknown year, and is not kept raw: marked invalid, with a sequence the register never assigns")
		}
		register(n.Value)
		kinds[n.Type], categories[n.IsValid] = true, true
	}
	if !kinds[1] || !kinds[2] || !kinds[4] || !kinds[5] {
		add("the inventory", "makes no number of every kind")
	}
	for category := range categories {
		if category != "valid" && category != "invalid" && category != "throws" {
			add("the inventory", "has an isValid category that is neither valid, invalid nor throws")
		}
	}

	cases := createInputs(t, root)
	for i, name := range slices.Sorted(maps.Keys(inv.Derived)) {
		d := inv.Derived[name]
		row := fmt.Sprintf("derived row %d", i+1)
		text, _ := d.Value.(string)
		for _, s := range numberShapes(text) {
			if !unassignable(s.digits, firstSafe) {
				add(row, "holds "+assignable(s.digits))
			}
		}
		rule, known := derivations[name]
		switch {
		case !known:
			add(row, "has no rule here: add it next to the one in the fixtures' generator")
		case rule.how != d.How:
			add(row, "is described otherwise in the inventory than by its rule here")
		}
		if !known {
			continue
		}
		if rule.ofCase != "" || strings.HasPrefix(d.Of, "the input of case ") {
			// What PHP's create makes of the input of the one case the rule
			// names, which is no listed number.
			in, ok := cases[rule.ofCase]
			if d.Of != "the input of case "+rule.ofCase || !ok || rule.make != nil {
				add(row, "does not come from the input of the case its rule names")
			} else if phpCreate(in.Birthday, in.Sequence, kindOf(in)) != text {
				add(row, "is not what PHP's create makes of the input of its case")
			}
		} else if base, ok := inv.Numbers[d.Of]; !ok || rule.make == nil {
			add(row, "comes from a name that is neither a number of the inventory nor the input of a case")
		} else if !elevenASCII(base.Value) {
			add(row, "comes from a number that is not 11 digits, so its rule cannot make anything of it")
		} else if rule.make(base.Value) != text {
			add(row, "is not what its rule makes of the number it names")
		}
		register(text)
	}
	return registered
}

func kindOf(in createInput) int {
	if in.Type == nil {
		return 1
	}
	return *in.Type
}

// passedOrUnknown reports whether the port must never build this birthday: a
// number made from it is for a date that has passed, or for an unknown year.
func passedOrUnknown(year, month, day, firstSafe int) bool {
	if month == 0 {
		return year%100 == 0 || year >= 1900 && year <= 2099 && year < firstSafe && day <= 99
	}
	return realDate(year, month, day) && year >= 1900 && year <= 2099 && year < firstSafe
}

// A derivation is a named rule of the inventory's derived values. The names
// and the rules are those of the fixtures' generator; a new one is added in
// both places.
type derivation struct {
	how string
	// make gives what the rule makes of the number it names. It is nil for
	// the one rule that takes the input of a case instead.
	make func(origin string) string
	// ofCase is that case's id, for the one rule that takes a case's input.
	ofCase string
}

func group(origin string, from, to int) string { return origin[from:to] }

var derivations = map[string]derivation{
	"a_human":  {"human format yy.mm.dd-nnn.cc", func(o string) string { return human(o) }, ""},
	"a_spaces": {"groups joined by spaces", func(o string) string { return spaced(o) }, ""},
	"a_dots_space_dash": {"groups joined by dots, a space and a dash", func(o string) string {
		return group(o, 0, 2) + "." + group(o, 2, 4) + "." + group(o, 4, 6) + " - " + group(o, 6, 9) + "." + group(o, 9, 11)
	}, ""},
	"a_leading_space":  {"leading space", func(o string) string { return " " + o }, ""},
	"a_trailing_space": {"trailing space", func(o string) string { return o + " " }, ""},
	"a_slash":          {"slash after the fourth digit", func(o string) string { return group(o, 0, 4) + "/" + group(o, 4, 11) }, ""},
	"a_tab":            {"trailing tab", func(o string) string { return o + "\t" }, ""},
	"a_letters":        {"prefix abc", func(o string) string { return "abc" + o }, ""},
	"a_arabic_indic":   {"each digit replaced by an Arabic-Indic digit", func(o string) string { return inScript(0x0660, o) }, ""},
	"a_mixed_nondigits": {"a newline, a backspace and a non-ASCII letter inserted", func(o string) string {
		return group(o, 0, 3) + "\n" + group(o, 3, 7) + "\b" + group(o, 7, 9) + "é" + group(o, 9, 11)
	}, ""},
	"a_ten_digits":       {"last digit dropped", func(o string) string { return group(o, 0, 10) }, ""},
	"a_twelve_digits":    {"a 7 appended", func(o string) string { return o + "7" }, ""},
	"a_trailing_newline": {"trailing LF", func(o string) string { return o + "\n" }, ""},
	"a_trailing_crlf":    {"trailing CRLF", func(o string) string { return o + "\r\n" }, ""},
	"a_leading_newline":  {"leading LF", func(o string) string { return "\n" + o }, ""},
	"a_wrong_check":      {"last check digit plus one, modulo ten", func(o string) string { return group(o, 0, 10) + string('0'+(o[10]-'0'+1)%10) }, ""},
	// What PHP's create makes of the input of case create-sequence-1000, which
	// is no listed number: a sequence of four digits.
	"case-create-sequence-1000": {"PHP create() output for a made-up case input", nil, "create-sequence-1000"},
}

func inScript(zero rune, digits string) string {
	return strings.Map(func(r rune) rune { return zero + (r - '0') }, digits)
}

// A numberShape is a number-shaped value in text, at the offset of its first
// digit.
type numberShape struct {
	digits string
	// longer: the value is one reading of a run of digits that has more than
	// one, such as a timestamp or a longer number: it passes when the
	// register never assigns it. A value that is a number on its own must be
	// in the inventory.
	longer bool
}

var hexRun = regexp.MustCompile(`[0-9A-Fa-f]+`)

// withoutHexIds replaces a commit id or a checksum, a token of 40 or 64
// hexadecimal characters with a letter in it, with something that is no digit.
// Any other hexadecimal token is read as digits.
func withoutHexIds(text string) string {
	return hexRun.ReplaceAllStringFunc(text, func(token string) string {
		if (len(token) == 40 || len(token) == 64) && strings.ContainsAny(token, "abcdefABCDEF") {
			return strings.Repeat("g", len(token))
		}
		return token
	})
}

// numberShapes gives every number-shaped value of text, as the header of this
// file defines them. Digits are read after decoding: a digit written in
// another script or behind an escape is a digit, and the rest of its encoding
// separates it from nothing.
func numberShapes(text string) map[int]numberShape {
	decoded := []byte(withoutHexIds(read(text)))
	shapes := map[int]numberShape{}
	for start := 0; start < len(decoded); {
		if !isDigit(decoded[start]) {
			start++
			continue
		}
		// A run of digits with separators between them: the digits, where each
		// starts, and how many separators follow each.
		var digits []byte
		var offsets, gaps []int
		end := start
	walk:
		for end < len(decoded) {
			b := decoded[end]
			switch {
			case b == pad:
				end++
			case isDigit(b):
				digits = append(digits, b)
				offsets = append(offsets, end)
				gaps = append(gaps, 0)
				end++
			case isSeparator(b):
				if len(digits) > 0 {
					gaps[len(gaps)-1]++
				}
				end++
			default:
				break walk
			}
		}
		n := len(digits)
		for k := 0; k+11 <= n; k++ {
			window := string(digits[k : k+11])
			inARow := (k == 0 || gaps[k-1] > 0) && (k+11 == n || gaps[k+10] > 0)
			form := grouped(gaps, k)
			for i := 0; i < 10 && inARow; i++ {
				inARow = gaps[k+i] == 0
			}
			switch {
			case inARow, form, n == 11 && formatError(window) == nil:
				shapes[offsets[k]] = numberShape{digits: window}
			case formed(window), formatError(window) == nil:
				shapes[offsets[k]] = numberShape{digits: window, longer: true}
			}
		}
		start = end
	}
	return shapes
}

func isSeparator(b byte) bool {
	switch b {
	case '.', '-', ' ', '/', ':', '|', '_', ',':
		return true
	}
	// The bytes of a character of another script that is not a digit.
	return b >= utf8.RuneSelf
}

// grouped reports whether the eleven digits that start at the k-th have a
// separator after the second, the fourth, the sixth and the ninth, and
// nowhere else between them: the yy.mm.dd-nnn.cc form.
func grouped(gaps []int, k int) bool {
	for i := 0; i < 10; i++ {
		switch i {
		case 1, 3, 5, 8:
			if gaps[k+i] == 0 {
				return false
			}
		default:
			if gaps[k+i] != 0 {
				return false
			}
		}
	}
	return true
}

// formed reports whether the last two digits are the check digits the format
// computes for the first nine: a number the register could have made, whether
// or not its date exists.
func formed(d string) bool {
	base, check := atoi(d[0:9]), atoi(d[9:11])
	return check == 97-base%97 || laterFormula(base, check)
}

// unassignable is the owner's rule for 11 digits, decided with arithmetic of
// its own and not with the package's parser, as the owner decides it: a
// number whose check digits are wrong on both bases is not issued, and a
// sequence of 000 or 999 is not. Otherwise every reading whose check digits
// are right must be for a date that cannot be anyone's: a calendar date that
// does not exist, with a month of 1 to 12 and a day of 31 or less, or a year
// from firstSafe on. Nothing else is relied on: not a month outside the four
// bands, and not a day of 0 or above 31, which the register issues for a
// person whose birth date is unknown. Text that is not 11 digits is no
// number at all.
func unassignable(d string, firstSafe int) bool {
	if !elevenASCII(d) {
		return true
	}
	yy, month, day := atoi(d[0:2]), atoi(d[2:4]), atoi(d[4:6])
	if sequence := atoi(d[6:9]); sequence == 0 || sequence == 999 {
		return true
	}
	base, check := atoi(d[0:9]), atoi(d[9:11])
	nobodys := func(year int) bool {
		if year >= firstSafe {
			return true
		}
		return month >= 1 && month <= 12 && day >= 1 && day <= 31 && !realDate(year, month, day)
	}
	for _, born19 := range []bool{true, false} {
		right := check == 97-base%97
		if !born19 {
			right = laterFormula(base, check)
		}
		if right && !nobodys(century(yy, !born19)) {
			return false
		}
	}
	return true
}

// assignable names what 11 digits are when the register could assign them.
func assignable(d string) string {
	if formatError(d) == nil {
		yy, mm := atoi(d[0:2]), atoi(d[2:4])
		if band(mm) == 0 && yy == 0 {
			return "a valid number of the series for an unknown birth year, which the register assigns"
		}
		return "a valid number for a birth date that has passed, which the register assigns numbers for"
	}
	if day := atoi(d[4:6]); day == 0 || day > 31 {
		return "a number-shaped value with a day of 0 or above 31, which the register issues"
	}
	return "a number-shaped value with an encoded month that is no calendar month, which nothing rules out"
}

// unlisted gives what text holds that the inventory does not list, with the
// offset of each and its category.
func unlisted(text string, registered map[string]bool, firstSafe int) map[int]string {
	found := map[int]string{}
	for offset, s := range numberShapes(text) {
		if registered[s.digits] || s.longer && unassignable(s.digits, firstSafe) {
			continue
		}
		switch {
		case formatError(s.digits) == nil && unassignable(s.digits, firstSafe):
			found[offset] = "holds a valid number for a year from " + strconv.Itoa(firstSafe) + " on that the inventory does not list"
		case unassignable(s.digits, firstSafe):
			found[offset] = "holds a number-shaped value that the inventory does not list"
		default:
			found[offset] = "holds " + assignable(s.digits) + ", and the inventory does not list it"
		}
	}
	return found
}

// withoutSumTimestamp replaces the time of the pseudo-version that is the
// version of a record of text, go.sum: a module path, a version with /go.mod
// after it or without, and a hash that starts with h1:. Any other line of the
// file stays as it is, a line of another count of fields with it. The length
// of every line stays.
func withoutSumTimestamp(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		words := wordsOf(line)
		if len(words) == 3 && strings.HasPrefix(words[2].text, "h1:") {
			lines[i] = maskCore(line, words[1].at, strings.TrimSuffix(words[1].text, "/go.mod"))
		}
	}
	return strings.Join(lines, "\n")
}

// A word is a field of a line of go.sum, with the offset where it starts.
type word struct {
	text string
	at   int
}

// wordsOf gives the fields of line as the Go command reads those of a line
// of go.sum, with strings.Fields: runs of characters that are not white
// space by Unicode's rule, which is more than the blank, the tab and the
// return.
func wordsOf(line string) []word {
	var words []word
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		j := i
		for j < len(line) {
			r, size := utf8.DecodeRuneInString(line[j:])
			if unicode.IsSpace(r) {
				break
			}
			j += size
		}
		words = append(words, word{line[i:j], i})
		i = j
	}
	return words
}

// withoutModTimestamp replaces the time of each Go pseudo-version that is the
// version of a directive of text, go.mod: the version of a require or an
// exclude line, of each side of a replace line that has one, and of a
// retract, in a block or not. A file Go refuses is left as it is, so its
// comments, module paths and any other text stay. The length of every line
// stays.
func withoutModTimestamp(text string) string {
	versions, ok := modVersions(text)
	if !ok {
		return text
	}
	lines := strings.Split(text, "\n")
	for _, v := range versions {
		core, _ := modString(v.token)
		at := v.token.at
		if strings.HasPrefix(v.token.text, `"`) {
			// The version starts after the quote. One written with escapes is
			// left as it is, and read: where the time is in it is not told.
			at++
			if v.token.text[1:len(v.token.text)-1] != core {
				continue
			}
		}
		lines[v.line] = maskCore(lines[v.line], at, core)
	}
	return strings.Join(lines, "\n")
}

// A modToken is a token of go.mod: its text, with its quotes when it is a
// quoted string, and the offset where it starts.
type modToken struct {
	text string
	at   int
}

// modLineTokens gives the tokens of one line of go.mod that are code, as the
// lexer of golang.org/x/mod/modfile reads them (read.go, v0.43.0): a bracket
// or a comma of one byte, a quoted string as one token with its quotes, and
// any other run of printable characters that are not blanks. A comment runs
// to the end of the line. ok is false when Go refuses the line: a comment
// between stars, a string that does not end on the line, or a character Go
// does not read.
func modLineTokens(line string) ([]modToken, bool) {
	var tokens []modToken
	for i := 0; i < len(line); {
		switch c := line[i]; {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(line[i:], "//"):
			return tokens, true
		case strings.HasPrefix(line[i:], "/*"):
			return nil, false
		case strings.ContainsRune("()[]{},", rune(c)):
			tokens = append(tokens, modToken{line[i : i+1], i})
			i++
		case c == '"' || c == '`':
			j := i + 1
			for j < len(line) && line[j] != c {
				if line[j] == '\\' && c == '"' {
					j++
				}
				j++
			}
			if j >= len(line) {
				return nil, false
			}
			tokens = append(tokens, modToken{line[i : j+1], i})
			i = j + 1
		default:
			j := i
			for j < len(line) {
				r, size := utf8.DecodeRuneInString(line[j:])
				if !modIdentRune(r) || strings.HasPrefix(line[j:], "//") || strings.HasPrefix(line[j:], "/*") {
					break
				}
				j += size
			}
			if j == i {
				return nil, false
			}
			tokens = append(tokens, modToken{line[i:j], i})
			i = j
		}
	}
	return tokens, true
}

// modIdentRune reports whether Go reads r as part of a word of go.mod: a
// printable character that is no blank, bracket or comma.
func modIdentRune(r rune) bool {
	switch r {
	case '(', ')', '[', ']', '{', '}', ',':
		return false
	}
	return unicode.IsPrint(r) && !unicode.IsSpace(r)
}

// A modVersion is a token of go.mod that is the version of a directive Go
// accepts: the line it is on, and where it starts.
type modVersion struct {
	line  int
	token modToken
}

// blockVerbs are the directives of go.mod whose arguments may be written in
// a block between brackets.
var blockVerbs = map[string]bool{"module": true, "godebug": true, "require": true, "exclude": true, "replace": true, "retract": true, "tool": true, "ignore": true}

// modVersions gives the versions of the directives of text, read as go.mod
// by golang.org/x/mod/modfile (read.go and rule.go, v0.43.0), and says
// whether Go accepts the file. A directive is a line, or a line that ends in
// an opening bracket with the lines up to the one that holds the closing
// bracket and nothing else. A file Go refuses has no version field: nothing
// in it is read as a version. Go refuses a file with a line it cannot read,
// a directive it does not know or does not accept, a block of another header
// than the one word of its directive, a block that never closes, and one
// whose line of the closing bracket holds more than the bracket.
func modVersions(text string) ([]modVersion, bool) {
	var versions []modVersion
	refused := func() ([]modVersion, bool) { return nil, false }
	lines := strings.Split(text, "\n")
	once := map[string]bool{}
	// directive judges one directive, a line or a line of a block, as
	// modfile does, and gives the tokens in it that are versions.
	directive := func(verb string, args []modToken) ([]modToken, bool) {
		// one is a directive of one argument that the file may give once.
		one := func(accepted func() bool) ([]modToken, bool) {
			if len(args) != 1 || !accepted() || once[verb] {
				return nil, false
			}
			once[verb] = true
			return nil, true
		}
		switch verb {
		case "go":
			return one(func() bool { return goVersion.MatchString(args[0].text) })
		case "toolchain":
			return one(func() bool { return toolchainName.MatchString(args[0].text) })
		case "module":
			return one(func() bool { _, ok := modString(args[0]); return ok })
		case "tool", "ignore":
			if len(args) != 1 {
				return nil, false
			}
			_, ok := modString(args[0])
			return nil, ok
		case "godebug":
			if len(args) != 1 || strings.ContainsAny(args[0].text, "\"`',") || !strings.Contains(args[0].text, "=") {
				return nil, false
			}
			return nil, true
		case "require", "exclude":
			if len(args) != 2 || !moduleRecord(args[0], args[1]) {
				return nil, false
			}
			return args[1:2], true
		case "replace":
			return replaceVersions(args)
		case "retract":
			// parseVersion gets dontFixRetract for a retract, which lets any
			// string through: the version need not be a semantic version.
			switch {
			case len(args) == 1 && args[0].text != "(" && args[0].text != "[" && isModString(args[0]):
				return args[0:1], true
			case len(args) == 5 && args[0].text == "[" && args[2].text == "," && args[4].text == "]" && isModString(args[1]) && isModString(args[3]):
				return []modToken{args[1], args[3]}, true
			}
			return nil, false
		}
		return nil, false
	}
	onLine := func(line int, tokens []modToken) []modVersion {
		found := make([]modVersion, len(tokens))
		for i, token := range tokens {
			found[i] = modVersion{line, token}
		}
		return found
	}
	for i := 0; i < len(lines); i++ {
		tokens, ok := modLineTokens(lines[i])
		if !ok {
			return refused()
		}
		if len(tokens) == 0 {
			continue
		}
		if len(tokens) >= 2 && tokens[len(tokens)-2].text == "(" && tokens[len(tokens)-1].text == ")" {
			// A block with no line in it, both brackets on the line of the
			// directive: it holds no version.
			header := tokens[:len(tokens)-2]
			if len(header) != 1 || !blockVerbs[header[0].text] {
				return refused()
			}
			continue
		}
		if tokens[len(tokens)-1].text == "(" {
			header := tokens[:len(tokens)-1]
			if len(header) != 1 || !blockVerbs[header[0].text] {
				return refused()
			}
			for i++; ; i++ {
				if i >= len(lines) {
					return refused()
				}
				entry, ok := modLineTokens(lines[i])
				if !ok {
					return refused()
				}
				if len(entry) > 0 && entry[0].text == ")" {
					if len(entry) != 1 {
						return refused()
					}
					break
				}
				if len(entry) > 0 {
					found, ok := directive(header[0].text, entry)
					if !ok {
						return refused()
					}
					versions = append(versions, onLine(i, found)...)
				}
			}
			continue
		}
		found, ok := directive(tokens[0].text, tokens[1:])
		if !ok {
			return refused()
		}
		versions = append(versions, onLine(i, found)...)
	}
	return versions, true
}

// goVersion and toolchainName are what the go and the toolchain directive of
// go.mod take, as modfile's GoVersionRE and ToolchainRE have them.
var (
	goVersion     = regexp.MustCompile(`^([1-9][0-9]*)\.(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*))?([a-z]+[0-9]+)?$`)
	toolchainName = regexp.MustCompile(`^default$|^go1($|\.)`)
)

// moduleRecord reports whether Go accepts a module path with a version, as
// modfile does: both are strings, the version is a semantic version, and its
// major number is the one the path asks for.
func moduleRecord(path, version modToken) bool {
	p, ok := modString(path)
	if !ok {
		return false
	}
	major, ok := pathMajor(p)
	if !ok {
		return false
	}
	v, ok := modString(version)
	return ok && semver.MatchString(v) && majorMatches(v, major)
}

// replaceVersions gives the version tokens of a replace line of go.mod that
// Go accepts, as parseReplace of modfile reads it: before the arrow a module
// path and, as the second word, a version when there is one; after it a
// module path and, as the third word again, a version when there is one.
// Without that version the replacement is a directory, and a directory
// cannot have one. Go refuses a directory written with a back slash on a
// system whose separator is the slash; the scan refuses it everywhere, so
// it reads more where Go reads more.
func replaceVersions(args []modToken) ([]modToken, bool) {
	arrow := 2
	if len(args) >= 2 && args[1].text == "=>" {
		arrow = 1
	}
	if len(args) < arrow+2 || len(args) > arrow+3 || args[arrow].text != "=>" {
		return nil, false
	}
	var versions []modToken
	if arrow == 2 {
		if !moduleRecord(args[0], args[1]) {
			return nil, false
		}
		versions = append(versions, args[1])
	} else if p, ok := modString(args[0]); !ok {
		return nil, false
	} else if _, ok := pathMajor(p); !ok {
		return nil, false
	}
	target, ok := modString(args[arrow+1])
	if !ok {
		return nil, false
	}
	switch len(args) {
	case arrow + 2:
		if !isDirectoryPath(target) || strings.Contains(target, `\`) {
			return nil, false
		}
	case arrow + 3:
		if isDirectoryPath(target) || !validVersion(args[arrow+2]) {
			return nil, false
		}
		versions = append(versions, args[arrow+2])
	}
	return versions, true
}

// modString gives a string of go.mod as modfile reads a token: a word as it
// is, and a string between double quotes as strconv.Unquote reads it. A text
// with another quote in it is no string.
func modString(token modToken) (string, bool) {
	text := token.text
	switch {
	case strings.HasPrefix(text, `"`):
		value, err := strconv.Unquote(text)
		return value, err == nil
	case strings.ContainsAny(text, "\"'`"):
		return "", false
	}
	return text, true
}

// semverNumber and semverIdentifier are the parts of a semantic version as
// golang.org/x/mod/semver accepts them (semver.go, v0.43.0): a number has no
// leading zero, and a numeric identifier of a pre-release has none either.
const (
	semverNumber     = `(?:0|[1-9][0-9]*)`
	semverIdentifier = `(?:` + semverNumber + `|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)`
)

// semver is a semantic version by Go's rule: v, the major number, and the
// minor and the patch number with what follows them, or without.
var semver = regexp.MustCompile(`^v` + semverNumber + `(?:\.` + semverNumber + `(?:\.` + semverNumber + `(?:-` + semverIdentifier + `(?:\.` + semverIdentifier + `)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?)?)?$`)

func validVersion(token modToken) bool {
	v, ok := modString(token)
	return ok && semver.MatchString(v)
}

func isModString(token modToken) bool {
	_, ok := modString(token)
	return ok
}

// pseudoVersion is Go's regular expression for a pseudo-version, as
// golang.org/x/mod/module has it (pseudo.go, v0.43.0), with the time
// captured: vX.0.0-yyyymmddhhmmss-rev, vX.Y.Z-0.yyyymmddhhmmss-rev or
// vX.Y.Z-pre.0.yyyymmddhhmmss-rev, with a build suffix or without.
var pseudoVersion = regexp.MustCompile(`^v[0-9]+\.(?:0\.0-|\d+\.\d+-(?:[^+]*\.)?0\.)(\d{14})-[A-Za-z0-9]+(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

// isPseudoVersion reports whether v is a Go pseudo-version, as
// module.IsPseudoVersion decides it: the regular expression, on a valid
// semantic version, with two hyphens at least.
func isPseudoVersion(v string) bool {
	return strings.Count(v, "-") >= 2 && semver.MatchString(v) && pseudoVersion.MatchString(v)
}

// maskCore replaces the time in core, a version written in line at at, when
// core is a Go pseudo-version whose time is a real one, as
// module.PseudoVersionTime reads it, and leaves line as it is for any other
// text. The length does not change.
func maskCore(line string, at int, core string) string {
	if !isPseudoVersion(core) {
		return line
	}
	m := pseudoVersion.FindStringSubmatchIndex(core)
	if _, err := time.Parse("20060102150405", core[m[2]:m[3]]); err != nil {
		return line
	}
	return line[:at+m[2]] + strings.Repeat("x", m[3]-m[2]) + line[at+m[3]:]
}

// pathMajor gives the major number a module path asks for in a version, as
// module.SplitPathVersion reads it (module.go, v0.43.0): /vN at the end of a
// path, .vN at the end of a path of gopkg.in, and none. ok is false for a
// path that asks for a major number in a way Go does not read.
func pathMajor(path string) (string, bool) {
	if strings.HasPrefix(path, "gopkg.in/") {
		return gopkgMajor(path)
	}
	i, dot := len(path), false
	for i > 0 && ('0' <= path[i-1] && path[i-1] <= '9' || path[i-1] == '.') {
		dot = dot || path[i-1] == '.'
		i--
	}
	if i <= 1 || i == len(path) || path[i-1] != 'v' || path[i-2] != '/' {
		return "", true
	}
	major := path[i-2:]
	if dot || len(major) <= 2 || major[2] == '0' || major == "/v1" {
		return "", false
	}
	return major, true
}

// gopkgMajor is pathMajor for a path of gopkg.in, where the major number
// is .vN before an optional -unstable.
func gopkgMajor(path string) (string, bool) {
	i := len(path)
	if strings.HasSuffix(path, "-unstable") {
		i -= len("-unstable")
	}
	for i > 0 && '0' <= path[i-1] && path[i-1] <= '9' {
		i--
	}
	if i <= 1 || path[i-1] != 'v' || path[i-2] != '.' {
		return "", false
	}
	major := path[i-2:]
	if len(major) <= 2 || major[2] == '0' && major != ".v0" {
		return "", false
	}
	return major, true
}

// majorMatches reports whether a version has the major number a module path
// asks for, as module.CheckPathMajor decides it.
func majorMatches(v, major string) bool {
	if strings.HasPrefix(major, ".v") && strings.HasSuffix(major, "-unstable") {
		major = strings.TrimSuffix(major, "-unstable")
	}
	if strings.HasPrefix(v, "v0.0.0-") && major == ".v1" {
		return true
	}
	number := strings.IndexAny(v, ".-+")
	if number < 0 {
		number = len(v)
	}
	ofVersion, build := v[:number], ""
	if at := strings.IndexByte(v, '+'); at >= 0 {
		build = v[at:]
	}
	switch {
	case major == "":
		return ofVersion == "v0" || ofVersion == "v1" || build == "+incompatible"
	case major[0] == '/' || major[0] == '.':
		return ofVersion == major[1:]
	}
	return false
}

// isDirectoryPath reports whether a replacement of go.mod is a directory, as
// modfile.IsDirectoryPath reads it, for Unix and for Windows.
func isDirectoryPath(path string) bool {
	if path == "." || path == ".." || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) {
		return true
	}
	return strings.HasPrefix(path, "./") || strings.HasPrefix(path, `.\`) ||
		strings.HasPrefix(path, "../") || strings.HasPrefix(path, `..\`) ||
		len(path) >= 2 && ('A' <= path[0] && path[0] <= 'Z' || 'a' <= path[0] && path[0] <= 'z') && path[1] == ':'
}

// pad marks the bytes of a decoded digit that are not its first: the rest of
// a character of another script, or of an escape. They are neither a digit
// nor a separator.
const pad byte = 1

// read is text with every digit where the scan can read it: a decimal digit
// of any script (Unicode category Nd), and a digit behind a Go or JSON escape
// (\uXXXX, \UXXXXXXXX, \xXX and the three-digit octal form) or a
// percent-encoding, becomes an ASCII digit at the byte where it started. An
// escaped separator becomes that separator. The other bytes of an encoding
// become pad. The length does not change, so offsets hold.
func read(text string) string {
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
			out[j] = pad
		}
	}
	for i := 0; i < len(out); i++ {
		if out[i] != '\\' && out[i] != '%' || i+1 >= len(out) {
			continue
		}
		var digits string
		base := 16
		switch {
		case out[i] == '%' && i+2 < len(out) && isHex(out[i+1]) && isHex(out[i+2]):
			digits = sliceOf(out, i+1, 2)
		case out[i] == '\\' && out[i+1] == 'u':
			digits = sliceOf(out, i+2, 4)
		case out[i] == '\\' && out[i+1] == 'U':
			digits = sliceOf(out, i+2, 8)
		case out[i] == '\\' && out[i+1] == 'x':
			digits = sliceOf(out, i+2, 2)
		case out[i] == '\\' && out[i+1] == '0':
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
		// The encoding is its sign and its digits, and for \u, \U and \x a
		// kind letter before them.
		end := i + 1 + len(digits)
		if out[i] == '\\' && out[i+1] != '0' {
			end++
		}
		switch {
		case isDigit:
			out[i] = '0' + value
		case strings.ContainsRune(". -/:|_,", r):
			out[i] = byte(r)
		default:
			continue
		}
		for j := i + 1; j < end; j++ {
			out[j] = pad
		}
	}
	return string(out)
}

func isHex(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

// sliceOf gives the n bytes of out that start at from, or "" where out ends.
func sliceOf(out []byte, from, n int) string {
	if from+n > len(out) {
		return ""
	}
	return string(out[from : from+n])
}

// decimalZeros are the code points every set of ten decimal digits starts
// at, copied from the Unicode 17 character database, the one Go 1.27 reads
// (Nd). A script writes its digits as ten consecutive code points, and where
// two sets touch, as the five of the mathematical digits do, the count starts
// again at each set. The table is written out, not read from Go's, so that a
// new Go with other sets is looked at and not followed silently.
var decimalZeros = []rune{
	0x0030, 0x0660, 0x06F0, 0x07C0, 0x0966, 0x09E6, 0x0A66, 0x0AE6, 0x0B66, 0x0BE6, 0x0C66, 0x0CE6,
	0x0D66, 0x0DE6, 0x0E50, 0x0ED0, 0x0F20, 0x1040, 0x1090, 0x17E0, 0x1810, 0x1946, 0x19D0, 0x1A80,
	0x1A90, 0x1B50, 0x1BB0, 0x1C40, 0x1C50, 0xA620, 0xA8D0, 0xA900, 0xA9D0, 0xA9F0, 0xAA50, 0xABF0,
	0xFF10, 0x104A0, 0x10D30, 0x10D40, 0x11066, 0x110F0, 0x11136, 0x111D0, 0x112F0, 0x11450, 0x114D0, 0x11650,
	0x116C0, 0x116D0, 0x116DA, 0x11730, 0x118E0, 0x11950, 0x11BF0, 0x11C50, 0x11D50, 0x11DA0, 0x11DE0, 0x11F50,
	0x16130, 0x16A60, 0x16AC0, 0x16B50, 0x16D70, 0x1CCF0, 0x1D7CE, 0x1D7D8, 0x1D7E2, 0x1D7EC, 0x1D7F6, 0x1E140,
	0x1E2F0, 0x1E4F0, 0x1E5F1, 0x1E950, 0x1FBF0,
}

// digitValue gives the value of a decimal digit of any script: its offset
// from the start of its set of ten.
func digitValue(r rune) (byte, bool) {
	if r >= '0' && r <= '9' {
		return byte(r - '0'), true
	}
	if !unicode.IsDigit(r) {
		return 0, false
	}
	// The table's ranges are whole sets of ten, back to back where they
	// touch: TestEveryDecimalSetStartsWhereTheTableSays holds it to that.
	return byte((r - rangeStart(r)) % 10), true
}

// rangeStart gives the first code point of the Nd range that holds r.
func rangeStart(r rune) rune {
	for _, run := range unicode.Nd.R16 {
		if rune(run.Lo) <= r && r <= rune(run.Hi) {
			return rune(run.Lo)
		}
	}
	for _, run := range unicode.Nd.R32 {
		if rune(run.Lo) <= r && r <= rune(run.Hi) {
			return rune(run.Lo)
		}
	}
	return r
}

// goInt is an integer literal as Go writes it, without a sign: hexadecimal,
// binary or octal with its base prefix, octal with a leading 0, or decimal.
// An underscore may follow the base prefix, or stand between digits.
const goInt = `(?:0[xX]_?[0-9A-Fa-f](?:_?[0-9A-Fa-f])*|0[bB]_?[01](?:_?[01])*|0[oO]_?[0-7](?:_?[0-7])*|0_?[0-7](?:_?[0-7])*|[1-9][0-9]*(?:_[0-9]+)*|0)`

// docMonth is a month written as a literal in a guide: an integer literal as
// Go writes it, or the name Go's time package gives it, with time. before it
// or without.
const docMonth = `(?:` + goInt + `|(?:time\.)?(?:January|February|March|April|May|June|July|August|September|October|November|December))`

var (
	// The name of a call and its opening parenthesis may have blanks, tabs
	// or carriage returns between them, as Go reads a call that is written
	// so; a newline or a comment there is not read. A call may end with a
	// comma before its closing parenthesis, as Go allows: a newline before
	// that parenthesis comes after a comma, or Go refuses the call.
	//
	// In a test file, every call that builds a birthday counts, whatever its
	// other arguments are, as long as its year starts with a digit or with a
	// sign and a digit. A comment among the other arguments is left out of
	// what is read: a number keeps its value, with or without a sign, and a
	// month keeps its name; anything else is unknown. A list is no call that
	// Go refuses for what its scanner sees. Prose that puts a name in the
	// place of the year is not one.
	//
	// In any other file, a Go call counts when every argument is an integer
	// literal as Go writes it, without a sign, and the month may be the name
	// of a month; a comment among the arguments keeps the call from being
	// read. Prose that names the functions, with a parameter or a variable
	// in the place of an argument, is not one.
	testBorn       = regexp.MustCompile(`\bBorn(On|InYear)[ \t\r]*\(`)
	testBornUnkown = regexp.MustCompile(`\bBornUnknown[ \t\r]*\(`)
	docBornOn      = regexp.MustCompile(`\bBornOn[ \t\r]*\([ \t\r\n]*(` + goInt + `)[ \t\r]*,[ \t\r\n]*(` + docMonth + `)[ \t\r]*,[ \t\r\n]*(` + goInt + `)[ \t\r]*(?:,[ \t\r\n]*)?\)`)
	docBornInYear  = regexp.MustCompile(`\bBornInYear[ \t\r]*\([ \t\r\n]*(` + goInt + `)[ \t\r]*,[ \t\r\n]*(` + goInt + `)[ \t\r]*(?:,[ \t\r\n]*)?\)`)
	docBornUnknown = regexp.MustCompile(`\bBornUnknown[ \t\r]*\([ \t\r\n]*(` + goInt + `)[ \t\r]*(?:,[ \t\r\n]*)?\)`)
	// PHP's create, with a date literal and, when written, a sequence and a
	// type: the type as the text up to the next comma or parenthesis, an
	// opening one included. A type that is a call, or a name in parentheses, is
	// cut there, and so leaves the kind open.
	phpCreateCall = regexp.MustCompile(`\bcreate[ \t\r]*\([ \t\r\n]*['"]([0-9]{4})-([0-9]{2})-([0-9]{2})['"]\s*(?:,\s*(-?[0-9]+))?(?:\s*,\s*([^(),]*))?`)
)

type birthdayProblem struct {
	// call is the call as written, for the tests of the scan. It is never
	// reported.
	call     string
	category string
}

// birthdayProblems gives where source builds a birthday the port makes a
// number of, from a date before firstSafe or from an unknown year, with the
// call and the category. A number is read as Go reads an integer literal. An
// argument that is no literal is taken for a value the port accepts, unless
// another argument makes the port refuse the birthday whatever it is: a year
// outside 1900 to 2099, a month outside the calendar, or a day the kind
// cannot have. A date that does not exist makes no number, and neither does
// a number written so that Go refuses the file.
//
// In a test file every call counts as long as its year starts with a digit
// or with a sign and a digit; a list is no call that Go refuses for what its
// scanner sees, and an argument that is no whole expression counts. In any
// other file, a Go call counts when all its arguments are literals without a
// sign, and PHP's create counts with a date literal: what PHP's create flags
// there is decided by phpCategory, from the inputs.
func birthdayProblems(source string, testFile bool, firstSafe int) map[int]birthdayProblem {
	found := map[int]birthdayProblem{}
	before := fmt.Sprintf("is a birthday built from a date before %d, which the register assigns numbers for", firstSafe)
	unknown := "is a birthday built from an unknown year: those series are in use"

	monthOf := func(token string) arg {
		// A month's name is read as tokens, a comment left out wherever it
		// stands, with time. before it or without.
		tokens := argumentTokens(token)
		name := ""
		switch {
		case len(tokens) == 1:
			name = tokens[0]
		case len(tokens) == 3 && tokens[0] == "time" && tokens[1] == ".":
			name = tokens[2]
		}
		for m := 1; m <= 12; m++ {
			if time.Month(m).String() == name {
				return arg{value: int64(m), kind: argNumber}
			}
		}
		return intLiteral(token)
	}
	// makesANumber says whether the port makes a number of this birthday.
	// What the port refuses for every value of the other arguments comes
	// first. What is left is a real date, or a birthday with an argument the
	// scan does not know, which is taken for one the port accepts.
	makesANumber := func(kind string, year, month, day arg) bool {
		if year.kind == argNever || month.kind == argNever || day.kind == argNever {
			return false
		}
		if year.kind == argNumber && (year.value < 1900 || year.value > 2099) {
			return false
		}
		if kind == "InYear" {
			// Day digits, 0 to 99, for a month that is not known.
			return day.kind != argNumber || day.value >= 0 && day.value <= 99
		}
		if month.kind == argNumber && (month.value < 1 || month.value > 12) {
			return false
		}
		if day.kind == argNumber && (day.value < 1 || day.value > 31) {
			return false
		}
		if month.kind == argUnknown || day.kind == argUnknown {
			return true
		}
		return realDate(int(year.value), int(month.value), int(day.value))
	}
	// yearIsWritten says the first argument starts as a number does, with a
	// digit or with a sign and a digit: prose puts a name there.
	yearIsWritten := func(text string) bool {
		text = strings.TrimSpace(text)
		if len(text) > 1 && (text[0] == '+' || text[0] == '-') {
			text = text[1:]
		}
		return text != "" && isDigit(text[0])
	}
	// born reports a call that starts at start and ends at end in the
	// source, the parenthesis that closes it included, when the port makes
	// a number of it. A list is no call that Go refuses for what its scanner
	// sees, or that has another number of arguments than the call takes. An
	// argument that is no whole expression is not seen as such, and counts.
	born := func(start, end int, kind string, list callList) {
		want := 2
		if kind == "On" {
			want = 3
		}
		if list.refused || len(list.args) != want {
			return
		}
		year := intLiteral(list.args[0])
		month, day := arg{}, arg{}
		if kind == "On" {
			month, day = monthOf(list.args[1]), intLiteral(list.args[2])
		} else {
			day = intLiteral(list.args[1])
		}
		if year.value < int64(firstSafe) && makesANumber(kind, year, month, day) {
			found[start] = birthdayProblem{source[start:end], before}
		}
	}
	// The day of a birthday of an unknown year: digits 0 to 99, in the
	// series of the year 1900.
	bornUnknown := func(start, end int, list callList) {
		if list.refused || len(list.args) != 1 {
			return
		}
		day := intLiteral(list.args[0])
		if makesANumber("InYear", arg{value: 1900, kind: argNumber}, arg{}, day) {
			found[start] = birthdayProblem{source[start:end], unknown}
		}
	}
	if testFile {
		for _, where := range testBorn.FindAllStringSubmatchIndex(source, -1) {
			if list, end, ok := readCall(source, where[1]-1); ok && yearIsWritten(list.args[0]) {
				born(where[0], end, source[where[2]:where[3]], list)
			}
		}
		for _, where := range testBornUnkown.FindAllStringSubmatchIndex(source, -1) {
			if list, end, ok := readCall(source, where[1]-1); ok {
				bornUnknown(where[0], end, list)
			}
		}
	} else {
		for _, where := range docBornOn.FindAllStringSubmatchIndex(source, -1) {
			born(where[0], where[1], "On", callList{args: []string{source[where[2]:where[3]], source[where[4]:where[5]], source[where[6]:where[7]]}})
		}
		for _, where := range docBornInYear.FindAllStringSubmatchIndex(source, -1) {
			born(where[0], where[1], "InYear", callList{args: []string{source[where[2]:where[3]], source[where[4]:where[5]]}})
		}
		for _, where := range docBornUnknown.FindAllStringSubmatchIndex(source, -1) {
			bornUnknown(where[0], where[1], callList{args: []string{source[where[2]:where[3]]}})
		}
	}
	for _, where := range phpCreateCall.FindAllStringSubmatchIndex(source, -1) {
		// Without a written sequence, PHP picks one itself.
		var sequence *int
		if where[8] >= 0 {
			n, _ := strconv.Atoi(source[where[8]:where[9]])
			sequence = &n
		}
		// The kind is the one the call writes, or PHP's default, 1, when it
		// writes none; a third argument that is not a number leaves it open.
		kinds := []int{1}
		if where[10] >= 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(source[where[10]:where[11]])); err == nil {
				kinds = []int{n}
			} else {
				kinds = []int{1, 2, 4, 5}
			}
		}
		birthday := strings.Join([]string{source[where[2]:where[3]], source[where[4]:where[5]], source[where[6]:where[7]]}, "-")
		for _, kind := range kinds {
			if category := phpCategory(birthday, sequence, kind, firstSafe); category != "" {
				found[where[0]] = birthdayProblem{source[where[0]:where[1]], "makes " + category}
				break
			}
		}
	}
	return found
}

// phpCategory names what PHP's create makes of these inputs when the register
// could assign it, and gives "" when the register never would. It decides from
// the inputs, as phpCreate reads them, by the owner's rule, and works no
// number out: so the scan can judge a call for a date that has passed, or
// for an unknown year, without making its number. sequence is nil when PHP
// picks one itself.
//
// PHP gives the number its check digits, on the 1900 base for a year before
// 2000 and on the 2000 base from then on, so that is the one reading the rule
// looks at. A calendar date that does not exist, with an encoded month of 1
// to 12 and a day of 31 or less, makes the number one the register never
// assigns, and so do a sequence of 000 or 999 and a year from firstSafe on.
// Nothing else does.
func phpCategory(birthday string, sequence *int, kind, firstSafe int) string {
	offset, known := kindOffset(kind)
	if !known || sequence != nil && (*sequence < 0 || *sequence > 999) {
		// No number, or text of another length.
		return ""
	}
	piece := func(from, to int) int {
		if from >= len(birthday) {
			return 0
		}
		if to > len(birthday) {
			to = len(birthday)
		}
		return phpInt(birthday[from:to])
	}
	year, month, day := piece(0, 4), piece(5, 7)+offset, piece(8, 10)
	yy := year % 100
	if yy < 0 || month < 0 || month > 99 || day < 0 || day > 99 {
		// The text would not be 11 digits.
		return ""
	}
	if sequence != nil && (*sequence == 0 || *sequence == 999) {
		// A sequence the register never assigns.
		return ""
	}
	// PHP adds 2,000,000 for a year of 2000 or later, so the number reads as
	// born then; else it reads as born in the 1900s.
	yearOf := 1900 + yy
	if year >= 2000 {
		yearOf = 2000 + yy
	}
	if yearOf >= firstSafe {
		// A year nobody has been born in yet.
		return ""
	}
	if month >= 1 && month <= 12 && day >= 1 && day <= 31 && !realDate(yearOf, month, day) {
		// A calendar date that does not exist.
		return ""
	}
	// The register could assign it. What the package's format says of it
	// names it, as assignable names 11 digits.
	monthOf := band(month)
	switch {
	case monthOf >= 0 && (monthOf == 0 || realDate(yearOf, monthOf, day)):
		if monthOf == 0 && yy == 0 {
			return "a number of the series for an unknown birth year, which the register assigns"
		}
		return fmt.Sprintf("a valid number for a birth date before %d, which the register assigns numbers for", firstSafe)
	case day == 0 || day > 31:
		return "a number-shaped value with a day of 0 or above 31, which the register issues"
	}
	return "a number-shaped value with an encoded month that is no calendar month, which nothing rules out"
}

// goTokens gives what the scan needs to know of a Go file's tokens: where its
// string literals are, and where each comment starts.
type goTokens struct {
	strings  [][2]int
	comments map[int]string
}

// scanGo reads a Go file as tokens. It does not need the file to compile.
func scanGo(source string) goTokens {
	tokens := goTokens{comments: map[int]string{}}
	file := token.NewFileSet().AddFile("", -1, len(source))
	var s scanner.Scanner
	s.Init(file, []byte(source), func(token.Position, string) {}, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		at := file.Offset(pos)
		switch tok {
		case token.STRING:
			// The scanner's text of an interpreted string is its source, up
			// to the end of the line when the string is not terminated. That
			// of a raw string leaves carriage returns out, so its end is read
			// from the source instead: after the closing backtick.
			end := len(source)
			if source[at] == '`' {
				if closing := strings.IndexByte(source[at+1:], '`'); closing >= 0 {
					end = at + closing + 2
				}
			} else {
				end = at + len(lit)
			}
			tokens.strings = append(tokens.strings, [2]int{at, end})
		case token.COMMENT:
			tokens.comments[at] = lit
		}
	}
	return tokens
}

// lineComment reports whether a line comment starts exactly at at.
func (g goTokens) lineComment(at int) bool {
	return strings.HasPrefix(g.comments[at], "//")
}

// inString reports whether at is inside a string literal.
func (g goTokens) inString(at int) bool {
	for _, r := range g.strings {
		if r[0] <= at && at < r[1] {
			return true
		}
	}
	return false
}

// callFindings gives where a tracked file builds a birthday the third rule
// forbids, and where a marker in it has no authority or excuses another
// number of calls than those on its line it can excuse. A marker has
// authority only as a line comment of Go code: its count is the number of
// those calls, and it excuses no call that is written in a string. Go code
// is a tracked regular file whose name ends in .go: the text a symbolic
// link points to is read as a guide's, whatever the link's name.
func callFindings(text, path string, regular bool, firstSafe int) map[int]string {
	found := map[int]string{}
	goFile := regular && strings.HasSuffix(path, ".go")
	matches := noNumberMarker.FindAllStringSubmatchIndex(text, -1)
	var tokens goTokens
	if goFile {
		tokens = scanGo(text)
	}
	authorised := map[int]int{} // where each authorised marker starts, and the count it claims
	for _, m := range matches {
		if goFile && tokens.lineComment(m[0]) {
			authorised[m[0]] = atoi(text[m[2]:m[3]])
		} else {
			found[m[0]] = "bears text that looks like a marker, which has no authority here"
		}
	}
	excused := map[int]int{}
	for offset, problem := range birthdayProblems(text, goFile && strings.HasSuffix(path, "_test.go"), firstSafe) {
		marker := markerAfter(text, matches, offset)
		if _, ok := authorised[marker]; ok && !tokens.inString(offset) {
			excused[marker]++
			continue
		}
		found[offset] = problem.category
	}
	for marker, claims := range authorised {
		if excused[marker] != claims {
			found[marker] = "bears a marker whose count is not the number of calls on its line"
		}
	}
	return found
}

// markerAfter gives the offset of the first marker that follows offset on the
// same line, or -1. A marker is a line comment, so it ends its line.
func markerAfter(text string, matches [][]int, offset int) int {
	for _, m := range matches {
		if m[0] >= offset && !strings.Contains(text[offset:m[0]], "\n") {
			return m[0]
		}
	}
	return -1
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

// argKind says how the scan takes an argument of a birth call.
type argKind int

const (
	// argUnknown is no integer literal: a name, or an expression. The scan
	// takes it for a value the port accepts, unless another argument makes
	// the port refuse the birthday whatever it is.
	argUnknown argKind = iota
	// argNumber is an integer literal, with the value Go gives it.
	argNumber
	// argNever is a text that looks like a number and is no integer literal
	// Go accepts, or one too large for an int64, its sign counted. Go refuses
	// the file, so the port makes no number of it.
	argNever
)

// arg is an argument of a birth call as the scan reads it. Its zero value is
// unknown.
type arg struct {
	value int64
	kind  argKind
}

// intLiteral reads an argument of a birth call as Go reads an integer
// literal, with signs or without, with Go's own scanner: a comment is left
// out, wherever it stands. A literal that fills the text is a number in the
// base its spelling gives it: 014 is 12, and 0x_9 is 9. A text that is no
// such literal, an expression or a name, is unknown. A text that starts like
// one and is none, 08 or 0x, one too large for an int64 with its sign, or
// one that ends in a comment that is not terminated, makes no number: Go
// refuses the file.
func intLiteral(text string) arg {
	refused := false
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile("", -1, len(text)), []byte(text), func(token.Position, string) { refused = true }, 0)
	negative := false
	_, tok, lit := s.Scan()
	// A sign is a token of its own: a minus turns the sign, and a plus keeps it.
	for tok == token.SUB || tok == token.ADD {
		negative = negative != (tok == token.SUB)
		_, tok, lit = s.Scan()
	}
	if tok != token.INT {
		return arg{}
	}
	for {
		_, next, semicolon := s.Scan()
		switch {
		case next == token.EOF:
			return number(lit, negative, refused)
		case next == token.SEMICOLON && semicolon == "\n":
			// The semicolon Go puts after a literal at the end of a text.
		default:
			return arg{}
		}
	}
}

// number is the value of the integer literal Go's scanner read, with its
// sign.
func number(lit string, negative, refused bool) arg {
	if refused {
		return arg{kind: argNever}
	}
	n, err := strconv.ParseUint(lit, 0, 64)
	if errors.Is(err, strconv.ErrRange) {
		return arg{kind: argNever}
	}
	if err != nil {
		return arg{}
	}
	// With a sign, the least value is 2 to the 63rd below zero.
	if n == 1<<63 && negative {
		return arg{value: math.MinInt64, kind: argNumber}
	}
	if n > math.MaxInt64 {
		return arg{kind: argNever}
	}
	value := int64(n)
	if negative {
		value = -value
	}
	return arg{value: value, kind: argNumber}
}

// argumentTokens is what Go's scanner reads in an argument, comments left
// out. A name, a number, a string or a rune is its spelling as the scanner
// reads it, a string's and a rune's with their quotes; every other token is
// its symbol. Every semicolon Go puts in itself is left out, wherever it
// stands: at the end, and between the statements of a function's body. One
// that is written stays. So the tokens do not say where a line ends: time, a
// newline and .April read like time., a newline and April. It is readCall
// that refuses the first, as Go does.
func argumentTokens(text string) []string {
	file := token.NewFileSet().AddFile("", -1, len(text))
	var s scanner.Scanner
	s.Init(file, []byte(text), nil, 0)
	var tokens []string
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return tokens
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		if lit == "" {
			lit = tok.String()
		}
		tokens = append(tokens, lit)
	}
}

// callList is the argument list of a Go call, as Go's scanner reads it.
type callList struct {
	// args holds the segments between the commas that stand among the
	// arguments, and not a comma inside a comment, a string, a bracket or a
	// brace: one for each argument and, after the comma Go allows after the
	// last argument, one more, which finish drops when it holds no token.
	args []string
	// written says, for each segment, whether it holds a token, comments
	// left out: one that is left without a token is an argument missing.
	written []bool
	// refused says Go refuses the list for what its scanner sees: a token it
	// does not read, a semicolon between the arguments, the operators ++ and
	// -- outside every parenthesis, bracket and brace of an argument, a
	// delimiter left open or closed by another kind, or an argument missing.
	refused bool
}

// closing is, for each delimiter that closes, the one it opens.
var closing = map[token.Token]token.Token{
	token.RPAREN: token.LPAREN,
	token.RBRACK: token.LBRACK,
	token.RBRACE: token.LBRACE,
}

// finish ends a list that was read whole. If a comma started the last
// segment and it holds no token, it is dropped: it is what stands after the
// comma Go allows after the last argument, or only that comma, whatever
// stands before the comma. A sole segment is kept, as no comma started it.
// Then a segment that is left without a token is an argument missing.
func (l *callList) finish() {
	if last := len(l.args) - 1; last > 0 && !l.written[last] {
		l.args, l.written = l.args[:last], l.written[:last]
	}
	for _, w := range l.written {
		if !w {
			l.refused = true
		}
	}
}

// readCall reads the argument list of the call whose opening parenthesis is
// at at in source, with Go's own scanner, up to the parenthesis that closes
// it. end is the offset after that parenthesis. ok is false when the source
// ends before it.
func readCall(source string, at int) (list callList, end int, ok bool) {
	file := token.NewFileSet().AddFile("", -1, len(source)-at)
	var s scanner.Scanner
	s.Init(file, []byte(source[at:]), func(token.Position, string) { list.refused = true }, 0)
	_, first, _ := s.Scan()
	open := []token.Token{first} // the delimiters not closed, the call's parenthesis first
	held, start := false, 1      // whether the segment being read holds a token, and where it starts
	for {
		pos, tok, _ := s.Scan()
		switch {
		case tok == token.EOF:
			return list, 0, false
		case tok == token.COMMA && len(open) == 1:
			// A comma among the arguments of a call, outside every
			// parenthesis, bracket and brace of an argument, ends the segment
			// before it and starts the next: the comma Go allows after the
			// last argument too.
			sep := at + file.Offset(pos)
			list.args, list.written = append(list.args, source[at+start:sep]), append(list.written, held)
			held, start = false, sep+1-at
		case tok == token.RPAREN && len(open) == 1:
			// The parenthesis that closes the call.
			end = at + file.Offset(pos) + 1
			list.args, list.written = append(list.args, source[at+start:end-1]), append(list.written, held)
			list.finish()
			return list, end, true
		default:
			held = true
			switch tok {
			case token.LPAREN, token.LBRACK, token.LBRACE:
				open = append(open, tok)
			case token.RPAREN, token.RBRACK, token.RBRACE:
				if open[len(open)-1] != closing[tok] {
					list.refused = true
				} else {
					open = open[:len(open)-1]
				}
			case token.SEMICOLON:
				// A semicolon between the arguments refuses the list. One
				// inside an argument, as between the fields of a struct,
				// is Go's.
				if len(open) == 1 {
					list.refused = true
				}
			case token.INC, token.DEC:
				// Go writes ++ and -- as statements of their own, and an
				// argument must be an expression: among the arguments of a
				// call, outside every parenthesis, bracket and brace of an
				// argument, Go refuses them, an operand before them or not.
				// Deeper in, the scan does not tell a statement from what is
				// not one: the list is not refused for them, and a call Go
				// refuses there counts, as any does whose argument is not
				// read whole.
				if len(open) == 1 {
					list.refused = true
				}
			}
		}
	}
}

// lineColumn gives the 1-based line and column of a byte offset.
func lineColumn(text string, offset int) (int, int) {
	before := text[:offset]
	return 1 + strings.Count(before, "\n"), offset - strings.LastIndex(before, "\n")
}

// listDifference says that two sorted lists differ, by their lengths and by
// the first entry where they differ, and by nothing of the entries: an entry
// can carry text out of a file.
func listDifference(expected, reported []string) string {
	at := 0
	for at < len(expected) && at < len(reported) && expected[at] == reported[at] {
		at++
	}
	return fmt.Sprintf("the scan reports %d findings, and %d are expected: the sorted lists differ from entry %d on", len(reported), len(expected), at+1)
}

// TestTheDifferenceOfTwoListsNamesNoEntry holds that what the scan's exact
// list says of a mismatch carries nothing of the findings, a number or a key.
func TestTheDifferenceOfTwoListsNamesNoEntry(t *testing.T) {
	// The lists are compared sorted; these are in that order.
	expected := []string{"tracked file 1:1:1: " + pick(t, keyMale).Value, "tracked file 2:2:2: x", "tracked file 3:3:3: y"}
	reported := []string{"tracked file 1:1:1: " + pick(t, keyMale).Value, "tracked file 9:9:9: " + keyMale}
	want := "the scan reports 2 findings, and 3 are expected: the sorted lists differ from entry 2 on"
	if got := listDifference(expected, reported); got != want || strings.Contains(got, pick(t, keyMale).Value) || strings.Contains(got, keyMale) {
		t.Error("the difference of two lists is not told by counts and position only")
	}
}

// The scan is checked, with numbers that exist at run time only: the
// inventory's, and a value that is no number.

// TestEveryDecimalSetStartsWhereTheTableSays holds the scan's reading of
// other scripts' digits to a table written out here, so that a change in this
// Go's Unicode tables is looked at and not followed silently.
func TestEveryDecimalSetStartsWhereTheTableSays(t *testing.T) {
	var zeros []rune
	sets := func(lo, hi, stride uint32) {
		if stride != 1 || (int(hi)-int(lo)+1)%10 != 0 {
			t.Errorf("the range %U to %U of decimal digits is not whole sets of ten", lo, hi)
		}
		for z := rune(lo); z+9 <= rune(hi); z += 10 {
			zeros = append(zeros, z)
		}
	}
	for _, run := range unicode.Nd.R16 {
		sets(uint32(run.Lo), uint32(run.Hi), uint32(run.Stride))
	}
	for _, run := range unicode.Nd.R32 {
		sets(run.Lo, run.Hi, uint32(run.Stride))
	}
	if !slices.Equal(zeros, decimalZeros) {
		t.Errorf("this Go's Unicode table has %d sets of decimal digits and %d are recorded in decimalZeros: look at what changed, then update the table", len(zeros), len(decimalZeros))
	}
	for _, z := range decimalZeros {
		for d := range 10 {
			if v, ok := digitValue(z + rune(d)); !ok || int(v) != d {
				t.Errorf("the digit %U does not read as %d", z+rune(d), d)
			}
		}
		if v, ok := digitValue(z - 1); ok && v != 9 {
			t.Errorf("the code point before %U reads as a digit of value %d", z, v)
		}
	}
}

func TestTheScanReadsEverySpelling(t *testing.T) {
	digits := pick(t, keyMale).Value
	zeros := strings.Repeat("0", 11)
	encode := func(d string, byte func(c byte) string) string {
		var b strings.Builder
		for i := 0; i < len(d); i++ {
			b.WriteString(byte(d[i]))
		}
		return b.String()
	}
	mixed := func(d string) string {
		var b strings.Builder
		for i, r := range d {
			switch i % 3 {
			case 0:
				b.WriteRune(r)
			case 1:
				b.WriteRune(0x0660 + (r - '0'))
			default:
				b.WriteRune(0x0966 + (r - '0'))
			}
		}
		return b.String()
	}
	// Every way to write eleven digits with nothing between them.
	inARow := func(d string) map[string]string {
		return map[string]string{
			"as digits":                      d,
			"in Eastern Arabic-Indic digits": inScript(0x06f0, d),
			"in Devanagari digits":           inScript(0x0966, d),
			"in fullwidth digits":            inScript(0xff10, d),
			"in mathematical bold digits":    inScript(0x1d7ce, d),
			"in double-struck digits, a set that touches the one before it": inScript(0x1d7d8, d),
			"in three scripts mixed": mixed(d),
			"in octal escapes":       encode(d, func(c byte) string { return `\` + fmt.Sprintf("%03o", c) }),
			"in JSON escapes":        encode(d, func(c byte) string { return `\u` + fmt.Sprintf("%04x", c) }),
			"in long JSON escapes":   encode(d, func(c byte) string { return `\U` + fmt.Sprintf("%08x", c) }),
			"in hex escapes":         encode(d, func(c byte) string { return `\x` + fmt.Sprintf("%02x", c) }),
			"percent-encoded":        encode(d, func(c byte) string { return `%` + fmt.Sprintf("%02X", c) }),
		}
	}
	// The yy.mm.dd-nnn.cc form, with every separator the scan reads.
	groupedForms := func(d string) map[string]string {
		forms := map[string]string{}
		for _, sep := range []string{".", "-", " ", "/", ":", "|", "_", ",", "\u00a0"} {
			forms["groups joined by "+sep] = d[:2] + sep + d[2:4] + sep + d[4:6] + sep + d[6:9] + sep + d[9:]
		}
		forms["groups joined by escaped separators"] = d[:2] + `\x2e` + d[2:4] + `\x2e` + d[4:6] + `\x2d` + d[6:9] + `\x2e` + d[9:]
		return forms
	}
	// Both a valid number and one with wrong check digits, of which the
	// scan's checksum branch knows nothing.
	for _, d := range []string{digits, zeros} {
		for name, forms := range map[string]map[string]string{"in a row": inARow(d), "in the grouped form": groupedForms(d)} {
			for spelling, text := range forms {
				shapes := numberShapes("n = " + text + ";")
				if s, ok := shapes[4]; len(shapes) != 1 || !ok || s.digits != d || s.longer {
					t.Errorf("the scan does not read a value written %s, %s (%d values found)", spelling, name, len(shapes))
				}
			}
		}
	}
	// Any other grouping is found when the value is a valid number, and not
	// when it is not.
	for name, other := range map[string]func(string) string{
		"with a slash after four digits": func(d string) string { return d[:4] + "/" + d[4:] },
		"with a space inside a group":    func(d string) string { return d[:1] + " " + d[1:] },
	} {
		shapes := numberShapes("n = " + other(digits) + ";")
		if s, ok := shapes[4]; len(shapes) != 1 || !ok || s.digits != digits {
			t.Errorf("the scan does not read a valid number written %s", name)
		}
		if got := len(numberShapes(other(zeros))); got != 0 {
			t.Errorf("the scan reads a value with wrong check digits written %s, as %d values", name, got)
		}
	}
	// Inside a longer run of digits, a valid number, or one whose check digits
	// are what the format computes although its date does not exist, is found
	// where it starts. A longer run without one is not.
	if s, ok := numberShapes("n = 0032" + digits + ";")[8]; !ok || s.digits != digits || !s.longer {
		t.Error("the scan does not read the number inside a longer run of digits")
	}
	main := pick(t, keyMale)
	dayCode := phpCreate("2093-09-37", main.Sequence, main.Type)
	if s, ok := numberShapes("7" + dayCode + "3")[1]; !ok || s.digits != dayCode || !s.longer {
		t.Error("the scan does not find a number the format rejects for its day inside a longer run")
	}
	for _, text := range []string{"0032" + zeros, strings.Repeat("7", 12)} {
		if got := len(numberShapes(text)); got != 0 {
			t.Errorf("the scan reads a longer run of digits without a number in it, as %d values", got)
		}
	}

	for name, text := range map[string]string{
		"eleven digits with a letter between the groups":       zeros[:2] + "@" + zeros[2:4] + "@" + zeros[4:6] + "@" + zeros[6:9] + "@" + zeros[9:],
		"eleven digits, not in the grouped form and not valid": "2026-12-07-123",
		"a date and a time": "2026-12-07T14:23:53Z",
		"a version":         "v1.2.3",
		"ten digits":        strings.Repeat("0", 10),
		"a commit id":       "abc" + digits + strings.Repeat("d", 26),
		"a checksum":        strings.Repeat("a", 27) + zeros + strings.Repeat("e", 26),
	} {
		if got := len(numberShapes(text)); got != 0 {
			t.Errorf("the scan reads %s, as %d values", name, got)
		}
	}
	// Any other hexadecimal token is read as digits.
	if got := len(numberShapes("abc" + zeros + "zz")); got != 1 {
		t.Errorf("a hexadecimal token that is no commit id: %d values, want 1", got)
	}
}

// TestTheScanLeavesModuleTimesAlone holds what the scan does not read in
// go.mod and in go.sum: the time of a Go pseudo-version, where the file has a
// version that Go accepts. Every positive case is a record that Go's
// modfile accepts, with a pseudo-version by Go's rule. Every other case
// stays as it is, byte for byte: a text that is no pseudo-version or no
// time, a record Go refuses, and a file that is not Go's syntax. The times
// are harmless: no eleven digits of any case, also inside a longer run of
// them, make a number the register could assign.
func TestTheScanLeavesModuleTimesAlone(t *testing.T) {
	// Midnight of the first of January of 2100, a time no commit has yet.
	stamp, unreadable := "21000101"+"000000", strings.Repeat("x", 14)
	none := "v0.0.0-" + stamp + "-abcdefabcdef"
	next := "v1.2.3-0." + stamp + "-abcdefabcdef"
	pre := "v1.2.3-rc.1.0." + stamp + "-abcdefabcdef"
	inc := "v1.2.4-0." + stamp + "-abcdefabcdef+incompatible"
	sum := []string{
		"example.com/x " + none + " h1:Qw==",
		"example.com/x " + none + "/go.mod h1:Qw==",
		"example.com/x " + next + " h1:Qw==",
		"example.com/x " + pre + " h1:Qw==",
		"example.com/x " + inc + " h1:Qw==",
		// The fields of a record are what strings.Fields reads: a form feed
		// and a no-break space separate them too.
		"example.com/x\f" + none + "\u00a0h1:Qw==",
	}
	mod := []string{
		"require example.com/x " + next,
		"require (\n\texample.com/x " + next + " // indirect\n)",
		"require(\n\texample.com/x " + next + "\n)",
		"require \"example.com/x\" \"" + next + "\"",
		// The major number of the replacement is not checked.
		"replace example.com/x/v2 v2.2.3-0." + stamp + "-abcdefabcdef => example.com/y v2.2.3-0." + stamp + "-abcdefabcdef",
		"replace example.com/x/v2 => example.com/x/v2 " + none,
		"replace example.com/x " + none + " => ../local",
		// A block with no line in it, and directives without versions.
		"require ()\nrequire example.com/x " + next + "\n",
		"go 1.27.4\n\ntoolchain go1.27.4\n\nrequire example.com/x " + next + "\n",
		"module \"m\"\n\ngodebug http2client=0\n\ntool example.com/x/t\n\nignore example.com/x/i\n\nrequire example.com/x " + next + "\n",
		"replace example.com/x => example.com/y " + next,
		"exclude example.com/x " + none,
		"retract " + next,
		"retract (\n\t" + none + " // broken\n\t[" + next + ",v1.5.0]\n\t[ " + pre + " , v1.6.0 ]\n)",
		"require example.com/x/v2 v2.2.3-0." + stamp + "-abcdefabcdef",
		"require example.com/x v2.2.3-0." + stamp + "-abcdefabcdef+incompatible",
	}
	sumLeft := []string{
		"example.com/x " + none,
		"example.com/x " + none + " h1:Qw== extra",
		"example.com/x " + none + " deadbeef",
		none + " example.com/x h1:Qw==",
		"require example.com/x " + next,
		// Four fields for strings.Fields: Go refuses the record.
		"example.com/x\fextra " + none + " h1:Qw==",
	}
	modLeft := []string{
		// A comment is no version field.
		"// see " + next,
		"require example.com/x v1.0.0 // " + next,
		// A path is no version: a module's, a package's, or one with the
		// spelling of a version in the place of the path.
		"module " + none,
		"tool example.com/x@" + next,
		"require " + none + " v1.0.0",
		"example.com/x " + next + " h1:Qw==",
		// A directive Go does not know, and one whose argument is no version.
		"future example.com/x " + next,
		"toolchain " + next,
		// A directive Go refuses makes it refuse the file, and the time of an
		// accepted line is read too.
		"require example.com/x " + next + "\nfuture example.com/y\n",
		"module m\nmodule n\n\nrequire example.com/x " + next + "\n",
		"go 1.27\n\ngo 1.27\n\nrequire example.com/x " + next + "\n",
		"go " + next + "\nrequire example.com/x " + next + "\n",
		"godebug x\n\nrequire example.com/x " + next + "\n",
		"tool a b\n\nrequire example.com/x " + next + "\n",
		"replace example.com/x/v2 v1.2.3-0." + stamp + "-abcdefabcdef => example.com/y\n",
		"(\n)\nrequire example.com/x " + next + "\n",
		"()\nrequire example.com/x " + next + "\n",
		"require x (\n\texample.com/y " + next + "\n)\n",
		"require (\n\t" + next + "\n)\n",
		"retract [ " + next + " , v1.5.0\n",
		"require example.com/x [" + next + "]",
		"require example.com/x " + next + " v1.5.0",
		"require example.com/x",
		"require example.com/x/v2 v1.2.3-0." + stamp + "-abcdefabcdef",
		"replace example.com/x " + none + " => ../y " + next,
		"replace example.com/x => example.com/y",
		"replace example.com/x " + none + " => example.com/y",
		"replace example.com/x " + none + " => example.com/y@" + next,
		"retract " + next + " " + none,
		"retract [" + next + " v1.5.0]",
		"retract (" + next + ")",
		"require `" + next + "`",
		// A file that is not Go's syntax: Go refuses all of it.
		"require example.com/x " + next + "\n/* a comment between stars */",
		"require example.com/x \"" + next,
		"require (\n\texample.com/x " + next + "\n",
		"require (\n\texample.com/x " + next + "\n) extra",
		// A retract whose interval has no version in it, and a line of a block
		// that starts with the closing bracket and holds more: Go refuses both.
		"retract [",
		"require (\n) " + next + "\n",
		// A directory written with a back slash: Go refuses it on a system
		// whose separator is the slash, and the scan refuses it everywhere.
		"replace example.com/x " + none + " => ..\\local",
		"replace example.com/x " + none + " => \"..\\local\"",
		// No pseudo-version by Go's rule, or no time.
		"require example.com/x v0.1.2-" + stamp + "-abcdefabcdef",
		"require example.com/x " + strings.Replace(next, stamp, "21001301"+"000000", 1),
		"require example.com/x v1.2.3-0.21000101" + "0000-abcdefabcdef",
		"require example.com/x v01.2.3-0." + stamp + "-abcdefabcdef",
		"require example.com/x v1.2.3-rc.01.0." + stamp + "-abcdefabcdef",
		// A record Go accepts, with the version written through an escape:
		// left as it is, and read.
		"require example.com/x \"v0.0.0-\\x32" + "100101000000-abcdefabcdef\"",
	}
	for i, text := range sum {
		if got := withoutSumTimestamp(text); got != strings.ReplaceAll(text, stamp, unreadable) {
			t.Errorf("go.sum case %d: the time is not the only text that is replaced", i+1)
		}
	}
	for i, text := range mod {
		if got := withoutModTimestamp(text); got != strings.ReplaceAll(text, stamp, unreadable) {
			t.Errorf("go.mod case %d: the time is not the only text that is replaced", i+1)
		}
	}
	for i, text := range sumLeft {
		if got := withoutSumTimestamp(text); got != text {
			t.Errorf("go.sum case %d of the ones left alone: text is replaced", i+1)
		}
	}
	for i, text := range modLeft {
		if got := withoutModTimestamp(text); got != text {
			t.Errorf("go.mod case %d of the ones left alone: text is replaced", i+1)
		}
	}
	// The times are harmless: every eleven digits of every case, also inside
	// a longer run, is one the register never assigns.
	every := append(append(append(append([]string{}, sum...), mod...), sumLeft...), modLeft...)
	for i, text := range every {
		for offset, shape := range numberShapes(text) {
			if !unassignable(shape.digits, firstSafeYear) {
				t.Errorf("case %d holds, at byte %d, a number the register could assign: give the case another time", i+1, offset)
			}
		}
	}
}

// TestGoSumFieldsSplitAsGoDoes holds wordsOf to strings.Fields, with which
// the Go command reads the fields of a line of go.sum: on every character
// that is white space by Unicode's rule, alone and two together, on a byte
// that is no character, and at both ends of the line.
func TestGoSumFieldsSplitAsGoDoes(t *testing.T) {
	spaces := []string{" ", "\t", "\v", "\f", "\r", "\u0085", "\u00a0", "\u1680", "\u2000", "\u200a", "\u2028", "\u2029", "\u202f", "\u205f", "\u3000"}
	for _, a := range spaces {
		for _, b := range append([]string{"", "\xff"}, spaces...) {
			line := a + "example.com/x" + b + "v1.0.0" + a + "h1:Qw==" + b
			want := strings.Fields(line)
			words := wordsOf(line)
			same := len(words) == len(want)
			for i := 0; same && i < len(words); i++ {
				w := words[i]
				same = w.text == want[i] && line[w.at:w.at+len(w.text)] == w.text
			}
			if !same {
				t.Errorf("the fields of a line with U+%04X and %q in it are not what strings.Fields reads", []rune(a)[0], b)
			}
		}
	}
}

// TestOnlyARegularModuleFileLosesItsTime holds that the time of a
// pseudo-version is left out of the text of a tracked regular file named
// go.mod or go.sum, and out of the text of nothing else with such a name: a
// symbolic link is read by the text it points to, as every link is.
func TestOnlyARegularModuleFileLosesItsTime(t *testing.T) {
	stamp, unreadable := "21000101"+"000000", strings.Repeat("x", 14)
	line := "example.com/x v0.0.0-" + stamp + "-abcdefabcdef h1:Qw==\n"
	masked := "example.com/x v0.0.0-" + unreadable + "-abcdefabcdef h1:Qw==\n"
	for _, c := range []struct {
		name string
		path string
		kind int
		want string
	}{
		{"a regular file named go.sum", "go.sum", trackedRegular, masked},
		{"a regular file named go.sum under a directory", "testdata/go.sum", trackedRegular, masked},
		// A line of go.sum is no directive of go.mod: it is read as it is.
		{"a regular file named go.mod", "go.mod", trackedRegular, line},
		{"a regular file with another name", "go.sum.bak", trackedRegular, line},
		{"a regular file under a directory named go.sum", "go.sum/x", trackedRegular, line},
		{"a symbolic link named go.sum", "go.sum", trackedLink, line},
		{"a tracked file named go.sum that is gone", "go.sum", trackedMissing, line},
		{"a tracked thing named go.sum that is neither", "go.sum", trackedOther, line},
	} {
		if got := moduleText(c.path, c.kind, line); got != c.want {
			t.Errorf("the time is not treated as it should be for %s", c.name)
		}
	}
}

func TestTheScanDecidesLikeTheOwner(t *testing.T) {
	main := pick(t, keyMale)
	made := func(birthday string, sequence int) string { return phpCreate(birthday, sequence, main.Type) }
	// A number for a year from 2090 on is never assigned, whatever its date.
	// With the first safe year one year after the inventory's, the date
	// decides: that is how the rule is tried without making a number for a
	// date that has passed.
	cases := []struct {
		name         string
		digits       string
		unassignable bool
	}{
		{"the inventory's number", main.Value, false},
		{"a wrong check digit", main.Value[:9] + "00", true},
		{"a sequence of 999", made(main.Birthday, 999), true},
		{"a sequence of 0", made(main.Birthday, 0), true},
		{"30 February", made("2093-02-30", main.Sequence), true},
		{"29 February of a common year", made("2093-02-29", main.Sequence), true},
		{"a day of 0, which the register issues", made("2093-09-00", main.Sequence), false},
		{"a day of 37, which the register issues", made("2093-09-37", main.Sequence), false},
		{"a month of 13, which nothing rules out", made("2093-13-17", main.Sequence), false},
		{"a bisnummer for 30 February, which nothing rules out", phpCreate("2093-02-30", main.Sequence, 2), false},
	}
	for _, c := range cases {
		if !unassignable(c.digits, firstSafeYear) {
			t.Errorf("the scan says %s is one the register could assign in a year from 2090 on", c.name)
		}
		if got := unassignable(c.digits, 2094); got != c.unassignable {
			t.Errorf("the scan says %s is unassignable from 2094 on: %v, want %v", c.name, got, c.unassignable)
		}
	}

	none := map[string]bool{}
	zeros := strings.Repeat("0", 11)
	for _, c := range []struct{ text, category string }{
		{"x " + zeros + " y", "holds a number-shaped value that the inventory does not list"},
		{"x " + main.Value + " y", "holds a valid number for a year from 2090 on that the inventory does not list"},
	} {
		if got := unlisted(c.text, none, firstSafeYear); len(got) != 1 || got[2] != c.category {
			t.Errorf("the scan does not report one value at byte 2 as %q", c.category)
		}
	}
	// A year later, a value the register may issue is reported as what it is.
	for _, c := range []struct{ text, category string }{
		{"x " + made("2093-09-37", main.Sequence) + " y", "holds a number-shaped value with a day of 0 or above 31, which the register issues, and the inventory does not list it"},
		{"x " + made("2093-13-17", main.Sequence) + " y", "holds a number-shaped value with an encoded month that is no calendar month, which nothing rules out, and the inventory does not list it"},
		{"x " + main.Value + " y", "holds a valid number for a birth date that has passed, which the register assigns numbers for, and the inventory does not list it"},
	} {
		if got := unlisted(c.text, none, 2094); len(got) != 1 || got[2] != c.category {
			t.Errorf("a year later, the scan does not report one value at byte 2 as %q", c.category)
		}
	}
	// Inside a longer run, a value the register never assigns needs no entry.
	for _, d := range []string{zeros, made(main.Birthday, 999), main.Value[:9] + "00"} {
		if got := unlisted("7"+d+"3", none, firstSafeYear); len(got) != 0 {
			t.Errorf("the scan reports %d values inside a longer run, and wants none", len(got))
		}
	}
	// Inside a longer run, one it may issue does.
	if got := unlisted("7"+made("2093-09-37", main.Sequence)+"3", none, 2094); len(got) != 1 {
		t.Errorf("the scan reports %d values for a day code inside a longer run, and wants one", len(got))
	}
	// A listed value passes.
	if got := unlisted("a "+human(main.Value)+" b", map[string]bool{main.Value: true}, firstSafeYear); len(got) != 0 {
		t.Errorf("the scan reports a listed number, as %d values", len(got))
	}
	// A list ordinal is no part of the value it labels: the same grouped value
	// is reported after one as on its own, in every grouping the scan reads.
	for i, text := range []string{
		"1. " + human(zeros),
		"12. " + human(zeros),
		"3) " + strings.ReplaceAll(human(zeros), ".", "-"),
		"- " + human(zeros),
		"1. " + zeros,
		"1. " + main.Value,
	} {
		if got := unlisted(text, none, firstSafeYear); len(got) != 1 {
			t.Errorf("a value after a list ordinal, case %d: the scan reports %d values, and wants one", i, len(got))
		}
	}

	// What PHP's inputs make, decided from the inputs alone, agrees with the
	// rule on every number of the inventory, at the real year and one later.
	inv := loadInventory(t)
	for i, key := range inventoryKeys(t, inv) {
		n := inv.Numbers[key]
		for _, year := range []int{firstSafeYear, 2094} {
			fromNumber := !unassignable(n.Value, year)
			fromInputs := phpCategory(n.Birthday, &n.Sequence, n.Type, year) != ""
			if fromNumber != fromInputs {
				t.Errorf("inventory row %d: its number says the register could assign it: %v, and its inputs say: %v, for a first safe year of %d", i+1, fromNumber, fromInputs, year)
			}
		}
	}
	// The same for dates of the 2090s, whose numbers can be made and
	// compared: every combination of a date that exists or does not, a
	// sequence the register assigns or not, and a kind.
	combination := 0
	for _, birthday := range []string{main.Birthday, "2096-00-99", "2093-09-00", "2093-09-37", "2093-02-30", "2093-13-17"} {
		for _, sequence := range []int{0, 3, 999, 1000} {
			for _, kind := range []int{1, 2, 4, 5} {
				number := phpCreate(birthday, sequence, kind)
				for _, year := range []int{firstSafeYear, 2094} {
					combination++
					// PHP makes no number of a sequence it can not write in
					// three digits: its constructor refuses the text.
					fromNumber := len(number) == 11 && !unassignable(number, year)
					fromInputs := phpCategory(birthday, &sequence, kind, year) != ""
					if fromNumber != fromInputs {
						// The inputs are not printed: together they are a
						// complete input.
						t.Errorf("combination %d: the number says the register could assign it: %v, and the inputs say: %v, for a first safe year of %d", combination, fromNumber, fromInputs, year)
					}
				}
			}
		}
	}
	// A birthday with no year and no month is a series the register assigns,
	// whatever the day digits, when PHP picks a sequence itself. No sequence is
	// given, so no complete input is written.
	series := "a number of the series for an unknown birth year, which the register assigns"
	for day := 0; day < 100; day++ {
		if got := phpCategory(fmt.Sprintf("0000-00-%02d", day), nil, 1, firstSafeYear); got != series {
			t.Errorf("a birthday of an unknown year and day digits %d, with a sequence PHP picks, is not named the series", day)
		}
	}
	// The boundaries, with the inventory's own date and with dates of the
	// 2090s: the register assigns 1 to 998, and PHP picks such a one itself;
	// with the first safe year one year after the inventory's, a date decides.
	before := "a valid number for a birth date before 2094, which the register assigns numbers for"
	dayCode := "a number-shaped value with a day of 0 or above 31, which the register issues"
	monthOut := "a number-shaped value with an encoded month that is no calendar month, which nothing rules out"
	at := func(n int) *int { return &n }
	for i, c := range []struct {
		birthday  string
		sequence  *int
		kind      int
		firstSafe int
		want      string
	}{
		{main.Birthday, &main.Sequence, main.Type, firstSafeYear, ""},
		{main.Birthday, &main.Sequence, main.Type, 2094, before},
		{main.Birthday, nil, main.Type, 2094, before},
		{main.Birthday, at(0), main.Type, 2094, ""},
		{main.Birthday, at(1000), main.Type, 2094, ""},
		{main.Birthday, at(-1), main.Type, 2094, ""},
		{main.Birthday, &main.Sequence, 7, 2094, ""},
		{"2093-09-37", &main.Sequence, main.Type, 2094, dayCode},
		{"2093-09-37", at(999), main.Type, 2094, ""},
		{"2093-02-30", &main.Sequence, main.Type, 2094, ""},
		{"2093-13-17", &main.Sequence, main.Type, 2094, monthOut},
		{"2093-13-17", &main.Sequence, main.Type, firstSafeYear, ""},
		{"2093-02-30", &main.Sequence, 2, 2094, monthOut},
		{"2093-02-30", &main.Sequence, 2, firstSafeYear, ""},
		{"2199-10-19", at(2), main.Type, firstSafeYear, ""},
	} {
		if got := phpCategory(c.birthday, c.sequence, c.kind, c.firstSafe); got != c.want {
			t.Errorf("boundary case %d: the inputs are not named as they should be", i)
		}
	}
}

func TestTheScanSeesTheCallsThatMakeANumber(t *testing.T) {
	quiet := linesOf(t, "testdata/scan/quiet.md")
	main := pick(t, keyMale)
	before2094 := "is a birthday built from a date before 2094, which the register assigns numbers for"
	unknown := "is a birthday built from an unknown year: those series are in use"

	// In the repository, at the real year, nothing in the quiet file builds a
	// number anybody could hold, in a guide or in a test. In a test the prose
	// of its first two lines is not read.
	for _, testFile := range []bool{false, true} {
		source := strings.Join(quiet, "\n")
		if testFile {
			source = quiet[2]
		}
		if got := len(birthdayProblems(source, testFile, firstSafeYear)); got != 0 {
			t.Errorf("the scan flags %d calls in the quiet file (test file: %v)", got, testFile)
		}
	}

	// One first safe year later, the inventory's own inputs count: a Go call
	// and a PHP call for the inventory's number are reported.
	phpCall := "cre" + "ate(" + strconv.Quote(main.Birthday) + ", " + strconv.Itoa(main.Sequence) + ")"
	source := quiet[2] + "\n" + phpCall
	found := birthdayProblems(source, false, 2094)
	at := strings.Index(source, "Born"+"On(")
	category, call := "", ""
	if len(found) == 2 {
		category, call = found[at].category, found[at].call
	}
	if category != before2094 || call != "Born"+"On(2093, time.September, 17)" || found[len(quiet[2])+1].call != "create("+strconv.Quote(main.Birthday)+", "+strconv.Itoa(main.Sequence) {
		t.Errorf("the scan reports %d calls a year later, want the Go call and the PHP call, with their categories", len(found))
	}
	for i, c := range []struct{ call, want string }{
		{"rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)", before2094},
		{"rrn.Create(rrn.Born" + "InYear(2093, 99), 3, rrn.KindRijksregisternummer)", before2094},
		// A birth expression alone: no sequence, so no recipe.
		{"rrn.Born" + "Unknown(" + main.Value[4:6] + ")", unknown},
		{"rrn.Born" + "InYear(0, " + main.Value[4:6] + ")", ""}, // a year of 0 is outside 1900 to 2099
		// PHP's create with a birthday only, or with a sequence the register
		// never assigns: nothing is worked out.
		{"cre" + "ate('0000-00-" + main.Value[4:6] + "')", "makes a number of the series for an unknown birth year, which the register assigns"},
		{"cre" + "ate('0000-00-" + main.Value[4:6] + "', 999)", ""},
		{"cre" + "ate('2093-09-37', 3)", "makes a number-shaped value with a day of 0 or above 31, which the register issues"},
		{"cre" + "ate('2093-02-30', 1)", ""},
		// A year later, a month outside the calendar is no reason, and neither
		// is a date that does not exist behind a kind that moves the month.
		// The kind is the one the call writes, or PHP's default.
		{"cre" + "ate('2093-13-17', 3)", "makes a number-shaped value with an encoded month that is no calendar month, which nothing rules out"},
		{"cre" + "ate('2093-13-17', 3, 1)", "makes a number-shaped value with an encoded month that is no calendar month, which nothing rules out"},
		{"cre" + "ate('2093-02-30', 1, 2)", "makes a number-shaped value with an encoded month that is no calendar month, which nothing rules out"},
		{"cre" + "ate('2093-02-30', 1, 1)", ""},
		{"cre" + "ate('2093-02-30', 1, KIND)", "makes a number-shaped value with an encoded month that is no calendar month, which nothing rules out"},
		{"cre" + "ate('1899-02-30', 998)", ""},
		// Blanks between the name and the parenthesis: Go and PHP read the
		// call as they do without them.
		{"rrn.Born" + "On (2093, time.September, 17)", before2094},
		{"rrn.Born" + "On\t\t(2093, 9, 17)", before2094},
		{"rrn.Create(rrn.Born" + "InYear (2093, 99), 3, rrn.KindRijksregisternummer)", before2094},
		{"rrn.Born" + "Unknown (" + main.Value[4:6] + ")", unknown},
		{"cre" + "ate ('2093-09-37', 3)", "makes a number-shaped value with a day of 0 or above 31, which the register issues"},
		// A month that is not a literal: in a guide, that is no call.
		{"rrn.Born" + "On(2093, monthVar, 17)", ""},
		{"rrn.Born" + "On(2093, time.Month(9), 17)", ""},
		{"rrn.Born" + "On(2093, Septembr, 17)", ""},
		// A month in hexadecimal: a number, as Go writes it.
		{"rrn.Born" + "On(2093, 0x9, 17)", before2094},
		{"rrn.Born" + "On(2093, 0X09, 17)", before2094},
		{"rrn.Born" + "On(2093, 0x13, 17)", ""},                // 19: a month outside the calendar
		{"rrn.Born" + "On(2093, 0x11, 17)", ""},                // 17, not November: a month outside the calendar
		{"rrn.Born" + "On(2093, 0x100000000, 17)", ""},         // 4294967296: a month outside the calendar
		{"rrn.Born" + "On(2093, 0x0_9, 17)", before2094},       // with an underscore, as Go writes a number
		{"rrn.Born" + "On(2093, 0x1_3, 17)", ""},               // 19 with an underscore: a month outside the calendar
		{"rrn.Born" + "On(2093, 0x10000000000000000, 17)", ""}, // too large for an int64: Go refuses the file
		// As Go reads a number: octal with a leading 0, binary, and an
		// underscore after the base prefix.
		{"rrn.Born" + "On(2093, 014, 17)", before2094},
		{"rrn.Born" + "On(2093, time.January, 037)", before2094},
		{"rrn.Born" + "On(2093, 0b1001, 17)", before2094},
		{"rrn.Born" + "On(0x82d, 0X_A, 17)", before2094},
		{"rrn.Born" + "On(2093, 08, 17)", ""},            // no literal Go accepts: no number
		{"rrn.Born" + "On(2093, 0x1 + 8, 17)", ""},       // an expression: in a guide, that is no call
		{"rrn.Born" + "Unknown(0143)", unknown},          // 99: the series of an unknown year
		{"rrn.Born" + "Unknown(0144)", ""},               // 100: no number
		{"rrn.Born" + "InYear(04055, 0143)", before2094}, // 2093 and 99
		{"rrn.Born" + "InYear(2093, 0144)", ""},          // 100: day digits above 99
		{"rrn.Born" + "On(2093, 9, 0x11)", before2094},   // the 17th, in hexadecimal
		{"rrn.Born" + "InYear(2093, 0x63)", before2094},  // 99, in hexadecimal
		{"rrn.Born" + "Unknown(0x63)", unknown},          // 99, in hexadecimal
		// A comma after the last argument, as Go allows.
		{"rrn.Born" + "On(2093, 11, 18,)", before2094}, // a birthday the port makes a number of
		{"rrn.Born" + "On(2093, 0, 18,)", ""},          // and one it refuses: the month
		{"rrn.Born" + "InYear(2093, 0x63,)", before2094},
		{"rrn.Born" + "Unknown(0143,)", unknown},
		// A newline after the last argument: a call with a comma before it,
		// and no call without one.
		{"rrn.Born" + "On(2093, 11, 18,\n)", before2094},
		{"rrn.Born" + "On(2093, 11, 18\n)", ""},
		{"rrn.Born" + "Unknown(0143,\n)", unknown},
		{"rrn.Born" + "On(2093, 11, 18, 5)", ""}, // four arguments: no call
		// A sign is no part of a guide's literal.
		{"rrn.Born" + "On(+2093, 11, 18)", ""},
		// A comment is not read: not between the name and the parenthesis,
		// and not among the arguments.
		{"rrn.Born" + "On /* c */ (2093, 11, 18)", ""},
		{"rrn.Born" + "On(2093, /* c */ 11, 18)", ""},
		// Go's whitespace around a separator: any of it after one, and never
		// a newline before a comma. Before the closing parenthesis without a
		// comma: blanks, a tab or a carriage return, and nothing else.
		{"rrn.Born" + "On(2093\n, 9, 17)", ""}, // a newline before a comma
		{"rrn.Born" + "On(2093, 9\n, 17)", ""},
		{"rrn.Born" + "On(2093, 9, 17\r)", before2094},      // a carriage return before the closing parenthesis
		{"rrn.Born" + "On(2093,\t9,\n17,\r\n)", before2094}, // after a separator, any of Go's whitespace
		{"rrn.Born" + "On(2093,\f9, 17)", ""},               // a form feed is not Go's whitespace
		{"rrn.Born" + "On(\f2093, 9, 17)", ""},              // not after the opening parenthesis either
		{"rrn.Born" + "Unknown(\f0143)", ""},
		// A call written over several lines.
		{"rrn.Born" + "On(2093, 9, 17,\n )", before2094},
		{"rrn.Born" + "On(\n2093,\n9,\n17,\n)", before2094},
		// Too large for an int64, its sign counted: Go refuses the file.
		{"rrn.Born" + "On(2093, 0xFFFFFFFFFFFFFFFF, 18)", ""},
	} {
		got := birthdayProblems(c.call, false, 2094)
		gotCategory := ""
		for _, problem := range got {
			gotCategory = problem.category
		}
		if (len(got) == 1) != (c.want != "") || gotCategory != c.want {
			t.Errorf("in a guide, call %d is not reported as it should be", i)
		}
	}
	// In a test file, a call with variables counts too.
	for i, c := range []struct {
		call string
		want string
	}{
		{"rrn.Born" + "On(2093, m, d)", before2094},
		{"rrn.Born" + "On(" + "2093" + ", m, d)", before2094},
		{"rrn.Born" + "On(2093, time.September, 17)", before2094},
		{"rrn.Born" + "InYear(2093, day)", before2094},
		{"rrn.Born" + "On(2100, m, d)", ""},                         // the port refuses the year
		{"rrn.Born" + "On(2093, time.February, 30)", ""},            // and a date that does not exist
		{"rrn.Born" + "InYear(2093, 100)", ""},                      // and day digits above 99
		{"rrn.Born" + "On(2093, 13, 17)", ""},                       // and a month outside the calendar
		{"rrn.Born" + "On(0, time.January, 1)", ""},                 // and a year of 0 with a month
		{"rrn.Born" + "Unknown(day)", unknown},                      // a symbolic day: no recipe
		{"rrn.Born" + "InYear(0, day)", ""},                         // a year of 0 is outside 1900 to 2099
		{"rrn.Born" + "On (2093, m, d)", before2094},                // blanks before the parenthesis
		{"rrn.Born" + "On(2093, monthVar, 17)", before2094},         // a month that is no literal counts here
		{"rrn.Born" + "Unknown (" + main.Value[4:6] + ")", unknown}, // blanks there too
		{"rrn.Born" + "On(2093, 0x9, 17)", before2094},              // a month in hexadecimal
		{"rrn.Born" + "On(2093, time.Month(9), 17)", before2094},    // a call in the month's place: unknown, it counts
		{"rrn.Born" + "On(2093, 0x100000000, 17)", ""},              // 4294967296: a month outside the calendar
		{"rrn.Born" + "On(2093, 0x1 + 8, 17)", before2094},          // an expression: it counts here
		{"rrn.Born" + "On(2093, 0x0_9, 17)", before2094},            // with an underscore, as Go writes a number
		{"rrn.Born" + "On(2093, 0x1_3, 17)", ""},                    // 19 with an underscore: a month outside the calendar
		{"rrn.Born" + "On(2093, 0x10000000000000000, 17)", ""},      // too large for an int64: Go refuses the file
		{"rrn.Born" + "On(2093, 0x100000000, day)", ""},             // a month outside the calendar, whatever the day is
		{"rrn.Born" + "On(2093, m, 32)", ""},                        // a day no month has, whatever the month is
		// As Go reads a number: octal with a leading 0, binary, and an
		// underscore after the base prefix.
		{"rrn.Born" + "On(2093, 014, 17)", before2094},
		{"rrn.Born" + "On(2093, time.January, 037)", before2094},
		{"rrn.Born" + "On(2093, 0b1001, 17)", before2094},
		{"rrn.Born" + "On(0x82d, 0X_A, 17)", before2094},
		{"rrn.Born" + "On(2093, 08, 17)", ""},                                // no literal Go accepts: no number
		{"rrn.Born" + "On(2093, 0x10000000000000000 >> 61, 17)", before2094}, // an expression: it counts here
		{"rrn.Born" + "On(2093, m, 0)", ""},                                  // day 0: no month has it, whatever the month is
		{"rrn.Born" + "On(2093, m, 040)", ""},                                // 32: a day no month has
		{"rrn.Born" + "On(2093, m, 037)", before2094},                        // the 31st: some month has it
		{"rrn.Born" + "On(2093, 015, day)", ""},                              // 13: a month outside the calendar, whatever the day is
		{"rrn.Born" + "On(2093, -1, 17)", ""},                                // a month below 1, with a sign
		{"rrn.Born" + "InYear(04055, 0143)", before2094},                     // 2093 and 99, as Go reads them
		{"rrn.Born" + "InYear(2093, 0144)", ""},                              // 100: day digits above 99
		{"rrn.Born" + "InYear(2093 + 7, day)", before2094},                   // a year that is an expression counts here
		{"rrn.Born" + "InYear(yearVar, 17)", ""},                             // a year that is a name: the call is not read
		{"rrn.Born" + "Unknown(0143)", unknown},                              // 99: the series of an unknown year
		{"rrn.Born" + "Unknown(0144)", ""},                                   // 100: no number
		{"rrn.Born" + "Unknown(-1)", ""},                                     // a day below 0, with a sign
		{"rrn.Born" + "On(2093, 10, 0x1f)", before2094},                      // the 31st, in hexadecimal
		// A comma after the last argument, as Go allows.
		{"rrn.Born" + "On(2093, 11, 18,)", before2094}, // a birthday the port makes a number of
		{"rrn.Born" + "On(2093, 0, 18,)", ""},          // and one it refuses: the month
		{"rrn.Born" + "On(2093, 11, 31,)", ""},         // and one it refuses: the date
		{"rrn.Born" + "InYear(2093, 0x63,)", before2094},
		{"rrn.Born" + "InYear(2093, 100,)", ""}, // day digits above 99
		{"rrn.Born" + "Unknown(0143,)", unknown},
		{"rrn.Born" + "Unknown(100,)", ""}, // no number
		// A sign before the year.
		{"rrn.Born" + "On(+2093, 11, 18)", before2094},
		{"rrn.Born" + "On(-2093, 11, 18)", ""}, // a year below 1900
		{"rrn.Born" + "InYear(+2093, 17)", before2094},
		// A comment before the year is not read. Among the other arguments it
		// is left out, wherever it stands: a number keeps its value and a
		// month its name; anything else is unknown.
		{"rrn.Born" + "On( /* c */ 2093, 11, 18)", ""},
		{"rrn.Born" + "On(2093, 11 /* c */, 18)", before2094},
		{"rrn.Born" + "On(2093, /* c */ 11, 18)", before2094},
		{"rrn.Born" + "On(2093, /* c */ 0, 18)", ""}, // the month is 0: no number
		{"rrn.Born" + "On(2093, 0 /* c */, 18)", ""}, // the month is 0: no number
		// A comment between the name and the parenthesis is not read.
		{"rrn.Born" + "On /* c */ (2093, 11, 18)", ""},
		// Too large for an int64, its sign counted: Go refuses the file.
		{"rrn.Born" + "On(2093, 0xFFFFFFFFFFFFFFFF, 18)", ""},
		{"rrn.Born" + "On(2093, -0xFFFFFFFFFFFFFFFF, 18)", ""},
		{"rrn.Born" + "On(2093, -0x8000000000000000, 18)", ""}, // the least int64: a month below 1
		// A list Go refuses is no call: two commas, an argument missing or
		// one too many, or a token Go does not read.
		{"rrn.Born" + "On(2093, 11, 18,,)", ""},
		{"rrn.Born" + "Unknown(99,,)", ""},
		{"rrn.Born" + "Unknown(82,,)", ""}, // the last empty segment is dropped; the one before it is an argument missing
		{"rrn.Born" + "On(2093, 9,,)", ""},
		{"rrn.Born" + "Unknown()", ""}, // no argument: Go refuses the call
		{"rrn.Born" + "On()", ""},
		{"rrn.Born" + "InYear()", ""},
		{"rrn.Born" + "On(2093, 9)", ""},
		{"rrn.Born" + "On(2093, 9, 17, 5)", ""},
		{"rrn.Born" + "InYear(2093,)", ""},
		{"rrn.Born" + "InYear(2093, 17, 5)", ""},
		{"rrn.Born" + "On(2093, 9, @)", ""},
		{"rrn.Born" + "On(2093, [9, 17)", ""},
		{"rrn.Born" + "InYear(2093, [17)", ""}, // a bracket left open
		{"rrn.Born" + "On(2093, 9, [17)", ""},
		{"rrn.Born" + "Unknown(,)", ""}, // an empty argument
		{"rrn.Born" + "On(2093, , 17)", ""},
		{"rrn.Born" + "On(2093\n, 9, 17)", ""}, // a newline before a comma
		// A comma inside a comment, a string, a brace or a bracket separates nothing.
		{"rrn.Born" + "On(2093, 9 /* a, b */, 17)", before2094},
		{"rrn.Born" + "On(2093, 0 /* a, b */, 17)", ""},                     // the month is 0: no number
		{"rrn.Born" + `On(2093, 9, strings.Index("a,b", "b"))`, before2094}, // a comma inside a string separates nothing
		{"rrn.Born" + "On(2093, 9, []int{9, 0}[0])", before2094},            // nor one inside a brace
		{"rrn.Born" + "On(2093, 9, pick[int, int](17))", before2094},        // nor one inside a bracket
		// A parenthesis inside a comment or a string is no delimiter: the
		// list is read as Go reads it.
		{"rrn.Born" + "On(2093, 9 /* ) */, 17)", before2094},
		{"rrn.Born" + "On(2093, /* ) */ 0, 17)", ""},          // the month is 0: no number
		{"rrn.Born" + "On(2093, 9, days[\")\"])", before2094}, // a closing parenthesis inside a string
		{"rrn.Born" + "On(2093, 9, days[\"]\"])", before2094}, // a closing bracket inside a string
		// A newline after the last argument: a call with a comma before it,
		// and no call without one, nor with a line comment before it.
		{"rrn.Born" + "On(2093, 11, 18,\n)", before2094},
		{"rrn.Born" + "On(2093, 11, 18\n)", ""},
		{"rrn.Born" + "On(2093, 11, 18 // c\n)", ""},
		{"rrn.Born" + "On(2093, 11, // c\n18,)", before2094},
		// A comment after the comma that ends the arguments.
		{"rrn.Born" + "On(2092, 4, 23, /* end */)", before2094},
		{"rrn.Born" + "On(2092, 4, 23, // end\n)", before2094},
		{"rrn.Born" + "Unknown(82, /* end */)", unknown},
		{"rrn.Born" + "Unknown(/* none */)", ""}, // no argument: Go refuses the call
		{"rrn.Born" + "On(2093, /* c */, 17)", ""},
		// A semicolon inside an argument is Go's; one between the arguments
		// refuses the list.
		{"rrn.Born" + "On(2093, 9, struct{A int; B int}{23, 24}.A)", before2094},
		{"rrn.Born" + "On(2093, 9, struct {\nA int\nB int\n}{23, 24}.A)", before2094},
		{"rrn.Born" + "On(2093, 9; 17)", ""},
		// A bracket closed by a brace is no call Go accepts. An argument
		// that is no whole expression is not seen as such, and counts.
		{"rrn.Born" + "On(2093, 9, [23})", ""},
		{"rrn.Born" + "On(2093, 9, 23 +)", before2094},
		// A call in the month's place: unknown, it counts.
		{"rrn.Born" + "On(2093, monthOf(4), 17)", before2094},
		// A comment before a sign or after a month's name is left out.
		{"rrn.Born" + "On(2093, /* note */ -1, 17)", ""},      // the month is -1
		{"rrn.Born" + "On(2093, time.April /* c */, 31)", ""}, // April has no 31st
		{"rrn.Born" + "On(2093, time.April /* c */, 30)", before2094},
		{"rrn.Born" + "On(2093, time./* c */April, 31)", ""}, // a comment inside a month's name: April has no 31st
		{"rrn.Born" + "On(2093, time./* c */April, 30)", before2094},
		// A carriage return inside a comment is no token either.
		{"rrn.Born" + "On(2093, /* a\rb */ -1, 17)", ""}, // the month is -1
		{"rrn.Born" + "On(2093, /* a\rb */ 9, 17)", before2094},
		{"rrn.Born" + "On(2093, time.April /* a\rb */, 31)", ""}, // April has no 31st
		{"rrn.Born" + "On(2093, 9, // a\rb\n17)", before2094},    // a line comment after a comma
		{"rrn.Born" + "On(2093, 9, 17, /* a\rb */)", before2094},
		// A line comment after an argument and before its comma: the newline
		// ends a statement there, and Go refuses the call.
		{"rrn.Born" + "On(2093, 9 // c\n, 17)", ""},
		// Signs are tokens of their own: each minus turns the sign, and a plus
		// keeps it. Go writes -- and ++ as statements of their own, and an
		// argument must be an expression: among the arguments of a call,
		// outside every parenthesis, bracket and brace of an argument, Go
		// refuses them, an operand before them or not. Deeper in, the scan
		// does not tell a statement from what is not one: a call whose
		// argument holds a function's body with such a statement counts, and
		// so does one Go refuses, as `return nums[0]++` in a body, or
		// `(nums[0]--)`.
		{"rrn.Born" + "On(2093, - -1, 17)", before2094}, // January the 17th
		{"rrn.Born" + "On(2093, + +1, 17)", before2094}, // January the 17th
		{"rrn.Born" + "On(2093, - +1, 17)", ""},         // -1: a month below 1
		{"rrn.Born" + "On(2093, --1, 17)", ""},
		{"rrn.Born" + "On(2093, ---1, 17)", ""},
		{"rrn.Born" + "On(2093, ++9, 17)", ""},
		{"rrn.Born" + "On(2093, 9, 17--)", ""},
		{"rrn.Born" + "On(2093, 9, days[17]--)", ""},
		{"rrn.Born" + "On(2093, 4, nums[0]--)", ""},
		{"rrn.Born" + "On(2093, 4, nums[0], --)", ""},
		{"rrn.Born" + "On(2093, ++, 23)", ""},
		{"rrn.Born" + "On(2093, 4, func() int { d := 22; d++; return d }())", before2094},
		{"rrn.Born" + "InYear(2093, func() int { d := 24; d--; return d }())", before2094},
		{"rrn.Born" + "On(2093, time.April, func() int { d := 30; d--; return d }())", before2094},
		{"rrn.Born" + "On(2093, 4, func() int { d := 23; for i := 0; i < 1; i++ { d = 17 }; return d }())", before2094},
		{"rrn.Born" + "On(2093, 4, func(d int) int { d--; if d > 0 { return d }; return d + 1 }(24))", before2094},
		{"rrn.Born" + "On(2093, func() time.Month { m := time.March; m++; return m }(), 23)", before2094},
		{"rrn.Born" + "On(2093, 4, (func(d int) int { { d++ }; return d })(22))", before2094},
		{"rrn.Born" + "On(2093, 4, []int{func() int { d := 22; d++; return d }()}[0])", before2094},
		{"rrn.Born" + "On(2093, 4, []int{23}[func() int { i := -1; i++; return i }()])", before2094},
		{"rrn.Born" + "On(2093, 4, len(\"++--\") + 19)", before2094},   // the operators in a string are no tokens
		{"rrn.Born" + "On(2093, 4 /* -- */, 23 /* ++ */)", before2094}, // nor in a comment
		{"rrn.Born" + "On(2093, 4, func() int { d := 23; return func() int { d--; return d }() }())", before2094},
		{"rrn.Born" + "Unknown(func() int { d := 22; d++; return d }())", unknown},
		{"rrn.Born" + "On(2093, 4, 23, func() int { d := 23; d++; return d }())", ""}, // four arguments: no call
		// A statement where a value is needed: Go refuses the call, and the
		// scan counts it, as it counts any argument it does not read whole.
		{"rrn.Born" + "On(2093, 4, func() int { return nums[0]++ }())", before2094},
		{"rrn.Born" + "On(2093, 4, (nums[0]--))", before2094},
		{"rrn.Born" + "On(2093, 4, []int{nums[0]++}[0])", before2094},
		// An expression that starts with a number the port refuses is no
		// number the scan knows, and counts.
		{"rrn.Born" + "On(2093, 13 + m, 17)", before2094},
		// A month's name in parentheses, or behind a dot that is not `time.`, is
		// no name the scan knows.
		{"rrn.Born" + "On(2093, (time.April), 31)", before2094},
		{"rrn.Born" + "On(2093, m.April, 31)", before2094}, // a field named April: no name the scan knows
		{"rrn.Born" + "On(2093, - -13, 17)", ""},           // 13 with two signs: a month outside the calendar
		// A form feed is not Go's whitespace.
		{"rrn.Born" + "On(2093,\f9, 17)", ""},
		{"rrn.Born" + "On(\f2093, 9, 17)", ""},
		// No closing parenthesis: Go refuses the file.
		{"rrn.Born" + "On(2093, 11, 18", ""},
		{"rrn.Born" + "Unknown(0143", ""},
		// A call written over several lines, with a comment after a comma.
		{"rrn.Born" + "On(2093, 9, 17,\n )", before2094},
		{"rrn.Born" + "On(\n2093,\n9,\n17,\n)", before2094},
		{"rrn.Born" + "On(2093, 9, 17, // end\n)", before2094},
		{"rrn.Born" + "InYear(2093, 17 /* d */)", before2094},
		{"rrn.Born" + "Unknown(99 /* d */)", unknown},
		{"rrn.Born" + "Unknown(101 /* d */)", ""},
		// A parenthesis inside a comment, or one that brackets an argument,
		// is no delimiter of the call.
		{"rrn.Born" + "On(2093, 9 /* ( */, 17)", before2094},
		{"rrn.Born" + "On(2093, 9, (17))", before2094},
		{"rrn.Born" + "On(2093, /* ( */ 9, 17)", before2094},
		{"rrn.Born" + "On(2093, 9, 17, 5 /* x */)", ""},
	} {
		got := birthdayProblems(c.call, true, 2094)
		gotCategory := ""
		for _, problem := range got {
			gotCategory = problem.category
		}
		if (len(got) == 1) != (c.want != "") || gotCategory != c.want {
			t.Errorf("in a test file, call %d is not reported as it should be", i)
		}
	}
	// Prose that names the functions is not a call: the quiet file's first two
	// lines, in a guide.
	if got := len(birthdayProblems(quiet[0]+"\n"+quiet[1], false, 2094)); got != 0 {
		t.Errorf("the scan flags %d calls in prose", got)
	}
	// In a test file, a call is kept from its name to the parenthesis that
	// closes it, as it is written.
	for i, c := range []struct{ source, call string }{
		{"rrn.Create(rrn.Born" + "On(2093, 9, 17,), 3, rrn.KindRijksregisternummer)", "Born" + "On(2093, 9, 17,)"},
		{"b := rrn.Born" + "On (\n\t2093, // y\n\ttime.September /* m */, 17,\n)", "Born" + "On (\n\t2093, // y\n\ttime.September /* m */, 17,\n)"},
		{"rrn.Create(rrn.Born" + "InYear(2093, 0x63), 3, rrn.KindRijksregisternummer)", "Born" + "InYear(2093, 0x63)"},
		{"_ = rrn.Born" + "Unknown(99 /* d */)", "Born" + "Unknown(99 /* d */)"},
	} {
		found := birthdayProblems(c.source, true, 2094)
		if len(found) != 1 || found[strings.Index(c.source, "Born")].call != c.call {
			t.Errorf("in a test file, the call of row %d is not kept as it is written", i)
		}
	}
}

// TestTheGuideAndGoReadAnIntegerAlike holds the spelling of an integer a
// guide may hold to what Go reads. Over every text of up to five characters
// made of digits, the base prefixes, a letter and the underscore, the
// pattern takes exactly the texts Go reads as one integer literal, and the
// reading of an argument takes those, and only those, for numbers.
func TestTheGuideAndGoReadAnIntegerAlike(t *testing.T) {
	spelling := regexp.MustCompile(`^` + goInt + `$`)
	const alphabet = "0189xboaF_"
	text := make([]byte, 5)
	seen := 0
	var visit func(n int)
	visit = func(n int) {
		for i := 0; i < len(alphabet); i++ {
			text[n-1] = alphabet[i]
			one := string(text[:n])
			seen++
			_, err := strconv.ParseUint(one, 0, 64)
			number := intLiteral(one).kind == argNumber
			if spelling.MatchString(one) != (err == nil) || number != (err == nil) {
				t.Errorf("combination %d, of %d characters, is not read alike", seen, n)
				return
			}
			if n < len(text) {
				visit(n + 1)
			}
		}
	}
	visit(1)
	if seen != 111110 {
		t.Errorf("the texts checked number %d, want 111110", seen)
	}
}

// TestTheReadingOfANumberStaysInsideInt64 holds the value a signed literal
// gives at the bounds of an int64: a constant beyond them Go refuses, so the
// scan makes no number of it, and never wraps one into the calendar.
func TestTheReadingOfANumberStaysInsideInt64(t *testing.T) {
	for i, c := range []struct {
		text string
		want arg
	}{
		{"0x7FFFFFFFFFFFFFFF", arg{value: math.MaxInt64, kind: argNumber}},
		{"+0x7FFFFFFFFFFFFFFF", arg{value: math.MaxInt64, kind: argNumber}},
		{"-0x7FFFFFFFFFFFFFFF", arg{value: -math.MaxInt64, kind: argNumber}},
		{"-0x8000000000000000", arg{value: math.MinInt64, kind: argNumber}},
		{"0x8000000000000000", arg{kind: argNever}},
		{"-0x8000000000000001", arg{kind: argNever}},
		{"0xFFFFFFFFFFFFFFFF", arg{kind: argNever}},
		{"-0xFFFFFFFFFFFFFFFF", arg{kind: argNever}},
		{"0x10000000000000000", arg{kind: argNever}},
		{"-0x10000000000000000", arg{kind: argNever}},
	} {
		if got := intLiteral(c.text); got != c.want {
			t.Errorf("the text of row %d is not read as it should be", i)
		}
	}
}

// TestANumberIsReadAsGoReadsIt holds what the scan makes of an argument's
// text: one integer literal, with signs or without, comments left out
// wherever they stand, and nothing else.
func TestANumberIsReadAsGoReadsIt(t *testing.T) {
	for i, c := range []struct {
		text string
		want arg
	}{
		{"9", arg{value: 9, kind: argNumber}},
		{"\t9\n", arg{value: 9, kind: argNumber}},
		{"+9", arg{value: 9, kind: argNumber}},
		{"-9", arg{value: -9, kind: argNumber}},
		{"- -9", arg{value: 9, kind: argNumber}},
		{"+-9", arg{value: -9, kind: argNumber}},
		{"- +9", arg{value: -9, kind: argNumber}},
		{"+ +9", arg{value: 9, kind: argNumber}},
		{"/* c */ -9", arg{value: -9, kind: argNumber}},
		{"-\t-9", arg{value: 9, kind: argNumber}},
		{"9 /* a\rb */", arg{value: 9, kind: argNumber}},
		{"9 // a\rb\n", arg{value: 9, kind: argNumber}},
		{"9;", arg{}},
		{"9 8", arg{}},
		{"9 +", arg{}},
		{"--9", arg{}},
		{"++9", arg{}},
		{"", arg{}},
		{"/* c */", arg{}},
		{"9 /* c", arg{kind: argNever}}, // a comment that is not terminated
	} {
		if got := intLiteral(c.text); got != c.want {
			t.Errorf("the text of row %d is not read as it should be", i)
		}
	}
}

// TestTheTokensOfAnArgumentAreGoTokens holds what argumentTokens keeps of an
// argument: the tokens Go's scanner reads, with their spellings, and without
// a comment or a semicolon Go puts in itself, at the end of the text or
// between two lines. A semicolon that is written stays.
func TestTheTokensOfAnArgumentAreGoTokens(t *testing.T) {
	for i, c := range []struct {
		text string
		want []string
	}{
		{"time.April", []string{"time", ".", "April"}},
		{"time.\nApril", []string{"time", ".", "April"}},
		{"time\n.April", []string{"time", ".", "April"}}, // readCall refuses this one, as Go does
		{"time /* x */ . /* x */ April", []string{"time", ".", "April"}},
		{"m.April", []string{"m", ".", "April"}},
		{"(time.April)", []string{"(", "time", ".", "April", ")"}},
		{"d := 22\nd++\nreturn d", []string{"d", ":=", "22", "d", "++", "return", "d"}},
		{"a;b", []string{"a", ";", "b"}},
		{"9;", []string{"9", ";"}},
		{`"x,y" == "x,y"`, []string{`"x,y"`, "==", `"x,y"`}},
		{`')' - 18`, []string{`')'`, "-", "18"}},
		{"", nil},
		{"/* c */", nil},
	} {
		if got := argumentTokens(c.text); !slices.Equal(got, c.want) {
			t.Errorf("the text of row %d is not read as it should be", i)
		}
	}
}

// linesOf gives the lines of the file the tests read for its calls, a file
// that builds no number. A failure names it by its role, never by its path:
// a test of the scan reports no path either.
func linesOf(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the quiet file cannot be read: %s", errKind(err))
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("the quiet file has %d lines, want at least 3", len(lines))
	}
	return lines
}

// A planted repository: the inventory with one number and two derived values,
// the one create case a derived value names, and files with planted cases.
type planted struct {
	root    string
	files   []string // tracked, in the order git lists them
	main    inventoryNumber
	zeros   string
	canary  string // the text of docs/canary.md
	goFile  string // the text of zz.go
	shaped  string // a time of a pseudo-version with a number-shaped value in it
	modLink string // the text of the symbolic link named go.mod
	goLink  string // the text of the symbolic link named zz_link.go
}

// place gives how the scan names a tracked file: by its number in the list,
// never by its path.
func (p planted) place(path string) string {
	return fmt.Sprintf("tracked file %d", slices.Index(p.files, path)+1)
}

// at gives how the scan names a position in a planted file.
func (p planted) at(path, text string, offset int) string {
	line, column := lineColumn(text, offset)
	return fmt.Sprintf("%s:%d:%d", p.place(path), line, column)
}

// shapedTime gives a time of a pseudo-version with a number-shaped value in
// it: from its third digit on, eleven digits are a number PHP makes of a
// date of the 2090s, so it is one the register never assigns. The hour, the
// minute and the second are made of that number's sequence and of its check
// digits. Every other window of eleven digits of the version carries wrong
// check digits on both bases: the other three of the time, and the four
// that the zeros of v0.0.0 make with it. The dates of the 2090s are tried
// in order until one gives such a time.
func shapedTime(t *testing.T, kind int) string {
	t.Helper()
	for year := 2090; year < 2100; year++ {
		for month := 1; month <= 12; month++ {
			for day := 1; day <= 28; day++ {
				birthday := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
				for hour := 0; hour < 24; hour++ {
					for minute := 0; minute < 6; minute++ {
						if hour == 0 && minute == 0 {
							continue
						}
						num := phpCreate(birthday, hour*10+minute, kind)
						if num[10] > '5' {
							continue
						}
						candidate := fmt.Sprintf("%04d%02d%02d%02d%d", year, month, day, hour, minute) + num[9:11] + "0"
						run := "000" + candidate
						clear := true
						for _, k := range []int{0, 1, 2, 3, 4, 6} {
							clear = clear && !formed(run[k:k+11])
						}
						if !clear {
							continue
						}
						if _, err := time.Parse("20060102150405", candidate); err == nil {
							return candidate
						}
					}
				}
			}
		}
	}
	t.Fatal("no time of a pseudo-version with a number-shaped value in it was found")
	return ""
}

func plantRepository(t *testing.T) planted {
	t.Helper()
	inv := readInventory(t, ".")
	main, ok := inv.Numbers[keyMale]
	if !ok {
		t.Fatal("the inventory has no number for the main row")
	}
	aHuman, ok := inv.Derived["a_human"]
	if !ok {
		t.Fatal("the inventory has no derived value for the human format")
	}
	ofCase := derivations["case-create-sequence-1000"]
	theCase, ok := createInputs(t, ".")[ofCase.ofCase]
	if !ok {
		t.Fatal("the create cases have no case that a derived value of the inventory names")
	}

	root := t.TempDir()
	p := planted{root: root, main: main, zeros: strings.Repeat("0", 11)}
	write := func(path, text string) string {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("a directory of the copy cannot be made: %s", errKind(err))
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatalf("a file of the copy cannot be written: %s", errKind(err))
		}
		p.files = append(p.files, path)
		return text
	}
	encode := func(v any) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal("a file of the copy cannot be encoded")
		}
		return string(raw) + "\n"
	}
	write(inventoryFile, encode(inventory{
		Numbers: map[string]inventoryNumber{keyMale: main},
		Derived: map[string]inventoryDerived{"a_human": aHuman, "case-create-sequence-1000": inv.Derived["case-create-sequence-1000"]},
	}))
	write(createCasesFile, encode(map[string]any{"cases": []any{map[string]any{"id": ofCase.ofCase, "input": theCase}}}))

	goCall := "rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)"
	marker := markerHead + markerTail
	canaryName := "docs/" + p.zeros + ".md"
	write(canaryName, "its name is a number-shaped value\n")
	p.canary = write("docs/canary.md", strings.Join([]string{
		"x " + p.zeros + " y",
		goCall,
		"cre" + "ate('2093-09-17', 3)",
		// In a file that is not Go, a marker has no authority.
		goCall + " " + marker + "1 call: planted, the call makes no number here",
		"x := 1 " + marker + "1 call: planted, it excuses nothing",
		// Blanks between the name of a call and its parenthesis: the call
		// counts all the same.
		strings.Replace(goCall, "Born"+"On(", "Born"+"On (", 1),
	}, "\n")+"\n")
	write("docs/"+keyMale+".md", "x "+p.zeros+" y\n")
	write("go.sum", "example.com/x v0.1.2-20261204000000-abcdef012345 h1:QWERTYUIOPasdfghjklZXCvbnm0123456789ABCD=\n")
	// A file named go.mod loses the time of a pseudo-version, and a symbolic
	// link named go.mod does not.
	p.shaped = shapedTime(t, main.Type)
	p.modLink = "require example.com/x v0.0.0-" + p.shaped + "-abcdefabcdef"
	write("go.mod", p.modLink+"\n")
	// In Go code, a marker has authority as a line comment only, and it
	// excuses no call that is written in a string.
	p.goFile = write("zz.go", strings.Join([]string{
		"package zz",
		"",
		"import \"time\"",
		"",
		"var _ = " + goCall + " " + marker + "1 call: planted, the call makes no number here",
		"var _ = " + goCall + " " + marker + "2 calls: planted, the line holds one",
		"var _ = \"" + marker + "1 call: planted, in a string\"",
		"var _ = \"" + goCall + "\" " + marker + "1 call: planted, for a call in a string",
	}, "\n")+"\n")
	if err := os.Symlink("x"+p.zeros+"y", filepath.Join(root, "docs", "link")); err != nil {
		t.Fatalf("a symbolic link of the copy cannot be made: %s", errKind(err))
	}
	p.files = append(p.files, "docs/link")
	if err := os.Symlink(p.modLink, filepath.Join(root, "docs", "go.mod")); err != nil {
		t.Fatalf("a symbolic link of the copy cannot be made: %s", errKind(err))
	}
	p.files = append(p.files, "docs/go.mod")
	// The text of a symbolic link named as Go code is no Go code: its marker
	// has no authority, and the call of its line counts as a guide's.
	p.goLink = goCall + " " + marker + "1 call: planted, a link is no Go code"
	if err := os.Symlink(p.goLink, filepath.Join(root, "zz_link.go")); err != nil {
		t.Fatalf("a symbolic link of the copy cannot be made: %s", errKind(err))
	}
	p.files = append(p.files, "zz_link.go")
	slices.Sort(p.files)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if err := exec.Command("git", append([]string{"-C", root}, args...)...).Run(); err != nil {
			t.Fatalf("git %s in the copy: %s", args[0], errKind(err))
		}
	}
	return p
}

// TestTheScanReportsAPlaceAndACategoryOnly plants cases in a copy of the
// repository's layout and holds the whole of what the scan reports to an
// exact list of places and categories: none of it holds a number, the inputs
// of one, a call, a count read from the file, or the path of the copy. The
// numbers planted are a value that is no number, and the inventory's own: one
// first safe year later counts as assignable.
func TestTheScanReportsAPlaceAndACategoryOnly(t *testing.T) {
	p := plantRepository(t)
	found := scanRepository(t, p.root, 2094)

	before2094 := "is a birthday built from a date before 2094, which the register assigns numbers for"
	unlistedZeros := "holds a number-shaped value that the inventory does not list"
	noAuthority := "bears text that looks like a marker, which has no authority here"
	wrongCount := "bears a marker whose count is not the number of calls on its line"
	canary, goFile := "docs/canary.md", "zz.go"
	goCall := "rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)"
	marker := markerHead + markerTail
	inCanary := func(needle string, nth int) int {
		t.Helper()
		at := -1
		for range nth + 1 {
			at = strings.Index(p.canary[at+1:], needle) + at + 1
		}
		return at
	}
	inGoFile := func(needle string, nth int) int {
		t.Helper()
		at := -1
		for range nth + 1 {
			at = strings.Index(p.goFile[at+1:], needle) + at + 1
		}
		return at
	}
	passed := "a birth date that has passed, which the register assigns numbers for"
	expected := []string{
		"inventory row 1: is a valid number for " + passed,
		"inventory row 1: is for a date that has passed or an unknown year, and is not kept raw: marked invalid, with a sequence the register never assigns",
		"derived row 1: holds a valid number for " + passed,
		"the inventory: makes no number of every kind",
		p.at(canary, p.canary, inCanary(p.zeros, 0)) + ": " + unlistedZeros,
		p.at(canary, p.canary, inCanary("Born"+"On(", 0)) + ": " + before2094,
		p.at(canary, p.canary, inCanary("cre", 0)) + ": makes a valid number for a birth date before 2094, which the register assigns numbers for",
		p.at(canary, p.canary, inCanary("Born"+"On(", 1)) + ": " + before2094,
		p.at(canary, p.canary, inCanary("Born"+"On (", 0)) + ": " + before2094,
		p.at(canary, p.canary, inCanary(marker, 0)) + ": " + noAuthority,
		p.at(canary, p.canary, inCanary(marker, 1)) + ": " + noAuthority,
		p.at("docs/link", "x"+p.zeros+"y", 1) + ": " + unlistedZeros,
		p.at("docs/go.mod", p.modLink, strings.Index(p.modLink, p.shaped)+2) + ": holds a valid number for " + passed + ", and the inventory does not list it",
		p.at("docs/"+keyMale+".md", "x "+p.zeros+" y\n", 2) + ": " + unlistedZeros,
		p.place("docs/"+p.zeros+".md") + " (name, byte 5): " + unlistedZeros,
		p.at(goFile, p.goFile, inGoFile(marker, 1)) + ": " + wrongCount,
		p.at(goFile, p.goFile, inGoFile(marker, 2)) + ": " + noAuthority,
		p.at("zz_link.go", p.goLink, strings.Index(p.goLink, "Born"+"On(")) + ": " + before2094,
		p.at("zz_link.go", p.goLink, strings.Index(p.goLink, marker)) + ": " + noAuthority,
		p.at(goFile, p.goFile, inGoFile("\""+goCall+"\"", 0)+1+len("rrn.Create(rrn.")) + ": " + before2094,
		p.at(goFile, p.goFile, inGoFile(marker, 3)) + ": " + wrongCount,
	}
	reported := make([]string, len(found))
	for i, f := range found {
		reported[i] = f.place + ": " + f.category
	}
	slices.Sort(expected)
	slices.Sort(reported)
	if !slices.Equal(expected, reported) {
		// Nothing of the findings is printed here: a place or a category can
		// carry text out of a file. The checks below say what kind of text.
		t.Error(listDifference(expected, reported))
	}

	// None of it carries text out of a file: no eleven digits in any script,
	// and none of the planted values and inputs.
	for i, f := range found {
		reported := f.place + " " + f.category
		if shapes := numberShapes(reported); len(shapes) != 0 {
			t.Errorf("finding %d holds a number-shaped value", i)
		}
		for name, secret := range map[string]string{
			"the value that is no number": p.zeros,
			"the inventory's number":      p.main.Value,
			"the inventory's birthday":    p.main.Birthday,
			"a call":                      "Born",
			"a key of the inventory":      keyMale,
			"a PHP call":                  "create(",
			"the path of the copy":        p.root,
		} {
			if strings.Contains(reported, secret) {
				t.Errorf("finding %d holds %s", i, name)
			}
		}
	}
}

// TestAMarkerHasAuthorityOnlyAsALineComment holds the ways a marker-like
// text must not excuse anything: not as a string, not in a comment between
// stars, not after other words in a line comment, not in a file that is not
// Go, and not in the text a symbolic link points to, whatever the link's
// name. There the call of its line is reported too.
func TestAMarkerHasAuthorityOnlyAsALineComment(t *testing.T) {
	marker := markerHead + markerTail
	const noAuthority = "bears text that looks like a marker, which has no authority here"
	for i, c := range []struct {
		path    string
		regular bool
		text    string
	}{
		{"a.go", true, "var s = \"" + marker + "1 call: x\"\n"},
		{"a.go", true, "/* " + marker + "1 call: x */\n"},
		{"a.go", true, "// do this " + marker + "1 call: x\n"},
		{"a.txt", true, "x " + marker + "1 call: x\n"},
		{"a.go", false, "x " + marker + "1 call: x\n"},
	} {
		found := callFindings(c.text, c.path, c.regular, firstSafeYear)
		if len(found) != 1 || !slices.Contains(slices.Collect(maps.Values(found)), noAuthority) {
			t.Errorf("case %d: %d findings, where one of a fixed category was looked for", i, len(found))
		}
	}
	// The text of a symbolic link named as Go code is no Go code: its marker
	// has no authority, and the call of its line is reported as a guide's.
	goCall := "rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)"
	text := "var _ = " + goCall + " " + marker + "1 call: planted, a link is no Go code\n"
	want := []string{noAuthority, "is a birthday built from a date before 2094, which the register assigns numbers for"}
	slices.Sort(want)
	got := slices.Collect(maps.Values(callFindings(text, "zz_link.go", false, 2094)))
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("for the text of a link named as Go code: the scan reports %d findings, and wants the call and the marker", len(got))
	}
	// The same line in a regular Go file is excused.
	if found := callFindings(text, "zz.go", true, 2094); len(found) != 0 {
		t.Errorf("for a regular Go file: the scan reports %d findings, and wants none", len(found))
	}
}

// TestTheScanReadsAStringToItsEnd holds that a string literal is a string as
// Go's scanner reads it. A raw string's text loses its carriage returns in
// the scanner, so its end is read from the source, after the closing
// backtick. A call in the last line of such a string is not Go code, so a
// marker after the string excuses nothing, and the scan says so for the call
// and for the marker's count. An interpreted string that is not terminated
// ends at its line, as the scanner ends it: what follows on the next line is
// code again, and a marker there has authority.
func TestTheScanReadsAStringToItsEnd(t *testing.T) {
	marker := markerHead + markerTail
	goCall := "rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)"
	want := []string{
		"bears a marker whose count is not the number of calls on its line",
		"is a birthday built from a date before 2094, which the register assigns numbers for",
	}
	slices.Sort(want)
	for name, ending := range map[string]string{"LF": "\n", "CRLF": "\r\n"} {
		text := "var s = `" + strings.Repeat("nothing to see here"+ending, 120) + goCall + "` " + marker + "1 call: planted, the line holds none\n"
		found := callFindings(text, "zz.go", true, 2094)
		got := []string{}
		for _, category := range found {
			got = append(got, category)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("with lines that end in %s: the scan reports %d findings, and wants the call and the marker's count", name, len(got))
		}
	}
	// The string of the first line is not terminated. The call of the second
	// line is in code, and the marker of that line excuses it: no finding.
	text := "var s = \"not terminated\nvar _ = " + goCall + " " + marker + "1 call: planted, the line holds one\n"
	if got := callFindings(text, "zz.go", true, 2094); len(got) != 0 {
		t.Errorf("after an interpreted string that is not terminated: the scan reports %d findings, and wants none", len(got))
	}
}
