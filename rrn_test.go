package rrn_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// Every number in this file is made up, by the rule the two ports share: a
// complete birth date with sequence 997 (a man) or 998 (a woman), except one
// number with sequence 001 and a birthday in 2099. The register numbers a
// day's births in order and by gender, so a sequence near 1000 was never
// given. A number with an incomplete birth date has a year in the 2090s here.
// Each expected value was produced by setbased/rijksregisternummer 1.6.1 on
// PHP 8.5 for these inputs.

type sample struct {
	id     string
	birth  rrn.Birth
	seq    int
	kind   rrn.Kind
	number string // the digits, as PHP's create wrote them
	check  int    // PHP's computeCheckDigits, as a number

	birthday string // PHP's getBirthday, "" for null
	year     any    // PHP's getBirthYear, nil for null
	month    any    // PHP's getBirthMonth, nil for null
	day      any    // PHP's getBirthDayOfMonth, nil for null
	gender   string // PHP's getGender
	bis      bool   // PHP's isBis
	isRRN    bool   // PHP's isRijksregisternummer
	self     bool   // PHP's isSelfAssigned
	known    bool   // PHP's isKnownBirthday
}

var samples = []sample{
	{"rrn-male-2071", rrn.BornOn(2071, time.March, 8), 997, rrn.KindRijksregisternummer, "71030899713", 13,
		"2071-03-08", 2071, 3, 8, "M", false, true, false, true},
	{"rrn-female-2071", rrn.BornOn(2071, time.March, 8), 998, rrn.KindRijksregisternummer, "71030899812", 12,
		"2071-03-08", 2071, 3, 8, "F", false, true, false, true},
	{"rrn-male-1900", rrn.BornOn(1900, time.January, 1), 997, rrn.KindRijksregisternummer, "00010199747", 47,
		"1900-01-01", 1900, 1, 1, "M", false, true, false, true},
	{"rrn-female-1904", rrn.BornOn(1904, time.June, 15), 998, rrn.KindRijksregisternummer, "04061599836", 36,
		"1904-06-15", 1904, 6, 15, "F", false, true, false, true},
	{"rrn-male-2000", rrn.BornOn(2000, time.January, 1), 997, rrn.KindRijksregisternummer, "00010199776", 76,
		"2000-01-01", 2000, 1, 1, "M", false, true, false, true},
	{"rrn-leap-2064", rrn.BornOn(2064, time.February, 29), 998, rrn.KindRijksregisternummer, "64022999804", 4,
		"2064-02-29", 2064, 2, 29, "F", false, true, false, true},
	{"rrn-low-2099", rrn.BornOn(2099, time.January, 1), 1, rrn.KindRijksregisternummer, "99010100147", 47,
		"2099-01-01", 2099, 1, 1, "M", false, true, false, true},
	{"bis-unknown-2071", rrn.BornOn(2071, time.March, 8), 997, rrn.KindBisnummerUnknownGender, "71230899756", 56,
		"2071-03-08", 2071, 3, 8, "", true, false, false, true},
	{"bis-known-2071", rrn.BornOn(2071, time.March, 8), 998, rrn.KindBisnummerKnownGender, "71430899801", 1,
		"2071-03-08", 2071, 3, 8, "F", true, false, false, true},
	{"self-assigned-2071", rrn.BornOn(2071, time.March, 8), 997, rrn.KindSelfAssigned, "71630899745", 45,
		"2071-03-08", 2071, 3, 8, "M", false, false, true, true},
	{"bis-known-1983", rrn.BornOn(1983, time.September, 17), 998, rrn.KindBisnummerKnownGender, "83491799893", 93,
		"1983-09-17", 1983, 9, 17, "F", true, false, false, true},
	// PHP: create('2090-00-37', 998, 1) and create('2091-00-00', 997, 2). The
	// month is unknown; the day digits can be anything. The year is known.
	{"month-unknown-2090", rrn.BornInYear(2090, 37), 998, rrn.KindRijksregisternummer, "90003799805", 5,
		"", 2090, nil, nil, "F", false, true, false, false},
	{"month-unknown-2091", rrn.BornInYear(2091, 0), 997, rrn.KindBisnummerUnknownGender, "91200099716", 16,
		"", 2091, nil, nil, "", true, false, false, false},
}

func (s sample) parsed(t *testing.T) rrn.Number {
	t.Helper()
	n, err := rrn.ParseDigits(s.number)
	if err != nil {
		t.Fatalf("%s: ParseDigits(%q): %v", s.id, s.number, err)
	}
	return n
}

func TestCreateMatchesPHP(t *testing.T) {
	for _, s := range samples {
		t.Run(s.id, func(t *testing.T) {
			n, err := rrn.Create(s.birth, s.seq, s.kind)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			if got := n.Digits(); got != s.number {
				t.Errorf("Create gave %s, PHP gives %s", got, s.number)
			}
			check, err := rrn.ComputeCheckDigits(s.birth, s.seq, s.kind)
			if err != nil || check != s.check {
				t.Errorf("ComputeCheckDigits = %d, %v; PHP gives %02d", check, err, s.check)
			}
		})
	}
}

// assertPart checks a getter that returns a part and whether it is known.
func assertPart(t *testing.T, name string, got int, known bool, want any) {
	t.Helper()
	if want == nil {
		if known || got != 0 {
			t.Errorf("%s = %d, %v; PHP gives null", name, got, known)
		}
		return
	}
	if !known || got != want.(int) {
		t.Errorf("%s = %d, %v; PHP gives %v", name, got, known, want)
	}
}

func TestGettersMatchPHP(t *testing.T) {
	for _, s := range samples {
		t.Run(s.id, func(t *testing.T) {
			n := s.parsed(t)

			birthday, known := n.Birthday()
			if s.birthday == "" {
				if known || birthday != (rrn.Date{}) {
					t.Errorf("Birthday = %v, %v; PHP gives null", birthday, known)
				}
			} else if !known || birthday.String() != s.birthday {
				t.Errorf("Birthday = %v, %v; PHP gives %s", birthday, known, s.birthday)
			}

			year, known := n.BirthYear()
			assertPart(t, "BirthYear", year, known, s.year)
			month, known := n.BirthMonth()
			assertPart(t, "BirthMonth", int(month), known, s.month)
			day, known := n.BirthDayOfMonth()
			assertPart(t, "BirthDayOfMonth", day, known, s.day)

			if n.IsKnownBirthday() != s.known {
				t.Errorf("IsKnownBirthday = %v; PHP gives %v", n.IsKnownBirthday(), s.known)
			}
			if got := n.CheckDigits(); got != s.check {
				t.Errorf("CheckDigits = %d; PHP gives %d", got, s.check)
			}
			if got := n.SequenceNumber(); got != s.seq {
				t.Errorf("SequenceNumber = %d; PHP gives %d", got, s.seq)
			}
			if got := n.Gender().String(); got != s.gender {
				t.Errorf("Gender = %q; PHP gives %q", got, s.gender)
			}
			if got := int(n.Kind()); got != int(s.kind) {
				t.Errorf("Kind = %d; PHP's getType gives %d", got, s.kind)
			}
			if n.IsBis() != s.bis || n.IsRijksregisternummer() != s.isRRN || n.IsSelfAssigned() != s.self {
				t.Errorf("IsBis, IsRijksregisternummer, IsSelfAssigned = %v, %v, %v; PHP gives %v, %v, %v",
					n.IsBis(), n.IsRijksregisternummer(), n.IsSelfAssigned(), s.bis, s.isRRN, s.self)
			}
			d := s.number
			if got, want := n.HumanFormat(), d[:2]+"."+d[2:4]+"."+d[4:6]+"-"+d[6:9]+"."+d[9:]; got != want {
				t.Errorf("HumanFormat = %q, PHP's format gives %q", got, want)
			}
		})
	}
}

// craft returns a number whose first nine digits are firstNine and whose check
// digits are right, computed without the package.
func craft(firstNine string, born2000 bool) string {
	n, err := strconv.ParseUint(firstNine, 10, 64)
	if err != nil {
		panic(err)
	}
	if born2000 {
		n += 2000000000
	}
	return fmt.Sprintf("%s%02d", firstNine, 97-n%97)
}

func TestParseDigitsReportsWhy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  error
	}{
		{"empty", "", rrn.ErrInvalidLength},
		{"ten digits", "7103089971", rrn.ErrInvalidLength},
		{"twelve digits", "710308997131", rrn.ErrInvalidLength},
		{"trailing newline", "71030899713\n", rrn.ErrInvalidLength},
		{"leading space", " 71030899713", rrn.ErrInvalidLength},
		{"a letter", "7103089971x", rrn.ErrInvalidCharacters},
		{"a byte that is not text", "\xff1030899713", rrn.ErrInvalidCharacters},
		{"a digit that is not ASCII takes three bytes", "７1030899713", rrn.ErrInvalidLength},
		// PHP's README gives this as a valid example; PHP answers false.
		{"the README example", "66041066600", rrn.ErrInvalidChecksum},
		{"a wrong check digit", "71030899714", rrn.ErrInvalidChecksum},
		{"impossible month 13", craft("831309997", false), rrn.ErrInvalidMonth},
		{"impossible month 19", craft("831909997", false), rrn.ErrInvalidMonth},
		{"impossible month 33", craft("833309997", false), rrn.ErrInvalidMonth},
		{"impossible month 39", craft("833909997", false), rrn.ErrInvalidMonth},
		{"impossible month 53", craft("835309997", false), rrn.ErrInvalidMonth},
		{"impossible month 59", craft("835909997", false), rrn.ErrInvalidMonth},
		{"impossible month 73", craft("837309997", false), rrn.ErrInvalidMonth},
		{"impossible month 99", craft("839909997", false), rrn.ErrInvalidMonth},
		{"30 February", craft("830230997", false), rrn.ErrInvalidDate},
		{"31 April", craft("830431997", false), rrn.ErrInvalidDate},
		{"29 February 1900", craft("000229997", false), rrn.ErrInvalidDate},
		{"day 0", craft("830900997", false), rrn.ErrInvalidDate},
		{"sequence 0", craft("830917000", false), rrn.ErrSequenceOutOfRange},
		{"sequence 999", craft("830917999", false), rrn.ErrSequenceOutOfRange},
		// The order of the checks: length, characters, checksum, month, date, sequence.
		{"a letter in a longer text", "7103089971x\n", rrn.ErrInvalidLength},
		{"a letter and a wrong check digit", "710308997xx", rrn.ErrInvalidCharacters},
		{"a wrong check digit and an impossible month", "83130999700", rrn.ErrInvalidChecksum},
		{"an impossible month and sequence 0", craft("831309000", false), rrn.ErrInvalidMonth},
		{"an impossible date and sequence 0", craft("830230000", false), rrn.ErrInvalidDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := rrn.ParseDigits(tc.input)
			if !errors.Is(err, tc.want) {
				t.Fatalf("ParseDigits(%q) error = %v, want %v", tc.input, err, tc.want)
			}
			if !n.IsZero() {
				t.Errorf("an error came with %s", n.Digits())
			}
			if rrn.ValidDigits(tc.input) {
				t.Errorf("ValidDigits(%q) = true", tc.input)
			}
			if err != nil && strings.Contains(err.Error(), strings.TrimSpace(tc.input)) && len(tc.input) == 11 {
				t.Errorf("error %q contains the input", err)
			}
		})
	}

	// 29 February is valid in 2000, with the 2000s check digits.
	if _, err := rrn.ParseDigits("00022999719"); err != nil {
		t.Errorf("29 February 2000: %v", err)
	}
	for _, s := range samples {
		if _, err := rrn.ParseDigits(s.number); err != nil {
			t.Errorf("%s: %v", s.id, err)
		}
		if !rrn.ValidDigits(s.number) {
			t.Errorf("%s: ValidDigits = false", s.id)
		}
	}
}

func TestClean(t *testing.T) {
	const other = rrn.CleanMode(9)
	for _, tc := range []struct {
		input string
		mode  rrn.CleanMode
		want  string
	}{
		{"71.03.08-997.13", rrn.Separators, "71030899713"},
		{"71 03 08-997.13", rrn.Separators, "71030899713"},
		{"71030899713", rrn.Separators, "71030899713"},
		{"71_03_08", rrn.Separators, "71_03_08"},
		{"abc", rrn.Separators, "abc"},
		{"", rrn.Separators, ""},
		{"...", rrn.Separators, ""},
		// PHP's default leaves a tab.
		{"7103089971\t3", rrn.Separators, "7103089971\t3"},
		{"71.03.08-997.13", rrn.NonDigits, "71030899713"},
		{"71a03b", rrn.NonDigits, "7103"},
		{"71\t03", rrn.NonDigits, "7103"},
		{"71é03", rrn.NonDigits, "7103"},
		{"７103", rrn.NonDigits, "103"},
		{"71.03.08-997.13", other, "71.03.08-997.13"},
	} {
		if got := rrn.Clean(tc.input, tc.mode); got != tc.want {
			t.Errorf("Clean(%q, %d) = %q, want %q", tc.input, tc.mode, got, tc.want)
		}
	}
}

func TestFormat(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"71030899713", "71.03.08-997.13"},
		{"00010199747", "00.01.01-997.47"},
		// It does not check the check digits, as PHP does not.
		{"66041066600", "66.04.10-666.00"},
		{"abc", "abc"},
		{"", ""},
		{"7103089971", "7103089971"},
		{"710308997131", "710308997131"},
		{"71.03.08-997.13", "71.03.08-997.13"},
		// PHP drops the newline and formats the number. Go returns the text.
		{"71030899713\n", "71030899713\n"},
	} {
		if got := rrn.Format(tc.input); got != tc.want {
			t.Errorf("Format(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestParseRemovesSeparators(t *testing.T) {
	n, err := rrn.Parse("71.03.08-997.13")
	if err != nil {
		t.Fatal(err)
	}
	if n.Digits() != "71030899713" {
		t.Errorf("Parse gave %s", n.Digits())
	}
	for _, input := range []string{"71030899713", "71 03 08-997.13", "710308997.13"} {
		if !rrn.Valid(input) {
			t.Errorf("Valid(%q) = false", input)
		}
	}
	// PHP's default leaves a tab, so the number is not 11 digits long.
	if rrn.Valid("7103089971\t3") {
		t.Error("Valid removed a tab")
	}
	// Another cleaning is Clean followed by ParseDigits.
	fromJunk, err := rrn.ParseDigits(rrn.Clean("71a03b08-997.13", rrn.NonDigits))
	if err != nil || fromJunk.Digits() != "71030899713" {
		t.Errorf("Clean with NonDigits then ParseDigits gave %s, %v", fromJunk.Digits(), err)
	}
	cleaned, err := rrn.ParseDigits(rrn.Clean("71\t03\t08-997.13", rrn.NonDigits))
	if err != nil || cleaned.Digits() != "71030899713" {
		t.Errorf("Clean with NonDigits then ParseDigits gave %s, %v", cleaned.Digits(), err)
	}
}

func TestCreateRejectsWhatPHPAccepts(t *testing.T) {
	const k = rrn.KindRijksregisternummer
	for _, tc := range []struct {
		name  string
		birth rrn.Birth
		seq   int
		kind  rrn.Kind
		want  error
	}{
		{"zero Birth", rrn.Birth{}, 997, k, rrn.ErrInvalidDate},
		{"unknown kind", rrn.BornOn(2071, time.March, 8), 997, 3, rrn.ErrInvalidKind},
		{"year 1899", rrn.BornOn(1899, time.January, 1), 997, k, rrn.ErrYearOutOfRange},
		{"year 2100", rrn.BornOn(2100, time.January, 1), 997, k, rrn.ErrYearOutOfRange},
		{"29 February 2001", rrn.BornOn(2001, time.February, 29), 997, k, rrn.ErrInvalidDate},
		{"31 April", rrn.BornOn(2071, time.April, 31), 997, k, rrn.ErrInvalidDate},
		{"day 0", rrn.BornOn(2071, time.March, 0), 997, k, rrn.ErrInvalidDate},
		{"month 13", rrn.BornOn(2071, 13, 1), 997, k, rrn.ErrInvalidDate},
		{"month 0", rrn.BornOn(2071, 0, 1), 997, k, rrn.ErrInvalidDate},
		{"day digits 100", rrn.BornInYear(2091, 100), 997, k, rrn.ErrInvalidDate},
		{"day digits -1", rrn.BornInYear(2091, -1), 997, k, rrn.ErrInvalidDate},
		{"sequence 0", rrn.BornOn(2071, time.March, 8), 0, k, rrn.ErrSequenceOutOfRange},
		{"sequence 999", rrn.BornOn(2071, time.March, 8), 999, k, rrn.ErrSequenceOutOfRange},
		{"sequence 1000", rrn.BornOn(2071, time.March, 8), 1000, k, rrn.ErrSequenceOutOfRange},
		{"sequence -1", rrn.BornOn(2071, time.March, 8), -1, k, rrn.ErrSequenceOutOfRange},
		// The order: kind, year, date, sequence.
		{"unknown kind and bad year", rrn.BornOn(1899, time.March, 8), 997, 7, rrn.ErrInvalidKind},
		{"bad year and bad date", rrn.BornOn(1899, time.February, 30), 997, k, rrn.ErrYearOutOfRange},
		{"bad date and bad sequence", rrn.BornOn(2071, time.February, 30), 0, k, rrn.ErrInvalidDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := rrn.Create(tc.birth, tc.seq, tc.kind)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Create error = %v, want %v", err, tc.want)
			}
			if !n.IsZero() {
				t.Errorf("an error came with %s", n.Digits())
			}
			if _, err := rrn.ComputeCheckDigits(tc.birth, tc.seq, tc.kind); !errors.Is(err, tc.want) {
				t.Errorf("ComputeCheckDigits error = %v, want %v", err, tc.want)
			}
		})
	}
	// For the same inputs PHP makes a number (often one its own isValid
	// rejects, or one that reads back as another century) or throws. Those
	// outcomes are in the shared fixtures, in the create group.
}

// TestBornUnknownIsThe1900Base: PHP's create('0000-00-DD', …) and
// create('1900-00-DD', …) give the same number. The check digits are compared
// without writing such a number down: the register gives numbers with an
// unknown birth date from the top of the sequence, so none is made up here.
func TestBornUnknownIsThe1900Base(t *testing.T) {
	for _, kind := range []rrn.Kind{rrn.KindRijksregisternummer, rrn.KindBisnummerUnknownGender, rrn.KindBisnummerKnownGender, rrn.KindSelfAssigned} {
		for _, day := range []int{0, 37, 99} {
			unknown, err := rrn.ComputeCheckDigits(rrn.BornUnknown(day), 997, kind)
			if err != nil {
				t.Fatal(err)
			}
			year1900, err := rrn.ComputeCheckDigits(rrn.BornInYear(1900, day), 997, kind)
			if err != nil || unknown != year1900 {
				t.Errorf("BornUnknown(%d) and BornInYear(1900, %d): %d and %d, %v", day, day, unknown, year1900, err)
			}
		}
	}
	// It rejects what the others reject.
	if _, err := rrn.Create(rrn.BornUnknown(100), 997, rrn.KindRijksregisternummer); !errors.Is(err, rrn.ErrInvalidDate) {
		t.Errorf("day digits 100: %v", err)
	}
}

// TestEveryCreatedNumberParses: whatever Create accepts is a number
// ParseDigits accepts, and the birthday reads back.
func TestEveryCreatedNumberParses(t *testing.T) {
	kinds := []rrn.Kind{rrn.KindRijksregisternummer, rrn.KindBisnummerUnknownGender, rrn.KindBisnummerKnownGender, rrn.KindSelfAssigned}
	// Complete birthdays, any year and sequence.
	for year := 1900; year <= 2099; year += 3 {
		for month := time.January; month <= time.December; month++ {
			for _, kind := range kinds {
				for _, seq := range []int{1, 486, 998} {
					birth := rrn.BornOn(year, month, 28)
					n, err := rrn.Create(birth, seq, kind)
					if err != nil {
						t.Fatalf("Create(%d, %s, %d, %d): %v", year, month, seq, kind, err)
					}
					if _, err := rrn.ParseDigits(n.Digits()); err != nil {
						t.Fatalf("Create gave a number ParseDigits rejects: %v", err)
					}
					if got := n.SequenceNumber(); got != seq {
						t.Fatalf("sequence %d reads back as %d", seq, got)
					}
					if y, _ := n.BirthYear(); y != year {
						t.Fatalf("year %d reads back as %d", year, y)
					}
				}
			}
		}
	}
	// An unknown month: a year in the 2090s, and the sequences of the rule.
	for year := 2090; year <= 2099; year++ {
		for _, kind := range kinds {
			for _, seq := range []int{997, 998} {
				for _, day := range []int{0, 99} {
					n, err := rrn.Create(rrn.BornInYear(year, day), seq, kind)
					if err != nil {
						t.Fatalf("Create(%d, unknown month, %d, %d): %v", year, seq, kind, err)
					}
					if _, err := rrn.ParseDigits(n.Digits()); err != nil {
						t.Fatalf("Create gave a number ParseDigits rejects: %v", err)
					}
					if y, known := n.BirthYear(); !known || y != year {
						t.Fatalf("year %d reads back as %d, %v", year, y, known)
					}
					if n.IsKnownBirthday() {
						t.Fatalf("a number with an unknown month knows its birthday")
					}
				}
			}
		}
	}
}

func TestZeroValue(t *testing.T) {
	var zero rrn.Number
	if !zero.IsZero() || zero != (rrn.Number{}) {
		t.Fatal("the zero value does not report IsZero")
	}
	if zero.HumanFormat() != "" || zero.Digits() != "" || zero.String() != "" {
		t.Errorf("the zero value prints as %q, %q, %q", zero.HumanFormat(), zero.Digits(), zero.String())
	}
	if d, ok := zero.Birthday(); ok || d != (rrn.Date{}) {
		t.Error("the zero value has a birthday")
	}
	if y, ok := zero.BirthYear(); ok || y != 0 {
		t.Error("the zero value has a year")
	}
	if m, ok := zero.BirthMonth(); ok || m != 0 {
		t.Error("the zero value has a month")
	}
	if d, ok := zero.BirthDayOfMonth(); ok || d != 0 {
		t.Error("the zero value has a day")
	}
	if zero.IsKnownBirthday() || zero.IsBis() || zero.IsRijksregisternummer() || zero.IsSelfAssigned() {
		t.Error("the zero value is a kind of number")
	}
	if zero.CheckDigits() != 0 || zero.SequenceNumber() != 0 || zero.Kind() != 0 || zero.Gender() != rrn.GenderUnknown {
		t.Errorf("the zero value has parts: %d %d %d %s", zero.CheckDigits(), zero.SequenceNumber(), zero.Kind(), zero.Gender())
	}
	if zero.Gender().String() != "" {
		t.Error("the zero value has a gender")
	}
}

func TestKindConstantsMatchPHP(t *testing.T) {
	// PHP: TYPE_RIJKSREGISTERNUMMER, TYPE_BISNUMMER_UNKNOWN_GENDER,
	// TYPE_BISNUMMER_KNOWN_GENDER, TYPE_SELF_ASSIGNED, and getType() for a
	// number of each kind.
	for _, tc := range []struct {
		kind   rrn.Kind
		php    int
		sample string
	}{
		{rrn.KindRijksregisternummer, 1, "rrn-male-2071"},
		{rrn.KindBisnummerUnknownGender, 2, "bis-unknown-2071"},
		{rrn.KindBisnummerKnownGender, 4, "bis-known-2071"},
		{rrn.KindSelfAssigned, 5, "self-assigned-2071"},
	} {
		if int(tc.kind) != tc.php {
			t.Errorf("kind %d: PHP's constant is %d", tc.kind, tc.php)
		}
		for _, s := range samples {
			if s.id != tc.sample {
				continue
			}
			if got := s.parsed(t).Kind(); got != tc.kind {
				t.Errorf("%s: Kind = %d, PHP's getType gives %d", s.id, got, tc.php)
			}
		}
	}
	if (rrn.Kind(3)).String() != "Kind(3)" || rrn.KindSelfAssigned.String() != "self-assigned number" {
		t.Error("Kind.String")
	}
	if rrn.GenderMale.String() != "M" || rrn.GenderFemale.String() != "F" || rrn.GenderUnknown.String() != "" {
		t.Error("Gender.String is not PHP's getGender value")
	}
}

func TestFmtNeverPrintsANumber(t *testing.T) {
	n := samples[0].parsed(t)
	type order struct {
		Ref    rrn.Number
		Detail string
	}
	o := order{Ref: n, Detail: "x"}
	for _, got := range []string{
		fmt.Sprint(n), fmt.Sprintf("%v %s %+v %#v", n, n, n, n),
		fmt.Sprintf("%v|%+v|%#v", o, o, o), fmt.Sprintf("%v %v", []rrn.Number{n}, map[string]rrn.Number{"a": n}),
	} {
		if strings.Contains(got, n.Digits()) || strings.Contains(got, n.HumanFormat()) {
			t.Errorf("fmt printed a number: %q", got)
		}
	}
	if got := n.String(); got != "xx.xx.xx-xxx.xx" {
		t.Errorf("String() = %q", got)
	}
	// The number is there for code that asks for it.
	if n.HumanFormat() != "71.03.08-997.13" || n.Digits() != "71030899713" {
		t.Errorf("HumanFormat = %q, Digits = %q", n.HumanFormat(), n.Digits())
	}
}

func TestTextAndJSON(t *testing.T) {
	type order struct {
		Ref rrn.Number `json:"ref"`
	}
	n := samples[0].parsed(t)
	data, err := json.Marshal(order{Ref: n})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"ref":"71.03.08-997.13"}` {
		t.Fatalf("json.Marshal = %s", data)
	}

	// The zero value is written as an empty string, which reads back as zero.
	zero, err := json.Marshal(order{})
	if err != nil {
		t.Fatal(err)
	}
	if string(zero) != `{"ref":""}` {
		t.Fatalf("json.Marshal(zero) = %s", zero)
	}
	var cleared order
	if err := json.Unmarshal(zero, &cleared); err != nil || !cleared.Ref.IsZero() {
		t.Fatalf("an empty string decoded to %v, %v", cleared.Ref.Digits(), err)
	}

	// Both forms decode, with separators or without.
	for _, raw := range []string{`{"ref":"71.03.08-997.13"}`, `{"ref":"71030899713"}`, `{"ref":"71 03 08-997.13"}`} {
		var got order
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatalf("json.Unmarshal(%s): %v", raw, err)
		}
		if got.Ref != n {
			t.Errorf("json.Unmarshal(%s) gave %s", raw, got.Ref.Digits())
		}
	}

	// A failed UnmarshalText leaves the variable as it was.
	keep := n
	for _, bad := range [][]byte{[]byte("nope"), []byte("71030899714"), []byte(" 71030899713\n")} {
		if err := keep.UnmarshalText(bad); err == nil {
			t.Errorf("UnmarshalText(%q) succeeded", bad)
		}
		if keep != n {
			t.Errorf("UnmarshalText(%q) changed the number", bad)
		}
	}
}

func TestSQL(t *testing.T) {
	n := samples[0].parsed(t)
	if value, err := n.Value(); err != nil || value != "71030899713" {
		t.Errorf("Value() = %#v, %v", value, err)
	}
	if value, err := (rrn.Number{}).Value(); err != nil || value != nil {
		t.Errorf("zero.Value() = %#v, %v, want nil", value, err)
	}

	var got rrn.Number
	for _, src := range []any{"71030899713", []byte("71.03.08-997.13"), []byte("71030899713")} {
		if err := got.Scan(src); err != nil || got != n {
			t.Errorf("Scan(%#v) = %s, %v", src, got.Digits(), err)
		}
	}
	if err := got.Scan(nil); err != nil || !got.IsZero() {
		t.Errorf("Scan(nil) = %s, %v, want the zero value", got.Digits(), err)
	}
	// An empty column never turns into NULL by a read and a write.
	for _, src := range []any{"", []byte{}, []byte(nil), "   ", "71030899714", 71030899713, true} {
		keep := n
		if err := keep.Scan(src); err == nil {
			t.Errorf("Scan(%#v) succeeded", src)
		}
		if keep != n {
			t.Errorf("Scan(%#v) changed the number", src)
		}
	}
}

func TestMustParse(t *testing.T) {
	n := rrn.MustParse("71.03.08-997.13")
	if n.Digits() != "71030899713" {
		t.Errorf("MustParse gave %s", n.Digits())
	}
	defer func() {
		r := recover()
		message, ok := r.(string)
		if !ok || strings.Contains(message, "71030899714") {
			t.Errorf("panic value = %v: it must name the error and not the number", r)
		}
	}()
	rrn.MustParse("71030899714")
}

func TestParsingAllocatesNothing(t *testing.T) {
	n := samples[0].parsed(t)
	long := make([]byte, 8<<20)
	for i := range long {
		long[i] = '7'
	}
	longString := string(long)
	digits, human := []byte("71030899713"), []byte("71.03.08-997.13")
	// Scan takes an any, and putting a slice in an interface allocates in the
	// caller. Box the value once, outside the measured code.
	var boxed any = human

	allocs := testing.AllocsPerRun(100, func() {
		if _, err := rrn.Parse("71.03.08-997.13"); err != nil {
			t.Fatal(err)
		}
		if !rrn.ValidDigits("71030899713") {
			t.Fatal("ValidDigits")
		}
		if err := n.UnmarshalText(digits); err != nil {
			t.Fatal(err)
		}
		if err := n.Scan(boxed); err != nil {
			t.Fatal(err)
		}
		// A long text is rejected after its length is read.
		if _, err := rrn.Parse(longString); !errors.Is(err, rrn.ErrInvalidLength) {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Errorf("parsing allocates %v times per run", allocs)
	}
}
