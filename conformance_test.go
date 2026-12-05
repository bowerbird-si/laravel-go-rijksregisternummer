package rrn_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The PHP parity fixtures are copied unchanged from bowerbird-si/laravel-rust-rijksregisternummer
// (see testdata/conformance/SOURCE). Each group file holds cases with an input and what PHP
// returned for it, in the pinned PHP 8.4 image: {"value": …}, or {"error": class, "message": …}.
// synthetic.json is the registry of every number in them: each was made from a made-up birthday,
// sequence and type, by the rule the two ports share.

const conformanceDir = "testdata/conformance"

type conformanceCase struct {
	ID    string          `json:"id"`
	Input json.RawMessage `json:"input"`
	Out   json.RawMessage `json:"out"`
}

func readGroup(t *testing.T, group string) []conformanceCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(conformanceDir, group+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []conformanceCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode %s.json: %v", group, err)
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
		t.Fatalf("case %q: decode out: %v", c.ID, err)
	}
	return out
}

// results decodes a case's output into its outcomes by name: inspect, create
// and construct.
func results(t *testing.T, c conformanceCase) map[string]phpResult {
	t.Helper()
	var out map[string]phpResult
	if err := json.Unmarshal(c.Out, &out); err != nil {
		t.Fatalf("case %q: decode out: %v", c.ID, err)
	}
	return out
}

// divergences are the cases where Go deliberately answers differently from
// PHP, with the reason. parity.toml and the README's "Differences from PHP"
// name the same differences. A case listed here that PHP no longer answers
// differently fails the test, so the record stays true.
var divergences = map[string]string{
	// rrn.helper.clean.custom_pattern: Clean takes a CleanMode, not a pattern.
	"clean-custom-pattern":    "Go has no pattern parameter",
	"clean-malformed-pattern": "Go has no pattern parameter",
	// rrn.helper.is_valid.impossible_month: PHP throws.
	"validate-impossible-month-throws": "Go returns false",
	// rrn.helper.is_valid.trailing_newline: 11 digits exactly.
	"validate-trailing-newline":  "Go returns false",
	"format-trailing-newline":    "Go returns the text unchanged",
	"construct-trailing-newline": "Go rejects the text",
	// rrn.helper.create.invalid_input and rrn.object.create.invalid_input.
	"create-invalid-date-feb-30":       "Go returns ErrInvalidDate",
	"create-invalid-date-feb-29":       "Go returns ErrInvalidDate",
	"create-invalid-date-april-31":     "Go returns ErrInvalidDate",
	"create-sequence-zero":             "Go returns ErrSequenceOutOfRange",
	"create-sequence-999":              "Go returns ErrSequenceOutOfRange",
	"create-sequence-negative":         "Go returns ErrSequenceOutOfRange",
	"create-sequence-minus-one":        "Go returns ErrSequenceOutOfRange",
	"create-sequence-1000":             "Go returns ErrSequenceOutOfRange",
	"create-unknown-year-sequence-999": "Go returns ErrSequenceOutOfRange",
	"create-invalid-month-13":          "Go returns ErrInvalidDate",
	"create-birthday-garbage":          "Go has no garbage birthday: the zero Birth is ErrInvalidDate",
	"create-birthday-empty":            "Go has no empty birthday: the zero Birth is ErrInvalidDate",
	"create-year-1899":                 "Go returns ErrYearOutOfRange",
	"create-year-2100":                 "Go returns ErrYearOutOfRange",
	"create-type-zero":                 "Go returns ErrInvalidKind",
	"create-type-three":                "Go returns ErrInvalidKind",
	"create-type-negative":             "Go returns ErrInvalidKind",
	// rrn.object.construct.custom_pattern.
	"construct-custom-pattern-removes-digits": "Go has no pattern parameter",
	"construct-custom-pattern-arabic-indic":   "Go has no pattern parameter",
	"construct-malformed-pattern":             "Go has no pattern parameter",
	// rrn.object.construct: PHP throws for an impossible month, Go returns an error.
	"construct-impossible-month": "Go returns ErrInvalidMonth",
}

// differs records that case id is a divergence, and fails when PHP's recorded
// outcome no longer differs from Go's.
func differs(t *testing.T, id, phpAnswer, goAnswer string) {
	t.Helper()
	reason, listed := divergences[id]
	if !listed {
		t.Fatalf("case %q: Go answered %q where PHP answers %q, and the case is not recorded as a divergence",
			id, goAnswer, phpAnswer)
	}
	t.Logf("differs from PHP by design (%s): PHP %s, Go %s", reason, phpAnswer, goAnswer)
}

// sameNumber fails unless the Go number equals PHP's machine format.
func sameNumber(t *testing.T, id string, n rrn.Number, php phpResult) {
	t.Helper()
	var want string
	if err := json.Unmarshal(php.Value, &want); err != nil || php.Error != "" {
		t.Fatalf("case %q: PHP did not return a number: %s %s", id, php.Error, php.Message)
	}
	if got := n.Digits(); got != want {
		t.Fatalf("case %q: Go returned %s, PHP returned %s", id, got, want)
	}
}

func TestConformanceClean(t *testing.T) {
	for _, c := range readGroup(t, "clean") {
		t.Run(c.ID, func(t *testing.T) {
			var input struct {
				Value *string `json:"value"`
				Mode  string  `json:"mode"`
			}
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatal(err)
			}
			php := result(t, c)
			text := ""
			if input.Value != nil {
				text = *input.Value
			}

			var want string
			if err := json.Unmarshal(php.Value, &want); err != nil {
				t.Fatalf("case %q: PHP's clean returned %s", c.ID, php.Value)
			}
			if strings.HasPrefix(input.Mode, "pattern:") {
				differs(t, c.ID, "pattern "+strings.TrimPrefix(input.Mode, "pattern:"), "CleanMode")
				return
			}
			mode := rrn.Separators
			if input.Mode == "non_digits" {
				mode = rrn.NonDigits
			}
			if got := rrn.Clean(text, mode); got != want {
				t.Fatalf("case %q: Clean(%q, %s) = %q, PHP returned %q", c.ID, text, input.Mode, got, want)
			}
		})
	}
}

func TestConformanceFormat(t *testing.T) {
	for _, c := range readGroup(t, "format") {
		t.Run(c.ID, func(t *testing.T) {
			var input *string
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatal(err)
			}
			php := result(t, c)
			var want *string
			if err := json.Unmarshal(php.Value, &want); err != nil {
				t.Fatal(err)
			}
			text := ""
			if input != nil {
				text = *input
			}
			// PHP also takes null and returns it; Go takes a string, and "" is "".
			if input == nil || want == nil {
				if text != "" || want != nil && *want != "" {
					t.Fatalf("case %q: Go has no null: %q against %v", c.ID, text, want)
				}
				return
			}
			if got := rrn.Format(text); got != *want {
				differs(t, c.ID, *want, got)
			}
		})
	}
}

func TestConformanceValidate(t *testing.T) {
	for _, c := range readGroup(t, "validate") {
		t.Run(c.ID, func(t *testing.T) {
			var input string
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatal(err)
			}
			php := result(t, c)
			got := rrn.ValidDigits(input)
			if php.threw() || got != phpBool(t, php) {
				differs(t, c.ID, phpAnswer(php), strconv.FormatBool(got))
			}
			// ParseDigits says the same as ValidDigits, and names the cause
			// where PHP rejects.
			_, err := rrn.ParseDigits(input)
			switch {
			case got:
				if err != nil {
					t.Fatalf("case %q: ParseDigits: %v", c.ID, err)
				}
			case php.threw():
				// PHP throws for an impossible month; Go names it.
				if !errors.Is(err, rrn.ErrInvalidMonth) {
					t.Fatalf("case %q: ParseDigits error = %v, want ErrInvalidMonth", c.ID, err)
				}
			case err == nil:
				t.Fatalf("case %q: ParseDigits accepted what Go and PHP reject", c.ID)
			}
		})
	}
}

func phpBool(t *testing.T, r phpResult) bool {
	t.Helper()
	var b bool
	if err := json.Unmarshal(r.Value, &b); err != nil {
		t.Fatalf("PHP returned %s, not a boolean", r.Value)
	}
	return b
}

func phpAnswer(r phpResult) string {
	if r.threw() {
		return "throws " + r.Error
	}
	return string(r.Value)
}

// textOf reads a case input that is text, or an object with a value and an
// optional cleaning pattern: PHP's constructor arguments.
func textOf(t *testing.T, c conformanceCase) (text string, pattern string) {
	t.Helper()
	var plain string
	if err := json.Unmarshal(c.Input, &plain); err == nil {
		return plain, ""
	}
	var input struct {
		Value   *string `json:"value"`
		Pattern string  `json:"pattern"`
	}
	if err := json.Unmarshal(c.Input, &input); err != nil {
		t.Fatalf("case %q: input is neither text nor an object: %s", c.ID, c.Input)
	}
	if input.Value != nil {
		text = *input.Value
	}
	return text, input.Pattern
}

// construct is PHP's new Rijksregisternummer($v, $formattingCharacters). It
// fails the test for a pattern Go has no counterpart for.
func construct(t *testing.T, c conformanceCase) (rrn.Number, error) {
	text, pattern := textOf(t, c)
	switch pattern {
	case "", `/[.\-\ ]/`:
		return rrn.Parse(text)
	case `/\D/`:
		return rrn.ParseDigits(rrn.Clean(text, rrn.NonDigits))
	}
	t.Fatalf("case %q: PHP's pattern %q has no Go counterpart", c.ID, pattern)
	return rrn.Number{}, nil
}

func TestConformanceConstruct(t *testing.T) {
	for _, c := range readGroup(t, "construct") {
		t.Run(c.ID, func(t *testing.T) {
			php := result(t, c) // {"value": {machineFormat, humanFormat, toString}} or an error
			if _, pattern := textOf(t, c); pattern != "" && pattern != `/\D/` && pattern != `/[.\-\ ]/` {
				differs(t, c.ID, phpAnswer(php), "Parse takes no pattern")
				return
			}
			n, err := construct(t, c)
			if php.threw() {
				// PHP throws UnexpectedValueException for a text that is not a
				// number, as Go returns an error. For an impossible month it
				// throws FallenException: Go names the cause.
				if err == nil {
					t.Fatalf("case %q: Go built %s where PHP throws %s", c.ID, n.Digits(), php.Error)
				}
				if php.Error == "SetBased\\Exception\\FallenException" && !errors.Is(err, rrn.ErrInvalidMonth) {
					t.Fatalf("case %q: Parse error = %v, want ErrInvalidMonth", c.ID, err)
				}
				if _, listed := divergences[c.ID]; listed {
					differs(t, c.ID, "throws "+php.Error, err.Error())
				}
				return
			}
			if err != nil {
				differs(t, c.ID, phpAnswer(php), err.Error())
				return
			}
			sameNumber(t, c.ID, n, phpResult{Value: field(t, php, "machineFormat")})
			var human, toString string
			if err := json.Unmarshal(field(t, php, "humanFormat"), &human); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(field(t, php, "toString"), &toString); err != nil {
				t.Fatal(err)
			}
			if got := n.HumanFormat(); got != human || human != toString {
				t.Fatalf("case %q: HumanFormat = %q, PHP returned %q (__toString %q)", c.ID, got, human, toString)
			}
			// __toString gives the number. Go's String never does: a number is
			// personal data (rrn.object.to_string). HumanFormat has it.
			if n.String() != "xx.xx.xx-xxx.xx" {
				t.Fatalf("case %q: String = %q, want the redacted form", c.ID, n.String())
			}
		})
	}
}

// field returns one field of a PHP value that is an object.
func field(t *testing.T, r phpResult, name string) json.RawMessage {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(r.Value, &object); err != nil {
		t.Fatalf("PHP returned %s, not an object", r.Value)
	}
	return object[name]
}

// rawResults decodes a case's output into its parts by name, undecoded: the
// shape of inspect and create.
func rawResults(t *testing.T, c conformanceCase) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal(c.Out, &out); err != nil {
		t.Fatalf("case %q: decode out: %v", c.ID, err)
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
		t.Fatalf("case %q: decode %s: %v", id, name, err)
	}
	return r
}

func TestConformanceInspect(t *testing.T) {
	for _, c := range readGroup(t, "inspect") {
		t.Run(c.ID, func(t *testing.T) {
			raw := rawResults(t, c)
			n, err := construct(t, c)
			valid := outcome(t, c.ID, "isValid", raw["isValid"])
			if valid.threw() || !phpBool(t, valid) {
				// PHP's getters answer for a number isValid rejects, and throw
				// for an impossible month. Go has no such number: it says why.
				if err == nil {
					t.Fatalf("case %q: Go built %s, which PHP's isValid rejects", c.ID, n.Digits())
				}
				want := rrn.ErrInvalidDate
				switch {
				case valid.threw():
					want = rrn.ErrInvalidMonth
				// 00000099968 (inspect-birthday-garbage) has a day of 00 and a sequence of 999: Go names the sequence.
				case strings.Contains(c.ID, "sequence"), c.ID == "inspect-birthday-garbage":
					want = rrn.ErrSequenceOutOfRange
				}
				if !errors.Is(err, want) {
					t.Fatalf("case %q: Parse error = %v, want %v", c.ID, err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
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
			t.Fatalf("case %q: decode %s: %v", id, name, err)
		}
		// JSON numbers decode as float64.
		if f, ok := want.(float64); ok {
			want = int(f)
		}
		if want != got {
			t.Fatalf("case %q: %s = %#v, PHP returned %#v", id, name, got, want)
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

// birthFromISO is PHP's create() reading a YYYY-MM-DD string: month 00 means
// an unknown month, year 0000 an unknown year.
func birthFromISO(birthday string) (rrn.Birth, bool) {
	parts := strings.Split(birthday, "-")
	if len(parts) != 3 {
		return rrn.Birth{}, false
	}
	year, errYear := strconv.Atoi(parts[0])
	month, errMonth := strconv.Atoi(parts[1])
	day, errDay := strconv.Atoi(parts[2])
	if errYear != nil || errMonth != nil || errDay != nil {
		return rrn.Birth{}, false
	}
	switch {
	case year == 0 && month == 0:
		return rrn.BornUnknown(day), true
	case month == 0:
		return rrn.BornInYear(year, day), true
	}
	return rrn.BornOn(year, time.Month(month), day), true
}

func TestConformanceCreate(t *testing.T) {
	for _, c := range readGroup(t, "create") {
		t.Run(c.ID, func(t *testing.T) {
			var input struct {
				Birthday string `json:"birthday"`
				Sequence int    `json:"sequence"`
				Type     *int   `json:"type"` // nil for PHP's default, 1
			}
			if err := json.Unmarshal(c.Input, &input); err != nil {
				t.Fatal(err)
			}
			raw := rawResults(t, c)
			// PHP's default type is 1.
			typeNumber := 1
			if input.Type != nil {
				typeNumber = *input.Type
			}
			kind := rrn.Kind(typeNumber)
			birth, isDate := birthFromISO(input.Birthday)

			// PHP's helper: {"value": digits, "isValid": {value: bool}}, or an error.
			helperRaw := raw["helper"]
			helper := outcome(t, c.ID, "helper", helperRaw)
			helperThrew := helper.threw()
			helperValid := false
			if !helperThrew && helper.hasValue() {
				check := outcome(t, c.ID, "helper.isValid", field(t, phpResult{Value: helperRaw}, "isValid"))
				helperValid = !check.threw() && phpBool(t, check)
			}
			if helperThrew || !helper.hasValue() || !helperValid {
				// PHP makes a number of whatever it is given, or throws. Go
				// rejects the input with a typed error.
				differs(t, c.ID, phpAnswer(helper), "an error")
				n, err := rrn.Create(birth, input.Sequence, kind)
				if err == nil || !n.IsZero() {
					t.Fatalf("case %q: Create returned %s for input Go must reject", c.ID, n.Digits())
				}
				if want := rejectedBy(c.ID, isDate); !errors.Is(err, want) {
					t.Fatalf("case %q: Create error = %v, want %v", c.ID, err, want)
				}
				if _, err := rrn.ComputeCheckDigits(birth, input.Sequence, kind); !errors.Is(err, rejectedBy(c.ID, isDate)) {
					t.Fatalf("case %q: ComputeCheckDigits error = %v", c.ID, err)
				}
				return
			}

			n, err := rrn.Create(birth, input.Sequence, kind)
			if err != nil {
				// PHP makes a valid number for a year that reads back as another century.
				differs(t, c.ID, phpAnswer(helper), err.Error())
				if want := rejectedBy(c.ID, isDate); !errors.Is(err, want) {
					t.Fatalf("case %q: Create error = %v, want %v", c.ID, err, want)
				}
				return
			}
			sameNumber(t, c.ID, n, helper)

			// PHP's object, when its number is valid: the human format.
			object := outcome(t, c.ID, "object", raw["object"])
			var human string
			if err := json.Unmarshal(object.Value, &human); err != nil {
				t.Fatal(err)
			}
			if got := n.HumanFormat(); got != human {
				t.Fatalf("case %q: HumanFormat = %q, PHP's object gives %q", c.ID, got, human)
			}
			// PHP's computeCheckDigits returns two characters.
			var check string
			if err := json.Unmarshal(outcome(t, c.ID, "checkDigits", raw["checkDigits"]).Value, &check); err != nil {
				t.Fatal(err)
			}
			gotCheck, err := rrn.ComputeCheckDigits(birth, input.Sequence, kind)
			if err != nil || fmtTwoDigits(gotCheck) != check {
				t.Fatalf("case %q: ComputeCheckDigits = %02d, %v; PHP returned %q", c.ID, gotCheck, err, check)
			}
		})
	}
}

// rejectedBy is the error Go gives for a create case whose input PHP accepts.
// The order of Create's checks decides it: kind, year, date, sequence.
func rejectedBy(id string, isDate bool) error {
	switch {
	case strings.Contains(id, "type-"):
		return rrn.ErrInvalidKind
	case id == "create-unknown-year-sequence-999":
		// The year is 2000 and day 99 is an unknown day: only the sequence is wrong.
		return rrn.ErrSequenceOutOfRange
	case strings.Contains(id, "year-"):
		return rrn.ErrYearOutOfRange
	case strings.Contains(id, "sequence-"):
		return rrn.ErrSequenceOutOfRange
	case strings.Contains(id, "invalid-date"), strings.Contains(id, "invalid-month"):
		return rrn.ErrInvalidDate
	case !isDate:
		// PHP read the birthday as zeros and made a number for an unknown
		// birthday. Go's zero Birth is rejected: an unknown birthday is said
		// with BornInYear or BornUnknown.
		return rrn.ErrInvalidDate
	}
	return nil
}

func fmtTwoDigits(n int) string {
	return strconv.Itoa(n/10%10) + strconv.Itoa(n%10)
}
