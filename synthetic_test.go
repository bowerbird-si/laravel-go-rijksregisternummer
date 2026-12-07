package rrn_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
//   - every other number-shaped value is one the register never assigns, for
//     one of four reasons: a wrong check digit, a sequence of 000 or 999, a
//     month outside the four bands, or a date that does not exist with a day
//     of 1 to 31. A day of 0 or above 31 is no reason: the register issues
//     such numbers to a person whose birth date is unknown.
//   - every number-shaped value in the repository is in the inventory,
//     testdata/conformance/synthetic.json: a number PHP's create made of
//     made-up inputs, or a value derived from one.
//   - no file builds a birthday from a date before 2090, or from an unknown
//     year, outside the exceptions below, each with its reason.
//
// A top sequence number such as 997 is not a guarantee: the register documents
// days on which it ran out of sequence numbers, and its list changes.
//
// TestNoRealPersonsNumber keeps it so, and reads nothing through the package's
// own parser, so a bug in it cannot hide a number:
//
//  1. The inventory obeys the rule. Each number is the one PHP's create makes
//     of its inputs. Each derived value is the one its named rule makes of its
//     number, or of the input of one named case.
//  2. Every number-shaped value in every tracked file, in every file name and
//     in the text of every symbolic link is in the inventory. A value inside
//     a longer run of digits passes also when the register never assigns it.
//  3. No tracked file builds a birthday the port makes a number of, from a
//     date before 2090 or from an unknown year. A line that holds such a call
//     and makes no number says so at its end, in a comment that starts with
//     "// privacy-scan: makes no number", gives the number of calls it
//     excuses and the reason. A marker that excuses another number of calls
//     than its line holds fails the scan. In a test file every call counts.
//     In any other file, a guide or the README, a Go call counts when all its
//     arguments are literals, and PHP's create counts with a date literal:
//     what it flags there is the number PHP would make.
//
// A number-shaped value is 11 digits in a row; the yy.mm.dd-nnn.cc form, with
// any characters between the groups; a valid number that starts inside a
// longer run of digits; or, inside a longer run, any 11 digits whose check
// digits are what the format computes. The digits may be a decimal digit of
// any script, behind the escapes of Go and JSON source (\uXXXX, \UXXXXXXXX,
// \xXX and octal), or percent-encoded. A commit id or a checksum, 40 or 64
// hexadecimal characters with a letter in them, is left alone, and so is the
// timestamp of a pseudo-version in go.mod and go.sum, which Go writes.
//
// The scan is a backstop, not a proof. It does not find a number that is split
// across lines, built at run time from parts, written in hexadecimal, or
// encoded in a way it does not decode; and it reads calls with expressions,
// not with Go's syntax. What it reports is a place and a category, and neither
// can carry text out of a file: not a path that holds a number, a key of the
// inventory, a call, or an error's message.

// firstSafeYear and lastSafeYear are the birth years of a valid made-up
// number. Nobody is born in them yet. Review before the first one.
const firstSafeYear, lastSafeYear = 2090, 2099

const (
	inventoryFile   = "testdata/conformance/synthetic.json"
	createCasesFile = "testdata/conformance/create.json"
)

// A line of a tracked file that holds a call the third rule forbids, and makes
// no number anybody could hold, says so at its end: a comment that starts with
// "// privacy-scan: makes no number", then gives the number of calls it
// excuses and the reason. The count keeps a call added later to the same
// line from being excused with the first. The marker is put together here, so
// that this file does not carry a whole one on a line of its own. A marker
// that excuses another number of calls than its line holds fails the scan.
const (
	markerHead = "// privacy-"
	markerTail = "scan: makes no number, "
)

var noNumberMarker = regexp.MustCompile(regexp.QuoteMeta(markerHead+markerTail) + `([0-9]+) calls?: \S.*`)

// A finding is what the scan reports. Its place and its category are made of
// ordinals, offsets and fixed words, so neither can carry text out of a file.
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
	for _, f := range scanRepository(t, ".", firstSafeYear) {
		t.Errorf("%s: %s", f.place, f.category)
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
		// A file is named by its path, unless its name holds a number-shaped
		// value the inventory does not list: the name may be the number.
		ordinal := fmt.Sprintf("tracked file %d of the alphabetical list", i+1)
		place := path
		if inName := unlisted(path, registered, firstSafe); len(inName) > 0 {
			place = ordinal
			for offset, category := range inName {
				add(fmt.Sprintf("%s (name, byte %d)", place, offset), category)
			}
		}
		text, kind := readTracked(t, filepath.Join(root, path), place)
		switch kind {
		case trackedMissing:
			add(place, "is tracked and is missing on disk")
			continue
		case trackedOther:
			add(place, "is neither a regular file nor a symbolic link, so the scan cannot read it")
			continue
		}
		if name := filepath.Base(path); name == "go.sum" || name == "go.mod" {
			text = withoutTimestamps(text)
		}
		seen += len(numberShapes(text))
		for offset, category := range unlisted(text, registered, firstSafe) {
			line, column := lineColumn(text, offset)
			add(fmt.Sprintf("%s:%d:%d", place, line, column), category)
		}
		// Each marker gives the number of calls it excuses on its line, and
		// the line must hold that many.
		type markerUse struct{ excuses, used int }
		markers := map[int]markerUse{}
		for _, m := range noNumberMarker.FindAllStringSubmatchIndex(text, -1) {
			markers[m[0]] = markerUse{excuses: atoi(text[m[2]:m[3]])}
		}
		for offset, problem := range birthdayProblems(text, strings.HasSuffix(path, "_test.go"), firstSafe) {
			if marker := markerOnTheLine(text, offset); marker >= 0 {
				use := markers[marker]
				use.used++
				markers[marker] = use
				continue
			}
			line, column := lineColumn(text, offset)
			add(fmt.Sprintf("%s:%d:%d", place, line, column), problem.category)
		}
		for marker, use := range markers {
			if use.used != use.excuses {
				line, column := lineColumn(text, marker)
				add(fmt.Sprintf("%s:%d:%d", place, line, column), fmt.Sprintf("bears a marker that excuses %d calls, and its line holds %d", use.excuses, use.used))
			}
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
		if !known {
			add(row, "has no rule here: add it next to the one in the fixtures' generator")
			continue
		}
		if rule.how != d.How {
			add(row, "is described otherwise in the inventory than by its rule here")
		}
		if id, ofCase := strings.CutPrefix(d.Of, "the input of case "); ofCase {
			// What PHP's create makes of a case's input, which is no listed
			// number.
			in, ok := cases[id]
			if !ok || rule.make != nil {
				add(row, "is said to come from the input of a case that does not exist, or by a rule that is not PHP's create")
			} else if phpCreate(in.Birthday, in.Sequence, kindOf(in)) != text {
				add(row, "is not what PHP's create makes of the input of its case")
			}
		} else if base, ok := inv.Numbers[d.Of]; !ok || rule.make == nil {
			add(row, "comes from a name that is neither a number of the inventory nor the input of a case")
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
	// make gives what the rule makes of the number it names. It is nil for the
	// one value that comes from the input of a case instead.
	make func(origin string) string
}

func group(origin string, from, to int) string { return origin[from:to] }

var derivations = map[string]derivation{
	"a_human":  {"human format yy.mm.dd-nnn.cc", func(o string) string { return human(o) }},
	"a_spaces": {"groups joined by spaces", func(o string) string { return spaced(o) }},
	"a_dots_space_dash": {"groups joined by dots, a space and a dash", func(o string) string {
		return group(o, 0, 2) + "." + group(o, 2, 4) + "." + group(o, 4, 6) + " - " + group(o, 6, 9) + "." + group(o, 9, 11)
	}},
	"a_leading_space":  {"leading space", func(o string) string { return " " + o }},
	"a_trailing_space": {"trailing space", func(o string) string { return o + " " }},
	"a_slash":          {"slash after the fourth digit", func(o string) string { return group(o, 0, 4) + "/" + group(o, 4, 11) }},
	"a_tab":            {"trailing tab", func(o string) string { return o + "\t" }},
	"a_letters":        {"prefix abc", func(o string) string { return "abc" + o }},
	"a_arabic_indic":   {"each digit replaced by an Arabic-Indic digit", func(o string) string { return inScript(0x0660, o) }},
	"a_mixed_nondigits": {"a newline, a backspace and a non-ASCII letter inserted", func(o string) string {
		return group(o, 0, 3) + "\n" + group(o, 3, 7) + "\b" + group(o, 7, 9) + "é" + group(o, 9, 11)
	}},
	"a_ten_digits":       {"last digit dropped", func(o string) string { return group(o, 0, 10) }},
	"a_twelve_digits":    {"a 7 appended", func(o string) string { return o + "7" }},
	"a_trailing_newline": {"trailing LF", func(o string) string { return o + "\n" }},
	"a_trailing_crlf":    {"trailing CRLF", func(o string) string { return o + "\r\n" }},
	"a_leading_newline":  {"leading LF", func(o string) string { return "\n" + o }},
	"a_wrong_check":      {"last check digit plus one, modulo ten", func(o string) string { return group(o, 0, 10) + string('0'+(o[10]-'0'+1)%10) }},
	// What PHP's create makes of the input of case create-sequence-1000, which
	// is no listed number: a sequence of four digits.
	"case-create-sequence-1000": {"PHP create() output for a made-up case input", nil},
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

// numberShapes gives every number-shaped value of text. In a run of digits
// with separators between them: 11 digits in a row, always; the
// yy.mm.dd-nnn.cc form, with one or more separators after the second, fourth,
// sixth and ninth digit and none elsewhere; a valid number anywhere; and
// inside a longer run of adjacent digits, any 11 digits whose check digits
// are what the format computes, since the register issues numbers whose date
// the format rejects. A commit id or a checksum, 40 or 64 hexadecimal
// characters with a letter in them, is left alone; any other hexadecimal
// token is read as digits.
func numberShapes(text string) map[int]numberShape {
	read := []byte(digitsAsRead(text))
	for _, run := range hexRun.FindAllStringIndex(string(read), -1) {
		token := string(read[run[0]:run[1]])
		if (len(token) == 40 || len(token) == 64) && strings.ContainsAny(token, "abcdefABCDEF") {
			for j := run[0]; j < run[1]; j++ {
				read[j] = 'g'
			}
		}
	}
	shapes := map[int]numberShape{}
	for start := 0; start < len(read); {
		if !isDigit(read[start]) {
			start++
			continue
		}
		var digits []byte
		var offsets []int
		end := start
		for ; end < len(read) && (isDigit(read[end]) || isSeparator(read[end])); end++ {
			if isDigit(read[end]) {
				digits = append(digits, read[end])
				offsets = append(offsets, end)
			}
		}
		n := len(digits)
		for k := 0; k+11 <= n; k++ {
			window := string(digits[k : k+11])
			inARow := offsets[k+10]-offsets[k] == 10 && (k == 0 || offsets[k]-offsets[k-1] > 1) && (k+11 == n || offsets[k+11]-offsets[k+10] > 1)
			form := grouped(offsets, k)
			switch {
			case inARow:
				shapes[offsets[k]] = numberShape{digits: window}
			case form, formed(window), n == 11 && formatError(window) == nil:
				shapes[offsets[k]] = numberShape{digits: window, longer: n > 11}
			}
		}
		start = end
	}
	return shapes
}

func isSeparator(b byte) bool {
	switch b {
	case '.', '-', ' ', '/', ':', '|', '_', ',', 0:
		return true
	}
	// The bytes of a character of another script that is not a digit.
	return b >= utf8.RuneSelf
}

// grouped reports whether the eleven digits that start at the k-th of
// offsets have a separator after the second, the fourth, the sixth and the
// ninth digit, and nowhere else between them: the yy.mm.dd-nnn.cc form.
func grouped(offsets []int, k int) bool {
	for i := 0; i < 10; i++ {
		gap := offsets[k+i+1] - offsets[k+i] - 1
		switch i {
		case 1, 3, 5, 8:
			if gap == 0 {
				return false
			}
		default:
			if gap != 0 {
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
	return check == 97-base%97 || check == 97-int((uint32(base)+2_000_000_000)%97)
}

// unassignable is the owner's rule for 11 digits: a valid number is one the
// register does not assign when it is for a year from firstSafe on; an invalid
// one is relied on for a wrong check digit, a month outside the four bands, a
// sequence outside 001 to 998, or a date that does not exist with a day of 1
// to 31. A day of 0 or above 31 is not relied on: the register itself uses
// such day codes for a person whose birth date is unknown.
func unassignable(d string, firstSafe int) bool {
	switch formatError(d) {
	case nil:
		yy, mm := atoi(d[0:2]), atoi(d[2:4])
		if band(mm) == 0 && yy == 0 {
			return false
		}
		return century(yy, bornLater(d)) >= firstSafe
	case rrn.ErrInvalidChecksum, rrn.ErrInvalidMonth, rrn.ErrSequenceOutOfRange:
		return true
	case rrn.ErrInvalidDate:
		day := atoi(d[4:6])
		return day >= 1 && day <= 31
	}
	return false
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
	return "a number-shaped value with a day of 0 or above 31, which the register issues"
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

// pseudoVersionTimestamp is the fourteen digits Go writes in the
// pseudo-version of a module: the time of the commit, to the second.
var pseudoVersionTimestamp = regexp.MustCompile(`-(20[0-9]{12})-[0-9a-f]{12}`)

// withoutTimestamps replaces the timestamp of every pseudo-version with
// something that is not a digit. Go generates it in go.mod and go.sum.
func withoutTimestamps(text string) string {
	return pseudoVersionTimestamp.ReplaceAllString(text, "-"+strings.Repeat("x", 14)+"-xxxxxxxxxxxx")
}

// digitsAsRead is text with every digit where the scan can read it: a decimal
// digit of any script (Unicode category Nd), and a digit behind a Go or JSON
// escape (\uXXXX, \UXXXXXXXX, \xXX and the three-digit octal form) or a
// percent-encoding, becomes an ASCII digit at the byte where it started. An
// escaped separator becomes that separator. The other bytes of an escape
// become 0, which joins digits like a separator does. The length does not
// change, so offsets hold.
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
		// The escape is its sign and its digits, and for \u, \U and \x a kind
		// letter before them.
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
			out[j] = 0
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

var (
	// In a test file, every call that builds a birthday counts, whatever its
	// other arguments are.
	testBorn        = regexp.MustCompile(`\bBorn(On|InYear)\(\s*([0-9]+)\s*,\s*([^()]*?)\s*\)`)
	testBornUnknown = regexp.MustCompile(`\bBornUnknown\(\s*([^()]*?)\s*\)`)
	// In any other file, a Go call counts when every argument is a literal:
	// an example that makes a number. Prose that names the functions, with a
	// parameter in the place of an argument, is not one.
	docBornOn      = regexp.MustCompile(`\bBornOn\(\s*([0-9]+)\s*,\s*([\w.]+)\s*,\s*([0-9]+)\s*\)`)
	docBornInYear  = regexp.MustCompile(`\bBornInYear\(\s*([0-9]+)\s*,\s*([0-9]+)\s*\)`)
	docBornUnknown = regexp.MustCompile(`\bBornUnknown\(\s*[0-9]+\s*\)`)
	// PHP's create, with a date literal and, when written, a sequence.
	phpCreateCall = regexp.MustCompile(`\bcreate\(\s*['"]([0-9]{4})-([0-9]{2})-([0-9]{2})['"]\s*(?:,\s*(-?[0-9]+))?`)
)

type birthdayProblem struct {
	// call is the call as written, for the tests of the scan. It is never
	// reported.
	call     string
	category string
}

// birthdayProblems gives where source builds a birthday the port makes a
// number of, from a date before firstSafe or from an unknown year, with the
// call and the category. An argument that is not a literal is assumed to be
// one the port accepts. A year outside 1900 to 2099, a month outside the
// calendar and a date that does not exist are refused by the port, so they
// make no number.
//
// In a test file every call counts. In any other file, a Go call counts when
// all its arguments are literals, and PHP's create counts with a date
// literal: what it flags there is the number PHP would make.
func birthdayProblems(source string, testFile bool, firstSafe int) map[int]birthdayProblem {
	found := map[int]birthdayProblem{}
	before := fmt.Sprintf("is a birthday built from a date before %d, which the register assigns numbers for", firstSafe)
	unknown := "is a birthday built from an unknown year: those series are in use"

	literal := func(text string) int {
		text = strings.TrimSpace(text)
		if text == "" {
			return -1
		}
		for i := range len(text) {
			if !isDigit(text[i]) {
				return -1
			}
		}
		return atoi(text)
	}
	monthOf := func(token string) int {
		token = strings.TrimPrefix(strings.TrimSpace(token), "time.")
		if n := literal(token); n >= 0 {
			return n
		}
		for m := 1; m <= 12; m++ {
			if time.Month(m).String() == token {
				return m
			}
		}
		return -1
	}
	// makesANumber says whether the port makes a number of this birthday. An
	// argument written as -1 is not a literal, and is assumed to be accepted.
	makesANumber := func(kind string, year, month, day int) bool {
		switch {
		case year == 0:
			return kind == "InYear"
		case year < 1900 || year > 2099:
			return false
		case kind == "InYear":
			return day < 0 || day >= 0 && day <= 99
		case month < 0, day < 0:
			return true
		case month < 1 || month > 12:
			return false
		}
		return realDate(year, month, day)
	}
	born := func(where []int, kind, yearText, monthAndDay string) {
		month, day := -1, -1
		if kind == "On" {
			if parts := strings.Split(monthAndDay, ","); len(parts) == 2 {
				month, day = monthOf(parts[0]), literal(parts[1])
			}
		} else {
			day = literal(monthAndDay)
		}
		year, _ := strconv.Atoi(yearText)
		if (year == 0 || year < firstSafe) && makesANumber(kind, year, month, day) {
			category := before
			if year == 0 {
				category = unknown
			}
			found[where[0]] = birthdayProblem{source[where[0]:where[1]], category}
		}
	}
	if testFile {
		for _, where := range testBorn.FindAllStringSubmatchIndex(source, -1) {
			born(where, source[where[2]:where[3]], source[where[4]:where[5]], source[where[6]:where[7]])
		}
		for _, where := range testBornUnknown.FindAllStringSubmatchIndex(source, -1) {
			found[where[0]] = birthdayProblem{source[where[0]:where[1]], unknown}
		}
	} else {
		for _, where := range docBornOn.FindAllStringSubmatchIndex(source, -1) {
			born(where, "On", source[where[2]:where[3]], source[where[4]:where[5]]+","+source[where[6]:where[7]])
		}
		for _, where := range docBornInYear.FindAllStringSubmatchIndex(source, -1) {
			born(where, "InYear", source[where[2]:where[3]], source[where[4]:where[5]])
		}
		for _, where := range docBornUnknown.FindAllStringSubmatchIndex(source, -1) {
			found[where[0]] = birthdayProblem{source[where[0]:where[1]], unknown}
		}
	}
	for _, where := range phpCreateCall.FindAllStringSubmatchIndex(source, -1) {
		year, _ := strconv.Atoi(source[where[2]:where[3]])
		month, _ := strconv.Atoi(source[where[4]:where[5]])
		day, _ := strconv.Atoi(source[where[6]:where[7]])
		// Without a written sequence, take the lowest one the register
		// assigns: the call is a complete recipe for a number.
		sequence := 1
		if where[8] >= 0 {
			sequence, _ = strconv.Atoi(source[where[8]:where[9]])
		}
		birthday := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		for _, kind := range []int{1, 2, 4, 5} {
			made := phpCreate(birthday, sequence, kind)
			if len(made) < 11 || literal(made[:11]) < 0 {
				continue
			}
			if digits := made[:11]; !unassignable(digits, firstSafe) {
				found[where[0]] = birthdayProblem{source[where[0]:where[1]], "makes " + assignable(digits)}
				break
			}
		}
	}
	return found
}

// markerOnTheLine gives the offset of the marker on the line that holds
// offset, or -1.
func markerOnTheLine(text string, offset int) int {
	from := strings.LastIndex(text[:offset], "\n") + 1
	to := strings.IndexByte(text[offset:], '\n')
	if to < 0 {
		to = len(text)
	} else {
		to += offset
	}
	if at := noNumberMarker.FindStringIndex(text[from:to]); at != nil {
		return from + at[0]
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

// lineColumn gives the 1-based line and column of a byte offset.
func lineColumn(text string, offset int) (int, int) {
	before := text[:offset]
	return 1 + strings.Count(before, "\n"), offset - strings.LastIndex(before, "\n")
}

// The scan is a gate, so its own reading is checked, with numbers that exist
// nowhere but at run time and in memory: the inventory's, and ones made of
// them for a later first safe year. No number for a date that has passed is
// made, not even here: what the scan reports for one is seen with firstSafe
// set after the year of an inventory number.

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
	groups := []string{digits[:2], digits[2:4], digits[4:6], digits[6:9], digits[9:]}
	joined := func(sep string) string { return strings.Join(groups, sep) }
	var mixed strings.Builder
	for i, r := range digits {
		switch i % 3 {
		case 0:
			mixed.WriteRune(r)
		case 1:
			mixed.WriteRune(0x0660 + (r - '0'))
		default:
			mixed.WriteRune(0x0966 + (r - '0'))
		}
	}
	first := digits[0]
	spellings := map[string]string{
		"11 digits in a row":   digits,
		"dots and a dash":      human(digits),
		"spaces":               spaced(digits),
		"colons":               joined(":"),
		"underscores":          joined("_"),
		"commas":               joined(","),
		"bars":                 joined("|"),
		"a slash after four":   digits[:4] + "/" + digits[4:],
		"Eastern Arabic-Indic": inScript(0x06f0, digits),
		"Devanagari":           inScript(0x0966, digits),
		"fullwidth":            inScript(0xff10, digits),
		"mathematical bold":    inScript(0x1d7ce, digits),
		"double-struck, a set that touches the one before it": inScript(0x1d7d8, digits),
		"three scripts mixed":             mixed.String(),
		"octal escapes":                   `\` + fmt.Sprintf("%03o", first) + digits[1:],
		"an escaped separator":            digits[:4] + `\x2d` + digits[4:],
		"a JSON escape":                   `\u` + fmt.Sprintf("%04x", first) + digits[1:],
		"a long JSON escape":              `\U` + fmt.Sprintf("%08x", first) + digits[1:],
		"a hex escape":                    `\x` + fmt.Sprintf("%02x", first) + digits[1:],
		"percent-encoded":                 `%` + fmt.Sprintf("%02X", first) + digits[1:],
		"another script behind an escape": `\u` + fmt.Sprintf("%04x", 0x0660+rune(first-'0')) + digits[1:],
	}
	for name, text := range spellings {
		shapes := numberShapes("n = " + text + ";")
		if s, ok := shapes[4]; len(shapes) != 1 || !ok || s.digits != digits {
			t.Errorf("the scan does not read the number written as %s (%d values found)", name, len(shapes))
		}
	}
	// Inside a longer run of digits, the number is found where it starts.
	if s, ok := numberShapes("n = 0032" + digits + ";")[8]; !ok || s.digits != digits {
		t.Error("the scan does not read the number inside a longer run of digits")
	}
	for name, text := range map[string]string{
		"not the grouped form, and not valid": "2026-12-07-123",
		"a date and a time":                   "2026-12-07T14:23:53Z",
		"a version":                           "v1.2.3",
		"ten digits":                          strings.Repeat("0", 10),
		"a commit id":                         "abc" + digits + strings.Repeat("d", 26),
		"a checksum":                          strings.Repeat("a", 27) + digits + strings.Repeat("e", 26),
		"a longer run with no number in it":   strings.Repeat("7", 12),
	} {
		if got := len(numberShapes(text)); got != 0 {
			t.Errorf("the scan reads %s as %d values", name, got)
		}
	}
	// Any other hexadecimal token is read as digits.
	if got := len(numberShapes("abc" + digits + "zz")); got != 1 {
		t.Errorf("a hexadecimal token that is no commit id: %d values, want 1", got)
	}
	// Inside a longer run, a number the format rejects for its day is found
	// when its check digits are what the format computes: the register issues
	// such numbers. It is made here, for the inventory's own year, and never
	// written down.
	dayCode := phpCreate("2093-09-37", pick(t, keyMale).Sequence, pick(t, keyMale).Type)
	if s, ok := numberShapes("7" + dayCode + "3")[1]; !ok || s.digits != dayCode || !s.longer {
		t.Error("the scan does not find a number the format rejects for its day inside a longer run")
	}
}

func TestTheScanDecidesLikeTheOwner(t *testing.T) {
	n := pick(t, keyMale)
	made := func(birthday string, sequence int) string { return phpCreate(birthday, sequence, n.Type) }
	cases := []struct {
		name         string
		digits       string
		unassignable bool
	}{
		{"the inventory's number, for 2093", n.Value, true},
		{"a wrong check digit", n.Value[:10] + string('0'+(n.Value[10]-'0'+1)%10), true},
		{"a sequence of 999", made(n.Birthday, 999), true},
		{"a sequence of 0", made(n.Birthday, 0), true},
		{"a month of 13", made("2093-13-17", n.Sequence), true},
		{"30 February", made("2093-02-30", n.Sequence), true},
		{"29 February of a common year", made("2093-02-29", n.Sequence), true},
		{"a day of 0, which the register issues", made("2093-09-00", n.Sequence), false},
		{"a day of 37, which the register issues", made("2093-09-37", n.Sequence), false},
	}
	for _, c := range cases {
		if got := unassignable(c.digits, firstSafeYear); got != c.unassignable {
			t.Errorf("the scan says %s is unassignable: %v, want %v", c.name, got, c.unassignable)
		}
	}
	// The same number is one the register could assign when the first safe
	// year is later: that is how the scan is tested without making a number
	// for a passed date.
	if unassignable(n.Value, 2094) {
		t.Error("a number for 2093 is unassignable from 2094 on")
	}

	none := map[string]bool{}
	zeros := strings.Repeat("0", 11)
	for _, c := range []struct{ text, category string }{
		{"x " + zeros + " y", "holds a number-shaped value that the inventory does not list"},
		{"x " + made("2093-09-37", n.Sequence) + " y", "holds a number-shaped value with a day of 0 or above 31, which the register issues, and the inventory does not list it"},
		{"x " + n.Value + " y", "holds a valid number for a year from 2090 on that the inventory does not list"},
		{"x " + n.Value + " y", "holds a valid number for a year from 2090 on that the inventory does not list"},
	} {
		if got := unlisted(c.text, none, firstSafeYear); len(got) != 1 || got[2] != c.category {
			t.Errorf("the scan reports %v, want one value at byte 2: %s", got, c.category)
		}
	}
	// Inside a longer run, a value the register never assigns needs no entry.
	for _, digits := range []string{zeros, made(n.Birthday, 999), n.Value[:10] + "0"} {
		if got := unlisted("7"+digits+"3", none, firstSafeYear); len(got) != 0 {
			t.Errorf("the scan reports %v inside a longer run, and wants nothing", got)
		}
	}
	// Inside a longer run, one it may issue does.
	if got := unlisted("7"+made("2093-09-37", n.Sequence)+"3", none, firstSafeYear); len(got) != 1 {
		t.Errorf("the scan reports %v for a day code inside a longer run, and wants one value", got)
	}
	// Listed values pass, and the scan reads what it is given.
	listed := map[string]bool{n.Value: true}
	if got := unlisted("a "+human(n.Value)+" b", listed, firstSafeYear); len(got) != 0 {
		t.Errorf("the scan reports a listed number: %v", got)
	}
	// The timestamp of a pseudo-version is not a number.
	goSum := "example.com/x v0.1.2-20261204000000-abcdefabcdef1234 h1:abcdefghijklmnopqrstuvwxyz0123456789ABCD=\n"
	if got := unlisted(withoutTimestamps(goSum), none, firstSafeYear); len(got) != 0 {
		t.Errorf("the scan reports %v in go.sum", got)
	}
}

func TestTheScanSeesTheCallsThatMakeANumber(t *testing.T) {
	quiet := linesOf(t, "testdata/scan/quiet.md")
	day := pick(t, keyMale).Value[4:6]

	// In the repository, at the real year, nothing in the quiet file builds a
	// number anybody could hold, in a guide or in a test.
	for _, testFile := range []bool{false, true} {
		source := strings.Join(quiet, "\n")
		if testFile {
			source = quiet[2] // the one line with a complete call
		}
		if got := birthdayProblems(source, testFile, firstSafeYear); len(got) != 0 {
			t.Errorf("the scan flags %d calls in the quiet file (test file: %v)", len(got), testFile)
		}
	}

	// One first safe year later, the inventory's own inputs count: a Go call
	// and a PHP call for the inventory's number are reported.
	phpCall := "cre" + "ate('2093-09-17', " + strconv.Itoa(pick(t, keyMale).Sequence) + ")"
	source := quiet[2] + "\n" + phpCall
	found := birthdayProblems(source, false, 2094)
	at := strings.Index(source, "Born"+"On(")
	if len(found) != 2 || found[at].category != "is a birthday built from a date before 2094, which the register assigns numbers for" {
		t.Fatalf("the scan reports %d calls a year later, want 2", len(found))
	}
	if found[at].call != "Born"+"On(2093, time.September, 17)" || found[len(quiet[2])+1].call != "create('2093-09-17', 3" {
		t.Error("the scan does not name the calls as they are written")
	}
	for _, call := range []string{
		"rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)",
		"rrn.Create(rrn.Born" + "InYear(2093, 99), 3, rrn.KindRijksregisternummer)",
	} {
		if got := birthdayProblems(call, false, 2094); len(got) != 1 {
			t.Errorf("a Go call with literal arguments, a year later: %d calls reported, want 1", len(got))
		}
	}
	// In a test file, a call with variables counts too.
	for _, c := range []struct {
		call string
		want int
	}{
		{"rrn.Born" + "On(2093, m, d)", 1},
		{"rrn.Born" + "On(" + "2093" + ", m, d)", 1},
		{"rrn.Born" + "On(2093, time.September, 17)", 1},
		{"rrn.Born" + "InYear(2093, day)", 1},
		{"rrn.Born" + "On(2100, m, d)", 0},              // the port refuses the year
		{"rrn.Born" + "On(2093, time.February, 30)", 0}, // and a date that does not exist
		{"rrn.Born" + "InYear(2093, 100)", 0},           // and day digits above 99
		{"rrn.Born" + "On(2093, 13, 17)", 0},            // and a month outside the calendar
	} {
		if got := len(birthdayProblems(c.call, true, 2094)); got != c.want {
			t.Errorf("in a test file, call %d: %d reported, want %d", len(c.call), got, c.want)
		}
	}
	// Prose that names the functions is not a call: the quiet file's first two lines, in a guide.
	if got := birthdayProblems(quiet[0]+"\n"+quiet[1], false, 2094); len(got) != 0 {
		t.Errorf("the scan flags %d calls in prose", len(got))
	}

	// An unknown year is a series the register assigns, at any year. The calls
	// are put together here, so that no complete one is written down.
	unknown := "is a birthday built from an unknown year: those series are in use"
	for i, c := range []struct {
		source   string
		testFile bool
		want     string
	}{
		{"rrn.Create(rrn.Born" + "Unknown(" + day + "), 3, rrn.KindRijksregisternummer)", false, unknown},
		{"rrn.Create(rrn.Born" + "InYear(0, " + day + "), 3, rrn.KindRijksregisternummer)", false, unknown},
		{"rrn.Create(rrn.Born" + "Unknown(day), 3, rrn.KindRijksregisternummer)", true, unknown},
		{"rrn.Create(rrn.Born" + "InYear(0, day), 3, rrn.KindRijksregisternummer)", true, unknown},
		{"cre" + "ate('0000-00-" + day + "', 3)", false, "makes a valid number of the series for an unknown birth year, which the register assigns"},
		{"cre" + "ate('2093-09-37', 3)", false, "makes a number-shaped value with a day of 0 or above 31, which the register issues"},
	} {
		got := birthdayProblems(c.source, c.testFile, firstSafeYear)
		category := ""
		for _, problem := range got {
			category = problem.category
		}
		if len(got) != 1 || category != c.want {
			t.Errorf("the scan reports %d calls of category %q for case %d (test file: %v), want one", len(got), category, i, c.testFile)
		}
	}
}

func linesOf(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s cannot be read: %s", path, errKind(err))
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("%s has %d lines, want at least 3", path, len(lines))
	}
	return lines
}

// TestTheScanReportsAPlaceAndACategoryOnly plants cases in a copy of the
// repository and holds the whole of what the scan reports to places and
// categories: none of it holds a number, the inputs of one, a call, or the
// path of the copy. The numbers planted are a value that is no number, and
// the inventory's own: one first safe year later counts as assignable.
func TestTheScanReportsAPlaceAndACategoryOnly(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if err := exec.Command("git", append([]string{"-C", root}, args...)...).Run(); err != nil {
			t.Fatalf("git %s in the copy: %s", args[0], errKind(err))
		}
	}
	git("init", "-q")
	if err := os.CopyFS(filepath.Join(root, "testdata", "conformance"), os.DirFS("testdata/conformance")); err != nil {
		t.Fatalf("the fixtures cannot be copied: %s", errKind(err))
	}
	n := pick(t, keyMale)
	zeros := strings.Repeat("0", 11)
	plant := func(path, text string) string {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("a directory of the copy cannot be made: %s", errKind(err))
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatalf("a file of the copy cannot be written: %s", errKind(err))
		}
		return text
	}
	plant("docs/"+zeros+".md", "its name is the case\n")
	canary := plant("docs/canary.md", strings.Join([]string{
		"x " + zeros + " y",
		"rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer)",
		"cre" + "ate('2093-09-17', 3)",
		"rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer) " + markerHead + markerTail + "1 call: planted, the call makes no number here",
		"x := 1 " + markerHead + markerTail + "1 call: planted, the line holds none",
		// A marker for one call does not cover a second one on the same line.
		"rrn.Create(rrn.Born" + "On(2093, time.September, 17), 3, rrn.KindRijksregisternummer) " + markerHead + markerTail + "1 call: planted" + "; rrn.Create(rrn.Born" + "InYear(2093, 99), 3, rrn.KindRijksregisternummer)",
	}, "\n")+"\n")
	plant("go.sum", "example.com/x v0.1.2-20261204000000-abcdefabcdef1234 h1:abcdefghijklmnopqrstuvwxyz0123456789ABCD=\n")
	linkText := "x" + zeros + "y"
	if err := os.Symlink(linkText, filepath.Join(root, "docs", "link")); err != nil {
		t.Fatalf("a symbolic link of the copy cannot be made: %s", errKind(err))
	}
	git("add", "-A")

	found := scanRepository(t, root, 2094)
	byPlace := map[string]string{}
	for _, f := range found {
		byPlace[f.place] = f.category
	}
	// The place of a finding: the file, and the line and the byte of what it
	// reports.
	where := func(offset int) string {
		line, column := lineColumn(canary, offset)
		return fmt.Sprintf("docs/canary.md:%d:%d", line, column)
	}
	first := func(needle string) int { return strings.Index(canary, needle) }
	marked := first("x := 1 ") + len("x := 1 ")
	guarded := first(markerTail+"1 call: planted;") - len(markerHead)
	before := "is a birthday built from a date before 2094, which the register assigns numbers for"
	for place, want := range map[string]string{
		where(first(zeros)):          "holds a number-shaped value that the inventory does not list",
		where(first("Born" + "On(")): before,
		where(first("cre")):          "makes a valid number for a birth date that has passed, which the register assigns numbers for",
		"docs/link:1:2":              "holds a number-shaped value that the inventory does not list",
		where(marked):                "bears a marker that excuses 1 calls, and its line holds 0",
		where(guarded):               "bears a marker that excuses 1 calls, and its line holds 2",
	} {
		if got := byPlace[place]; got != want {
			t.Errorf("the scan reports %q at %s, want %q", got, place, want)
		}
	}
	// The file whose name is the case is named by its place in the list only.
	nameless := 0
	for place, category := range byPlace {
		if strings.HasSuffix(place, " (name, byte 5)") && category == "holds a number-shaped value that the inventory does not list" {
			nameless++
		}
	}
	if nameless != 1 {
		t.Errorf("%d findings name a file by its place in the list for its name, want 1", nameless)
	}
	// What else it reports is the inventory, a year later: rows that hold a
	// valid number for a year before 2094.
	rows := 0
	for place, category := range byPlace {
		switch {
		case strings.HasPrefix(place, "inventory row ") && category == "is a valid number for a birth date that has passed, which the register assigns numbers for",
			strings.HasPrefix(place, "derived row ") && category == "holds a valid number for a birth date that has passed, which the register assigns numbers for":
			rows++
		case strings.HasPrefix(place, "inventory row ") && category == "is for a date that has passed or an unknown year, and is not kept raw: marked invalid, with a sequence the register never assigns":
		case strings.HasPrefix(place, "docs/"), strings.HasPrefix(place, "tracked file "):
		default:
			t.Errorf("the scan reports %q at %q", category, place)
		}
	}
	if rows == 0 {
		t.Error("the scan reports no inventory row for a number of a year before 2094")
	}
	// None of it carries text out of a file.
	for _, f := range found {
		reported := f.place + ": " + f.category
		for _, secret := range []string{zeros, n.Value, n.Birthday, "Born", "create(", "time.", root} {
			if strings.Contains(reported, secret) {
				t.Errorf("a finding carries %d characters out of a file: %q", len(secret), f.place)
			}
		}
	}
}
