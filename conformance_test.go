package rrn_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The PHP parity fixtures are copied unchanged from bowerbird-si/laravel-rust-rijksregisternummer
// (see testdata/conformance/SOURCE). Each group file holds cases with an input and what PHP
// returned for it, in the pinned PHP 8.4 image: {"value": …}, or {"error": class, "message": …}.
// synthetic.json is the inventory of every number in them.
//
// Every case is checked twice: Go's answer must be what the oracle (oracle_test.go) says the
// format asks, exactly, and then what PHP answered. Where the two differ, the case must be
// recorded below as a divergence, and every recorded divergence must be met: a case that is
// recorded but no longer differs is a stale record, and fails.

const conformanceDir = "testdata/conformance"

type conformanceCase struct {
	ID    string          `json:"id"`
	Input json.RawMessage `json:"input"`
	Out   json.RawMessage `json:"out"`
}

func readGroup(t *testing.T, group string) []conformanceCase {
	t.Helper()
	path := filepath.Join(conformanceDir, group+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture group %q from %s (expected an object with a cases array): %v", group, path, err)
	}
	var file struct {
		Cases []conformanceCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode fixture group %q (expected an object with a cases array): %v", group, err)
	}
	seen := make(map[string]bool, len(file.Cases))
	for _, c := range file.Cases {
		if seen[c.ID] {
			t.Errorf("%s.json: duplicate case id %q", group, c.ID)
		}
		seen[c.ID] = true
	}
	if len(file.Cases) == 0 {
		t.Fatalf("%s.json has no cases", group)
	}
	return file.Cases
}

// phpResult is one outcome PHP recorded: a value, or an error with a message.
type phpResult struct {
	Value    json.RawMessage   `json:"value"`
	Error    string            `json:"error"`
	Message  string            `json:"message"`
	Warnings []json.RawMessage `json:"warnings"`
}

// hasValue reports whether PHP returned a value (null is a value).
func (r phpResult) hasValue() bool { return len(r.Value) > 0 }

func (r phpResult) threw() bool { return r.Error != "" }

// result decodes the outcome of a case whose output is the outcome itself:
// clean, format and validate.
func result(t *testing.T, c conformanceCase) phpResult {
	t.Helper()
	var out phpResult
	if err := json.Unmarshal(c.Out, &out); err != nil {
		t.Fatalf("case %q: decode out (expected an object with a value or error): %v", c.ID, err)
	}
	return out
}

// divergence is a case where Go answers differently from PHP on purpose.
// parity.toml and the README's "Differences from PHP" name the same cases.
type divergence struct {
	reason string
	// noCounterpart: Go has no call for this input at all, such as a cleaning
	// pattern. There is nothing to run, and nothing to compare.
	noCounterpart bool
}

var divergences = map[string]divergence{
	// rrn.helper.clean.custom_pattern: Clean takes a CleanMode, not a pattern.
	"clean-custom-pattern":    {reason: "Go has no pattern parameter", noCounterpart: true},
	"clean-malformed-pattern": {reason: "Go has no pattern parameter", noCounterpart: true},
	// rrn.helper.is_valid.impossible_month: PHP throws.
	"validate-impossible-month-throws": {reason: "Go returns false"},
	// rrn.helper.is_valid.trailing_newline: 11 digits exactly.
	"validate-trailing-newline":  {reason: "Go returns false"},
	"format-trailing-newline":    {reason: "Go returns the text unchanged"},
	"construct-trailing-newline": {reason: "Go rejects the text"},
	// rrn.helper.create.invalid_input and rrn.object.create.invalid_input.
	"create-invalid-date-feb-30":   {reason: "Go returns ErrInvalidDate"},
	"create-invalid-date-feb-29":   {reason: "Go returns ErrInvalidDate"},
	"create-invalid-date-april-31": {reason: "Go returns ErrInvalidDate"},
	"create-sequence-zero":         {reason: "Go returns ErrSequenceOutOfRange"},
	"create-sequence-999":          {reason: "Go returns ErrSequenceOutOfRange"},
	"create-sequence-negative":     {reason: "Go returns ErrSequenceOutOfRange"},
	"create-sequence-minus-one":    {reason: "Go returns ErrSequenceOutOfRange"},
	"create-sequence-1000":         {reason: "Go returns ErrSequenceOutOfRange"},
	"create-invalid-month-13":      {reason: "Go returns ErrInvalidDate"},
	"create-birthday-garbage":      {reason: "Go has no garbage birthday: the zero Birth is ErrInvalidDate"},
	"create-birthday-empty":        {reason: "Go has no empty birthday: the zero Birth is ErrInvalidDate"},
	// PHP reads the third and fourth character of the year: 1899 and 2199
	// give a number whose year digits are 99.
	"create-year-below-1900": {reason: "Go returns ErrYearOutOfRange"},
	"create-year-2199":       {reason: "Go returns ErrYearOutOfRange"},
	"create-type-zero":       {reason: "Go returns ErrInvalidKind"},
	"create-type-three":      {reason: "Go returns ErrInvalidKind"},
	"create-type-negative":   {reason: "Go returns ErrInvalidKind"},
	// rrn.object.construct.custom_pattern.
	"construct-custom-pattern-removes-digits": {reason: "Go has no pattern parameter", noCounterpart: true},
	"construct-malformed-pattern":             {reason: "Go has no pattern parameter", noCounterpart: true},
	// rrn.object.construct: PHP throws for an impossible month, Go returns an error.
	"construct-impossible-month": {reason: "Go returns ErrInvalidMonth"},
	// The object's getters throw for an impossible month, as isValid does. Go
	// names it in Parse's error, and has no number to call the getters on.
	"inspect-impossible-month-throws": {reason: "Go returns ErrInvalidMonth from Parse"},
}

// exercised holds the divergences a conformance test met in this run.
var exercised = map[string]bool{}

// differs records that Go answered case id differently from PHP, and fails
// unless the record says so. Go's own answer has been checked by the caller.
func differs(t *testing.T, id string) {
	t.Helper()
	d, listed := divergences[id]
	if !listed {
		t.Fatalf("case %q: Go answers differently from PHP, and the case is not recorded as a divergence", id)
	}
	if d.noCounterpart {
		t.Fatalf("case %q: the record says Go has no counterpart, but a Go call answered it", id)
	}
	exercised[id] = true
}

// noCounterpart records that Go has no call for case id, and fails unless the
// record says so.
func noCounterpart(t *testing.T, id string) {
	t.Helper()
	d, listed := divergences[id]
	if !listed || !d.noCounterpart {
		t.Fatalf("case %q: Go has no counterpart for this input, and the record does not say so", id)
	}
	exercised[id] = true
}

// conformanceGroups are the groups of the fixtures. A case id starts with its
// group's name.
var conformanceGroups = []string{"clean", "format", "validate", "construct", "inspect", "create"}

// checkDivergences fails when a case of this group is recorded as a divergence
// but the group's test did not meet it as one: Go now answers as PHP does, or
// the case is no longer in the fixtures. The record is stale. Each group
// checks its own cases at the end of its test, so the order of the tests does
// not matter. It also fails for a recorded case of no group at all, which no
// test could ever meet.
func checkDivergences(t *testing.T, group string) {
	t.Helper()
	for id := range divergences {
		known := slices.ContainsFunc(conformanceGroups, func(g string) bool { return strings.HasPrefix(id, g+"-") })
		if !known {
			t.Errorf("case %q is recorded as a divergence, but no group has such case ids: the record is stale", id)
		} else if strings.HasPrefix(id, group+"-") && !exercised[id] {
			t.Errorf("case %q is recorded as a divergence, but this group's test did not meet it as one: the record is stale", id)
		}
	}
}

// sameError reports whether err is the expected error: both nil, or err is
// the expected sentinel itself. The package gives its sentinels as they are,
// so an error that wraps one, with anything appended, is not the expected.
// The conformance tests and the fuzzer hold the package to it.
func sameError(err, expected error) bool {
	return err == expected
}

// sameNumber fails unless the Go number equals PHP's machine format.
func sameNumber(t *testing.T, id string, n rrn.Number, php phpResult) {
	t.Helper()
	var want string
	if err := json.Unmarshal(php.Value, &want); err != nil || php.Error != "" {
		t.Fatalf("case %q: expected PHP's machine format as text (decode error: %v)", id, err)
	}
	if got := n.Digits(); got != want {
		t.Fatalf("case %q: Go and PHP made different numbers", id)
	}
}

func TestConformanceClean(t *testing.T) {
	defer checkDivergences(t, "clean")
	for _, c := range readGroup(t, "clean") {
		t.Run(c.ID, func(t *testing.T) {
			var input struct {
				Value *string `json:"value"`
				Mode  string  `json:"mode"`
			}
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatalf("case %q: decode input (expected an object with a text or null value and a text mode): %v", c.ID, err)
			}
			php := result(t, c)
			text := ""
			if input.Value != nil {
				text = *input.Value
			}
			if strings.HasPrefix(input.Mode, "pattern:") {
				// Clean takes a CleanMode, not a pattern: there is no Go call.
				noCounterpart(t, c.ID)
				return
			}
			mode := rrn.Separators
			if input.Mode == "non_digits" {
				mode = rrn.NonDigits
			}
			got := rrn.Clean(text, mode)
			if got != cleanOracle(text, mode) {
				t.Fatalf("case %q: Clean does not do what it documents", c.ID)
			}
			var want string
			if err := json.Unmarshal(php.Value, &want); err != nil {
				t.Fatalf("case %q: decode PHP Clean value (expected text): %v", c.ID, err)
			}
			if got != want {
				differs(t, c.ID)
			}
		})
	}
}

func TestConformanceFormat(t *testing.T) {
	defer checkDivergences(t, "format")
	for _, c := range readGroup(t, "format") {
		t.Run(c.ID, func(t *testing.T) {
			var input *string
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatalf("case %q: decode input (expected text or null): %v", c.ID, err)
			}
			php := result(t, c)
			text := ""
			if input != nil {
				text = *input
			}
			// PHP also takes null and returns it. Go takes a string, and ""
			// gives "": Format is called for that case too.
			want := ""
			if err := json.Unmarshal(php.Value, &want); err != nil {
				t.Fatalf("case %q: decode PHP Format value (expected text or null): %v", c.ID, err)
			}
			got := rrn.Format(text)
			if got != formatOracle(text) {
				t.Fatalf("case %q: Format does not do what it documents", c.ID)
			}
			if got != want {
				differs(t, c.ID)
			}
		})
	}
}

func TestConformanceValidate(t *testing.T) {
	defer checkDivergences(t, "validate")
	for _, c := range readGroup(t, "validate") {
		t.Run(c.ID, func(t *testing.T) {
			var input string
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatalf("case %q: decode input (expected text): %v", c.ID, err)
			}
			php := result(t, c)
			expected := parseError(input, false)
			valid := rrn.ValidDigits(input)
			_, err := rrn.ParseDigits(input)
			if valid != (expected == nil) || !sameError(err, expected) {
				t.Fatalf("case %q: ValidDigits and ParseDigits do not do what they document", c.ID)
			}
			switch {
			case php.threw():
				// PHP throws for an impossible month; Go answers false.
				if expected != rrn.ErrInvalidMonth {
					t.Fatalf("case %q: PHP threw where the format's month check passes", c.ID)
				}
				differs(t, c.ID)
			case phpBool(t, c.ID, php) != valid:
				differs(t, c.ID)
			}
		})
	}
}

func phpBool(t *testing.T, id string, r phpResult) bool {
	t.Helper()
	var b *bool
	if err := json.Unmarshal(r.Value, &b); err != nil || b == nil {
		t.Fatalf("case %q: decode PHP validation value (expected a boolean): %v", id, err)
	}
	return *b
}

// textOf reads a case input that is text, or an object with a value and an
// optional cleaning pattern: PHP's constructor arguments.
func textOf(t *testing.T, c conformanceCase) (text string, pattern string) {
	t.Helper()
	raw := bytes.TrimSpace(c.Input)
	if len(raw) == 0 || (raw[0] != '"' && raw[0] != '{') {
		t.Fatalf("case %q: input must be text or an object with a text or null value", c.ID)
	}
	if raw[0] == '"' {
		var plain string
		if err := json.Unmarshal(raw, &plain); err != nil {
			t.Fatalf("case %q: decode text input: %v", c.ID, err)
		}
		return plain, ""
	}
	var input struct {
		Value   *string `json:"value"`
		Pattern string  `json:"pattern"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatalf("case %q: decode input object (expected a text or null value and optional text pattern): %v", c.ID, err)
	}
	if input.Value != nil {
		text = *input.Value
	}
	return text, input.Pattern
}

// construct is PHP's new Rijksregisternummer($v, $formattingCharacters) for the
// patterns Go has a counterpart for. It also gives the error the format asks
// for. For another pattern it calls noCounterpart and returns false.
func construct(t *testing.T, c conformanceCase) (n rrn.Number, err error, expected error, ok bool) {
	t.Helper()
	text, pattern := textOf(t, c)
	switch pattern {
	case "", `/[.\-\ ]/`:
		// PHP's default pattern: Parse.
		expected = parseError(text, true)
		n, err = rrn.Parse(text)
	case `/\D/`:
		expected = parseError(cleanOracle(text, rrn.NonDigits), false)
		n, err = rrn.ParseDigits(rrn.Clean(text, rrn.NonDigits))
	default:
		noCounterpart(t, c.ID)
		return rrn.Number{}, nil, nil, false
	}
	return n, err, expected, true
}

func TestConformanceConstruct(t *testing.T) {
	defer checkDivergences(t, "construct")
	for _, c := range readGroup(t, "construct") {
		t.Run(c.ID, func(t *testing.T) {
			php := result(t, c) // {"value": {machineFormat, humanFormat, toString}} or an error
			n, err, expected, ok := construct(t, c)
			if !ok {
				return
			}
			if !sameError(err, expected) {
				t.Fatalf("case %q: Parse does not do what it documents", c.ID)
			}
			// PHP's UnexpectedValueException for a text that is not a number is
			// Go's error: that is parity. A FallenException, or a number Go
			// rejects, is a divergence.
			if php.threw() != (err != nil) || php.Error == "SetBased\\Exception\\FallenException" {
				if php.Error == "SetBased\\Exception\\FallenException" && expected != rrn.ErrInvalidMonth {
					t.Fatalf("case %q: PHP throws FallenException where Go does not name the month", c.ID)
				}
				differs(t, c.ID)
			}
			if err != nil {
				return
			}
			sameNumber(t, c.ID, n, phpResult{Value: field(t, c.ID, php, "machineFormat")})
			var human, toString string
			if err := json.Unmarshal(field(t, c.ID, php, "humanFormat"), &human); err != nil {
				t.Fatalf("case %q: decode PHP humanFormat (expected text): %v", c.ID, err)
			}
			if err := json.Unmarshal(field(t, c.ID, php, "toString"), &toString); err != nil {
				t.Fatalf("case %q: decode PHP toString (expected text): %v", c.ID, err)
			}
			if got := n.HumanFormat(); got != human || human != toString {
				t.Fatalf("case %q: HumanFormat differs from PHP's humanFormat or __toString", c.ID)
			}
			// __toString gives the number. Go's String never does: a number is
			// personal data (rrn.object.to_string). HumanFormat has it.
			if n.String() != "xx.xx.xx-xxx.xx" {
				t.Fatalf("case %q: String is not the redacted form", c.ID)
			}
		})
	}
}

// field returns one field of a PHP value that is an object.
func field(t *testing.T, id string, r phpResult, name string) json.RawMessage {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(r.Value, &object); err != nil {
		t.Fatalf("case %q: decode PHP value (expected an object containing %s): %v", id, name, err)
	}
	return object[name]
}

// rawResults decodes a case's output into its parts by name, undecoded: the
// shape of inspect and create.
func rawResults(t *testing.T, c conformanceCase) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal(c.Out, &out); err != nil {
		t.Fatalf("case %q: decode out (expected an object of named outcomes): %v", c.ID, err)
	}
	return out
}

// outcome decodes one part of a case's output.
func outcome(t *testing.T, id, name string, raw json.RawMessage) phpResult {
	t.Helper()
	var r phpResult
	if len(raw) == 0 {
		t.Fatalf("case %q: PHP recorded no %s", id, name)
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("case %q: decode %s (expected an object with a value or error): %v", id, name, err)
	}
	return r
}

func TestConformanceInspect(t *testing.T) {
	defer checkDivergences(t, "inspect")
	for _, c := range readGroup(t, "inspect") {
		t.Run(c.ID, func(t *testing.T) {
			raw := rawResults(t, c)
			text, _ := textOf(t, c)
			expected := parseError(text, true)
			n, err := rrn.Parse(text)
			if !sameError(err, expected) {
				t.Fatalf("case %q: Parse does not do what it documents", c.ID)
			}
			valid := outcome(t, c.ID, "isValid", raw["isValid"])
			switch {
			case valid.threw():
				if expected != rrn.ErrInvalidMonth {
					t.Fatalf("case %q: PHP threw where the format's month check passes", c.ID)
				}
				differs(t, c.ID)
			case phpBool(t, c.ID, valid) != (err == nil):
				differs(t, c.ID)
			}
			if err != nil {
				// PHP's getters answer for a number isValid rejects, and throw
				// for an impossible month. Go has no such number: the error
				// above is its whole answer. The getters of an unknown birth
				// year are covered inside the package (number_internal_test.go).
				return
			}
			sameNumber(t, c.ID, n, phpResult{Value: raw["machineFormat"]})
			assertGetters(t, c.ID, n, raw)
		})
	}
}

// assertGetters compares each getter of a valid number with PHP's answer.
func assertGetters(t *testing.T, id string, n rrn.Number, raw map[string]json.RawMessage) {
	t.Helper()
	check := func(name string, got any) {
		t.Helper()
		php := outcome(t, id, name, raw[name])
		if php.threw() || !php.hasValue() {
			t.Fatalf("case %q: PHP's %s returned %s %s", id, name, php.Error, php.Value)
		}
		var want any
		if err := json.Unmarshal(php.Value, &want); err != nil {
			t.Fatalf("case %q: decode %s (expected a JSON value matching Go type %T): %v", id, name, got, err)
		}
		// JSON numbers decode as float64.
		if f, ok := want.(float64); ok {
			want = int(f)
		}
		if want != got {
			t.Fatalf("case %q: %s differs from PHP's", id, name)
		}
	}
	check("humanFormat", n.HumanFormat())

	birthday, knownBirthday := n.Birthday()
	if knownBirthday {
		check("birthday", birthday.String())
	} else {
		check("birthday", nil)
	}
	year, knownYear := n.BirthYear()
	if knownYear {
		check("birthYear", year)
	} else {
		check("birthYear", nil)
	}
	month, knownMonth := n.BirthMonth()
	if knownMonth {
		check("birthMonth", int(month))
	} else {
		check("birthMonth", nil)
	}
	day, knownDay := n.BirthDayOfMonth()
	if knownDay {
		check("birthDayOfMonth", day)
	} else {
		check("birthDayOfMonth", nil)
	}
	check("checkDigits", n.CheckDigits())
	check("gender", n.Gender().String())
	check("sequenceNumber", n.SequenceNumber())
	check("type", int(n.Kind()))
	check("isBis", n.IsBis())
	check("isKnownBirthday", n.IsKnownBirthday())
	check("isRijksregisternummer", n.IsRijksregisternummer())
	check("isSelfAssigned", n.IsSelfAssigned())
}

// birthParts reads the birthday of a create case as PHP's create() does:
// YYYY-MM-DD, with month 00 for an unknown month and year 0000 for an unknown
// year. A birthday that is not a date gives isDate false.
func birthParts(birthday string) (year, month, day int, monthUnknown, isDate bool) {
	parts := strings.Split(birthday, "-")
	if len(parts) != 3 {
		return 0, 0, 0, false, false
	}
	var ok [3]bool
	year, ok[0] = atoiOrZero(parts[0])
	month, ok[1] = atoiOrZero(parts[1])
	day, ok[2] = atoiOrZero(parts[2])
	if !(ok[0] && ok[1] && ok[2]) {
		return 0, 0, 0, false, false
	}
	return year, month, day, month == 0, true
}

// birth is the Go form of a birthday PHP's create() takes. A birthday with an
// unknown year and month has no Go form here: the register assigns those
// numbers, so this port makes none (see TestConformanceCreate).
func birth(year, month, day int, monthUnknown, isDate bool) rrn.Birth {
	switch {
	case !isDate:
		return rrn.Birth{}
	case monthUnknown && year != 0:
		return rrn.BornInYear(year, day)
	case monthUnknown:
		return rrn.Birth{}
	}
	return rrn.BornOn(year, time.Month(month), day)
}

func TestConformanceCreate(t *testing.T) {
	defer checkDivergences(t, "create")
	for _, c := range readGroup(t, "create") {
		t.Run(c.ID, func(t *testing.T) {
			var input struct {
				Birthday string `json:"birthday"`
				Sequence int    `json:"sequence"`
				Type     *int   `json:"type"` // nil for PHP's default, 1
			}
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatalf("case %q: decode input (expected an object with a text birthday, integer sequence and optional integer type): %v", c.ID, err)
			}
			raw := rawResults(t, c)
			// PHP's default type is 1.
			typeNumber := 1
			if input.Type != nil {
				typeNumber = *input.Type
			}
			year, month, day, monthUnknown, isDate := birthParts(input.Birthday)
			b := birth(year, month, day, monthUnknown, isDate)

			// Go's answer, exactly: the first check Create documents, from the
			// inputs, without the package.
			expected := createError(isDate, year, month, day, input.Sequence, typeNumber, monthUnknown)
			// No number is made for a birthday that has passed, or for an
			// unknown year: such a number may be somebody's. Go rejects these
			// inputs. If it ever accepted one, this test would stop here.
			if expected == nil && (year < 2090 || year > 2099) {
				t.Fatalf("case %q: Go would make a number for a birthday that has passed or is unknown, and this port makes no such number", c.ID)
			}
			n, err := rrn.Create(b, input.Sequence, rrn.Kind(typeNumber))
			_, errCheck := rrn.ComputeCheckDigits(b, input.Sequence, rrn.Kind(typeNumber))
			if !sameError(err, expected) || !sameError(errCheck, expected) {
				t.Fatalf("case %q: Create or ComputeCheckDigits does not do what it documents", c.ID)
			}
			if err == nil && n.Digits() != createOracle(year, month, day, input.Sequence, typeNumber, monthUnknown) {
				t.Fatalf("case %q: Create did not make the number the format makes", c.ID)
			}

			// PHP's helper: {"value": digits, "isValid": {value: bool}}, or an error.
			helper := outcome(t, c.ID, "helper", raw["helper"])
			switch {
			case helper.threw():
				// PHP throws; Go returns a typed error.
				differs(t, c.ID)
			case helper.hasValue() != (err == nil):
				// PHP makes a number of whatever it is given. Go's typed error
				// is asserted above.
				differs(t, c.ID)
			}
			if err != nil {
				return
			}
			sameNumber(t, c.ID, n, helper)

			// PHP's object, when its number is valid: the human format.
			object := outcome(t, c.ID, "object", raw["object"])
			var human string
			if err := json.Unmarshal(object.Value, &human); err != nil {
				t.Fatalf("case %q: decode PHP object value (expected text): %v", c.ID, err)
			}
			if got := n.HumanFormat(); got != human {
				t.Fatalf("case %q: HumanFormat differs from PHP's object", c.ID)
			}
			// PHP's computeCheckDigits returns two characters.
			var check string
			if err := json.Unmarshal(outcome(t, c.ID, "checkDigits", raw["checkDigits"]).Value, &check); err != nil {
				t.Fatalf("case %q: decode PHP checkDigits (expected text): %v", c.ID, err)
			}
			gotCheck, _ := rrn.ComputeCheckDigits(b, input.Sequence, rrn.Kind(typeNumber))
			if gotCheck != atoi(check) {
				t.Fatalf("case %q: ComputeCheckDigits differs from PHP's", c.ID)
			}
		})
	}
}
