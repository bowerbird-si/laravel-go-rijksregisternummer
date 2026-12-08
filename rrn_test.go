package rrn_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// Every number in this file comes from the fixtures' inventory, where PHP
// made it, or is built at run time as samples_test.go describes. Each
// expected value is what the inventory says PHP 1.6.1 answered, or what the
// format says (oracle_test.go).

// TestCreateMatchesPHP: for every number of the inventory whose inputs Go
// accepts, Create gives the number PHP's create made for them, and
// ComputeCheckDigits gives PHP's check digits.
func TestCreateMatchesPHP(t *testing.T) {
	inv := loadInventory(t)
	checked := 0
	for _, key := range inventoryKeys(t, inv) {
		s := inv.Numbers[key]
		year, month, day, monthUnknown, isDate := birthParts(s.Birthday)
		if createError(isDate, year, month, day, s.Sequence, s.Type, monthUnknown) != nil {
			// Go rejects these inputs; the shared fixtures hold what PHP made
			// of them (conformance_test.go).
			continue
		}
		checked++
		t.Run(key, func(t *testing.T) {
			birth := birth(year, month, day, monthUnknown, isDate)
			n, err := rrn.Create(birth, s.Sequence, rrn.Kind(s.Type))
			if err != nil {
				t.Fatal("Create failed")
			}
			if got := n.Digits(); got != s.Value || got != createOracle(year, month, day, s.Sequence, s.Type, monthUnknown) {
				t.Error("Create did not give the number the inventory and the format give")
			}
			check, err := rrn.ComputeCheckDigits(birth, s.Sequence, rrn.Kind(s.Type))
			if err != nil || two(check) != s.Value[9:] {
				t.Error("ComputeCheckDigits did not give PHP's check digits")
			}
		})
	}
	if checked == 0 {
		t.Fatal("no inventory number has inputs Go accepts")
	}
}

// assertPart checks a getter that returns a part and whether it is known.
func assertPart(t *testing.T, name string, got int, known bool, want any) {
	t.Helper()
	if want == nil {
		if known || got != 0 {
			t.Errorf("%s = %d, %v; the format says unknown", name, got, known)
		}
		return
	}
	if !known || got != want.(int) {
		t.Errorf("%s = %d, %v; the format says %v", name, got, known, want)
	}
}

// TestGettersMatchPHP: for every valid number of the inventory, the getters
// answer what its digits say, as PHP's getters do.
func TestGettersMatchPHP(t *testing.T) {
	inv := loadInventory(t)
	checked := 0
	for _, key := range inventoryKeys(t, inv) {
		s := inv.Numbers[key]
		if s.IsValid != "valid" {
			continue
		}
		checked++
		t.Run(key, func(t *testing.T) {
			n := parseNumber(t, s.Value)
			d := s.Value
			yy, mm, dd := atoi(d[0:2]), atoi(d[2:4]), atoi(d[4:6])
			monthKnown := band(mm) != 0
			yearKnown := !(yy == 0 && !monthKnown)
			year := century(yy, bornLater(d))
			sequence, check := atoi(d[6:9]), atoi(d[9:11])

			birthday, known := n.Birthday()
			if monthKnown {
				if !known || birthday.String() != four(year)+"-"+two(mm%20)+"-"+two(dd) {
					t.Errorf("Birthday = %v, %v; the format says %04d-%02d-%02d", birthday, known, year, mm%20, dd)
				}
			} else if known || birthday != (rrn.Date{}) {
				t.Errorf("Birthday = %v, %v; the format says unknown", birthday, known)
			}

			y, known := n.BirthYear()
			if yearKnown {
				assertPart(t, "BirthYear", y, known, year)
			} else {
				assertPart(t, "BirthYear", y, known, nil)
			}
			m, known := n.BirthMonth()
			if monthKnown {
				assertPart(t, "BirthMonth", int(m), known, mm%20)
			} else {
				assertPart(t, "BirthMonth", int(m), known, nil)
			}
			day, known := n.BirthDayOfMonth()
			if monthKnown {
				assertPart(t, "BirthDayOfMonth", day, known, dd)
			} else {
				assertPart(t, "BirthDayOfMonth", day, known, nil)
			}
			if n.IsKnownBirthday() != monthKnown {
				t.Errorf("IsKnownBirthday = %v; the format says %v", n.IsKnownBirthday(), monthKnown)
			}
			if got := n.CheckDigits(); got != check {
				t.Errorf("CheckDigits = %d; the digits say %d", got, check)
			}
			if got := n.SequenceNumber(); got != sequence {
				t.Errorf("SequenceNumber = %d; the digits say %d", got, sequence)
			}
			// The gender is the sequence's, except for a bisnummer whose
			// gender is unknown.
			gender := ""
			if s.Type != 2 {
				gender = map[bool]string{true: "M", false: "F"}[sequence%2 == 1]
			}
			if got := n.Gender().String(); got != gender {
				t.Errorf("Gender = %q; the format says %q", got, gender)
			}
			if got := int(n.Kind()); got != s.Type {
				t.Errorf("Kind = %d; the inventory says %d", got, s.Type)
			}
			bis, isRRN, self := s.Type == 2 || s.Type == 4, s.Type == 1, s.Type == 5
			if n.IsBis() != bis || n.IsRijksregisternummer() != isRRN || n.IsSelfAssigned() != self {
				t.Errorf("IsBis, IsRijksregisternummer, IsSelfAssigned = %v, %v, %v; the format says %v, %v, %v",
					n.IsBis(), n.IsRijksregisternummer(), n.IsSelfAssigned(), bis, isRRN, self)
			}
			if got := n.HumanFormat(); got != human(d) {
				t.Errorf("HumanFormat = %q; the format says %q", got, human(d))
			}
		})
	}
	if checked == 0 {
		t.Fatal("the inventory has no valid number")
	}
}

func four(n int) string {
	return string([]byte{'0' + byte(n/1000%10), '0' + byte(n/100%10), '0' + byte(n/10%10), '0' + byte(n%10)})
}

func TestParseDigitsReportsWhy(t *testing.T) {
	d := aNumber(t).Digits()
	yy, mm, dd, seq := d[:2], d[2:4], d[4:6], d[6:9]
	later := bornLater(d)
	for _, tc := range []struct {
		name  string
		input string
		want  error
	}{
		{"empty", "", rrn.ErrInvalidLength},
		{"ten digits", d[:10], rrn.ErrInvalidLength},
		{"twelve digits", d + "1", rrn.ErrInvalidLength},
		{"trailing newline", d + "\n", rrn.ErrInvalidLength},
		{"leading space", " " + d, rrn.ErrInvalidLength},
		{"a letter", d[:10] + "x", rrn.ErrInvalidCharacters},
		{"a byte that is not text", "\xff" + d[1:], rrn.ErrInvalidCharacters},
		{"a digit that is not ASCII takes three bytes", "７" + d[1:], rrn.ErrInvalidLength},
		{"a wrong check digit", wrongCheck(d), rrn.ErrInvalidChecksum},
		{"impossible month 13", craft(yy+"13"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 19", craft(yy+"19"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 33", craft(yy+"33"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 39", craft(yy+"39"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 53", craft(yy+"53"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 59", craft(yy+"59"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 73", craft(yy+"73"+dd+seq, later), rrn.ErrInvalidMonth},
		{"impossible month 99", craft(yy+"99"+dd+seq, later), rrn.ErrInvalidMonth},
		{"30 February", craft(yy+"02"+"30"+seq, later), rrn.ErrInvalidDate},
		{"31 April", craft(yy+"04"+"31"+seq, later), rrn.ErrInvalidDate},
		// 1900 is not a leap year. The number is one the register never assigns.
		{"29 February 1900", craft("000229"+seq, false), rrn.ErrInvalidDate},
		{"day 0", craft(yy+mm+"00"+seq, later), rrn.ErrInvalidDate},
		{"sequence 0", craft(yy+mm+dd+"000", later), rrn.ErrSequenceOutOfRange},
		{"sequence 999", craft(yy+mm+dd+"999", later), rrn.ErrSequenceOutOfRange},
		// The order of the checks: length, characters, checksum, month, date, sequence.
		{"a letter in a longer text", d[:10] + "x\n", rrn.ErrInvalidLength},
		{"a letter and a wrong check digit", d[:9] + "xx", rrn.ErrInvalidCharacters},
		{"a wrong check digit and an impossible month", yy + "13" + dd + seq + "00", rrn.ErrInvalidChecksum},
		{"an impossible month and sequence 0", craft(yy+"13"+dd+"000", later), rrn.ErrInvalidMonth},
		{"an impossible date and sequence 0", craft(yy+"02"+"30"+"000", later), rrn.ErrInvalidDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The error is the sentinel itself, so nothing can be appended to
			// its fixed message. The failure names the sentinel, never the
			// error.
			n, err := rrn.ParseDigits(tc.input)
			if err != tc.want {
				t.Fatalf("ParseDigits gave an error that is not %v itself", tc.want)
			}
			if !n.IsZero() {
				t.Error("an error came with a number")
			}
			if rrn.ValidDigits(tc.input) {
				t.Error("ValidDigits is true")
			}
		})
	}
	// A bisnummer with a known month and a day above 31 is no number, in
	// both bands: the month digits 21 to 32 and 41 to 52 are January to
	// December. With an unknown month, 00, 20, 40 or 60, any day digits from
	// 00 to 99 are a number's, as the security guide says.
	for _, first := range []int{20, 40} {
		for month := first + 1; month <= first+12; month++ {
			for _, day := range []int{32, 62, 99} {
				if _, err := rrn.ParseDigits(craft(yy+two(month)+two(day)+seq, later)); err != rrn.ErrInvalidDate {
					t.Errorf("a bisnummer of month digits %d with day digits %d: ParseDigits gave an error that is not rrn.ErrInvalidDate itself", month, day)
				}
			}
		}
	}
	for _, month := range []int{0, 20, 40, 60} {
		for day := 0; day < 100; day++ {
			if _, err := rrn.ParseDigits(craft(yy+two(month)+two(day)+seq, later)); err != nil {
				t.Fatalf("month digits %d with day digits %d is no number", month, day)
			}
		}
	}

	// 29 February is a date in 2096, with the 2000s check digits.
	if _, err := rrn.ParseDigits(craft("960229"+seq, true)); err != nil {
		t.Error("29 February 2096 is no number")
	}
	inv := loadInventory(t)
	for _, key := range inventoryKeys(t, inv) {
		if s := inv.Numbers[key]; s.IsValid == "valid" {
			if !rrn.ValidDigits(s.Value) {
				t.Errorf("%s: ValidDigits is false", key)
			}
		}
	}
}

func TestClean(t *testing.T) {
	d := aNumber(t).Digits()
	const other = rrn.CleanMode(9)
	for i, tc := range []struct {
		input string
		mode  rrn.CleanMode
		want  string
	}{
		{human(d), rrn.Separators, d},
		{spaced(d), rrn.Separators, d},
		{d, rrn.Separators, d},
		{"71_03_08", rrn.Separators, "71_03_08"},
		{"abc", rrn.Separators, "abc"},
		{"", rrn.Separators, ""},
		{"...", rrn.Separators, ""},
		// PHP's default leaves a tab.
		{d[:10] + "\t" + d[10:], rrn.Separators, d[:10] + "\t" + d[10:]},
		{human(d), rrn.NonDigits, d},
		{"71a03b", rrn.NonDigits, "7103"},
		{"71\t03", rrn.NonDigits, "7103"},
		{"71é03", rrn.NonDigits, "7103"},
		{"７103", rrn.NonDigits, "103"},
		{human(d), other, human(d)},
	} {
		if got := rrn.Clean(tc.input, tc.mode); got != tc.want {
			t.Errorf("Clean, case %d: not what the guide describes", i)
		}
	}
}

func TestFormat(t *testing.T) {
	d := aNumber(t).Digits()
	f := pick(t, keyWoman).Value
	for i, tc := range []struct{ input, want string }{
		{d, human(d)},
		{f, human(f)},
		// It does not check the check digits, as PHP does not.
		{wrongCheck(d), human(wrongCheck(d))},
		{"abcdefghijk", "abcdefghijk"},
		{"", ""},
		{d[:10], d[:10]},
		{d + "1", d + "1"},
		{human(d), human(d)},
		// PHP drops the newline and formats the number. Go returns the text.
		{d + "\n", d + "\n"},
	} {
		if got := rrn.Format(tc.input); got != tc.want {
			t.Errorf("Format, case %d: not what the guide describes", i)
		}
	}
}

func TestParseRemovesSeparators(t *testing.T) {
	n := aNumber(t)
	d, h := n.Digits(), n.HumanFormat()
	got, err := rrn.Parse(h)
	if err != nil {
		t.Fatal("Parse of the human form failed")
	}
	if got != n {
		t.Error("Parse gave another number")
	}
	for i, input := range []string{d, spaced(d), d[:4] + "." + d[4:]} {
		if !rrn.Valid(input) {
			t.Errorf("Valid, case %d, is false", i)
		}
	}
	// PHP's default leaves a tab, so the number is not 11 digits long.
	if rrn.Valid(d[:10] + "\t" + d[10:]) {
		t.Error("Valid removed a tab")
	}
	// Another cleaning is Clean followed by ParseDigits.
	fromJunk, err := rrn.ParseDigits(rrn.Clean(d[:2]+"a"+d[2:4]+"b"+d[4:], rrn.NonDigits))
	if err != nil || fromJunk != n {
		t.Error("Clean with NonDigits then ParseDigits, among letters: not the number")
	}
	cleaned, err := rrn.ParseDigits(rrn.Clean(d[:2]+"\t"+d[2:4]+"\t"+d[4:6]+"\t"+d[6:], rrn.NonDigits))
	if err != nil || cleaned != n {
		t.Error("Clean with NonDigits then ParseDigits, among tabs: not the number")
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
		{"unknown kind", rrn.BornOn(2093, time.March, 8), 997, 3, rrn.ErrInvalidKind},
		{"year 0", rrn.BornOn(0, time.January, 1), 997, k, rrn.ErrYearOutOfRange},
		{"year 2100", rrn.BornOn(2100, time.January, 1), 997, k, rrn.ErrYearOutOfRange},
		{"29 February 2093", rrn.BornOn(2093, time.February, 29), 997, k, rrn.ErrInvalidDate},
		{"31 April", rrn.BornOn(2093, time.April, 31), 997, k, rrn.ErrInvalidDate},
		{"day 0", rrn.BornOn(2093, time.March, 0), 997, k, rrn.ErrInvalidDate},
		{"month 13", rrn.BornOn(2093, 13, 1), 997, k, rrn.ErrInvalidDate},
		{"month 0", rrn.BornOn(2093, 0, 1), 997, k, rrn.ErrInvalidDate},
		{"day digits 100", rrn.BornInYear(2093, 100), 997, k, rrn.ErrInvalidDate},
		{"day digits -1", rrn.BornInYear(2093, -1), 997, k, rrn.ErrInvalidDate},
		{"sequence 0", rrn.BornOn(2093, time.March, 8), 0, k, rrn.ErrSequenceOutOfRange},
		{"sequence 999", rrn.BornOn(2093, time.March, 8), 999, k, rrn.ErrSequenceOutOfRange},
		{"sequence 1000", rrn.BornOn(2093, time.March, 8), 1000, k, rrn.ErrSequenceOutOfRange},
		{"sequence -1", rrn.BornOn(2093, time.March, 8), -1, k, rrn.ErrSequenceOutOfRange},
		// The order: kind, year, date, sequence.
		{"unknown kind and bad year", rrn.BornOn(2100, time.March, 8), 997, 7, rrn.ErrInvalidKind},
		{"bad year and bad date", rrn.BornOn(2100, time.February, 30), 997, k, rrn.ErrYearOutOfRange},
		{"bad date and bad sequence", rrn.BornOn(2093, time.February, 30), 0, k, rrn.ErrInvalidDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each gives the sentinel itself, so nothing can be appended to
			// its fixed message. The failure names the sentinel, never the
			// error.
			n, err := rrn.Create(tc.birth, tc.seq, tc.kind)
			if err != tc.want {
				t.Fatalf("Create gave an error that is not %v itself", tc.want)
			}
			if !n.IsZero() {
				t.Error("an error came with a number")
			}
			if _, err := rrn.ComputeCheckDigits(tc.birth, tc.seq, tc.kind); err != tc.want {
				t.Errorf("ComputeCheckDigits gave an error that is not %v itself", tc.want)
			}
		})
	}
	// For the same inputs PHP makes a number (often one its own isValid
	// rejects, or one that reads back as another century) or throws. Those
	// outcomes are in the shared fixtures, in the create group.
}

// TestEveryCreatedNumberParses: whatever Create accepts is a number
// ParseDigits accepts, and the birthday reads back. Only birthdays in the
// 2090s are tried: a number for a past birthday may be somebody's. The 1900s
// check digits are covered inside the package, on numbers the register never
// assigns.
func TestEveryCreatedNumberParses(t *testing.T) {
	kinds := []rrn.Kind{rrn.KindRijksregisternummer, rrn.KindBisnummerUnknownGender, rrn.KindBisnummerKnownGender, rrn.KindSelfAssigned}
	// Complete birthdays, every month and sequences from the bottom to the top.
	// A failure names the case by its number: the parts of a number are not
	// printed.
	i := 0
	for year := 2090; year <= 2099; year++ {
		for month := time.January; month <= time.December; month++ {
			for _, kind := range kinds {
				for _, seq := range []int{1, 486, 998} {
					i++
					birth := rrn.BornOn(year, month, 28)
					n, err := rrn.Create(birth, seq, kind)
					if err != nil {
						t.Fatalf("Create of complete birthday %d failed", i)
					}
					if _, err := rrn.ParseDigits(n.Digits()); err != nil {
						t.Fatalf("Create of complete birthday %d gave a number ParseDigits rejects", i)
					}
					if got := n.SequenceNumber(); got != seq {
						t.Fatalf("the number of complete birthday %d does not read back its sequence", i)
					}
					if y, _ := n.BirthYear(); y != year {
						t.Fatalf("the number of complete birthday %d does not read back its year", i)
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
					i++
					n, err := rrn.Create(rrn.BornInYear(year, day), seq, kind)
					if err != nil {
						t.Fatalf("Create of a birthday without a month, case %d, failed", i)
					}
					if _, err := rrn.ParseDigits(n.Digits()); err != nil {
						t.Fatalf("Create of a birthday without a month, case %d, gave a number ParseDigits rejects", i)
					}
					if y, known := n.BirthYear(); !known || y != year {
						t.Fatalf("the number of a birthday without a month, case %d, does not read back its year", i)
					}
					if n.IsKnownBirthday() {
						t.Fatal("a number with an unknown month knows its birthday")
					}
				}
			}
		}
	}
	// 29 February reads back as 29 February in 2096, a leap year.
	leap, err := rrn.Create(rrn.BornOn(2096, time.February, 29), 998, rrn.KindRijksregisternummer)
	if err != nil {
		t.Fatal("Create of 29 February 2096 failed")
	}
	if d, known := leap.Birthday(); !known || d.String() != "2096-02-29" {
		t.Errorf("Birthday = %v, %v; want 2096-02-29", d, known)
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
		key  string
		kind rrn.Kind
		php  int
	}{
		{keyMale, rrn.KindRijksregisternummer, 1},
		{keyBisUnknown, rrn.KindBisnummerUnknownGender, 2},
		{keyBisKnown, rrn.KindBisnummerKnownGender, 4},
		{keySelf, rrn.KindSelfAssigned, 5},
	} {
		if int(tc.kind) != tc.php {
			t.Errorf("kind %d: PHP's constant is %d", tc.kind, tc.php)
		}
		if got := parseNumber(t, pick(t, tc.key).Value).Kind(); got != tc.kind {
			t.Errorf("%s: Kind = %d, PHP's getType gives %d", tc.key, got, tc.php)
		}
	}
	if (rrn.Kind(3)).String() != "Kind(3)" || rrn.KindSelfAssigned.String() != "self-assigned number" {
		t.Error("Kind.String")
	}
	if rrn.GenderMale.String() != "M" || rrn.GenderFemale.String() != "F" || rrn.GenderUnknown.String() != "" {
		t.Error("Gender.String is not PHP's getGender value")
	}
}

func TestTextAndJSON(t *testing.T) {
	type order struct {
		Ref rrn.Number `json:"ref"`
	}
	n := aNumber(t)
	d, h := n.Digits(), n.HumanFormat()
	data, err := json.Marshal(order{Ref: n})
	if err != nil {
		t.Fatal("json.Marshal of a number failed")
	}
	if string(data) != `{"ref":"`+h+`"}` {
		t.Error("json.Marshal is not what the guide describes")
	}

	// The zero value is written as an empty string, which reads back as zero.
	zero, err := json.Marshal(order{})
	if err != nil {
		t.Fatal("json.Marshal of the zero value failed")
	}
	if string(zero) != `{"ref":""}` {
		t.Fatal("json.Marshal of the zero value is not what the guide describes")
	}
	var cleared order
	if err := json.Unmarshal(zero, &cleared); err != nil || !cleared.Ref.IsZero() {
		t.Fatal("an empty string did not decode to the zero value")
	}

	// Both forms decode, with separators or without.
	for i, raw := range []string{`{"ref":"` + h + `"}`, `{"ref":"` + d + `"}`, `{"ref":"` + spaced(d) + `"}`} {
		var got order
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatalf("json.Unmarshal, case %d, failed", i)
		}
		if got.Ref != n {
			t.Errorf("json.Unmarshal, case %d, gave another number", i)
		}
	}

	// A JSON null leaves the field as it was: nothing is read into it, where
	// an empty string gives the zero value.
	filled := order{Ref: n}
	if err := json.Unmarshal([]byte(`{"ref":null}`), &filled); err != nil || filled.Ref != n {
		t.Error("a JSON null changed the field")
	}

	// A failed UnmarshalText leaves the variable as it was.
	keep := n
	for i, bad := range [][]byte{[]byte("nope"), []byte(wrongCheck(d)), []byte(" " + d + "\n")} {
		if err := keep.UnmarshalText(bad); err == nil {
			t.Errorf("UnmarshalText, case %d, succeeded", i)
		}
		if keep != n {
			t.Errorf("UnmarshalText, case %d, changed the number", i)
		}
	}
}

func TestSQL(t *testing.T) {
	n := aNumber(t)
	d, h := n.Digits(), n.HumanFormat()
	if value, err := n.Value(); err != nil || value != d {
		t.Error("Value() is not the digits")
	}
	if value, err := (rrn.Number{}).Value(); err != nil || value != nil {
		t.Error("the zero value's Value() is not nil")
	}

	var got rrn.Number
	for i, src := range []any{d, []byte(h), []byte(d)} {
		if err := got.Scan(src); err != nil || got != n {
			t.Errorf("Scan, case %d, did not give the number", i)
		}
	}
	if err := got.Scan(nil); err != nil || !got.IsZero() {
		t.Error("Scan of nil did not give the zero value")
	}
	// An empty column never turns into NULL by a read and a write: it is
	// rrn.ErrInvalidLength, as it is through Parse.
	for _, src := range []any{"", []byte{}, []byte(nil)} {
		keep := n
		if err := keep.Scan(src); err != rrn.ErrInvalidLength {
			t.Errorf("Scan of an empty %T is not rrn.ErrInvalidLength", src)
		}
		if keep != n {
			t.Errorf("Scan of an empty %T changed the number", src)
		}
	}
	// A column of spaces, as text and as bytes, a number with a wrong check
	// digit, an int and a bool are refused, each with its own error and nothing
	// appended: the sentinel itself, or the error that names the kind. The
	// number is left as it was. The failure names the case only: a column can
	// hold a number.
	for _, c := range []struct {
		name string
		src  any
		want error
		text string
	}{
		{"a column of spaces", "   ", rrn.ErrInvalidLength, ""},
		{"a byte column of spaces", []byte("   "), rrn.ErrInvalidLength, ""},
		{"a wrong check digit", wrongCheck(d), rrn.ErrInvalidChecksum, ""},
		{"an int column", 123456789, nil, "rrn: cannot scan a int into Number"},
		{"a bool column", true, nil, "rrn: cannot scan a bool into Number"},
	} {
		keep := n
		err := keep.Scan(c.src)
		if (c.want != nil && err != c.want) || (c.text != "" && (err == nil || err.Error() != c.text)) {
			t.Errorf("Scan of %s did not give the error the guide describes", c.name)
		}
		if keep != n {
			t.Errorf("Scan of %s changed the number", c.name)
		}
	}
}

// mustParseOf is what MustParse gives for text, and false when it panicked:
// a panic can name what it was given, so the test never lets it through.
func mustParseOf(text string) (n rrn.Number, ok bool) {
	defer func() {
		if recover() != nil {
			n, ok = rrn.Number{}, false
		}
	}()
	n, ok = rrn.MustParse(text), true
	return n, ok
}

func TestMustParse(t *testing.T) {
	n := aNumber(t)
	if got, ok := mustParseOf(n.HumanFormat()); !ok || got != n {
		t.Error("MustParse did not give the number Parse accepts")
	}
	// The panic value is a string: a fixed prefix and the message of the
	// error Parse gives. It is held to what Parse gives and, on its own, to
	// the messages written here, which carry nothing of the input: a Parse
	// that echoed its input would pass the first check alone.
	for _, c := range []struct{ input, message string }{
		{wrongCheck(n.Digits()), "rrn.MustParse: rrn: check digits do not match"},
		{"", "rrn.MustParse: rrn: not 11 digits"},
		{"not a number", "rrn.MustParse: rrn: not 11 digits"},
	} {
		_, want := rrn.Parse(c.input)
		func() {
			defer func() {
				r := recover()
				message, ok := r.(string)
				if !ok || message != "rrn.MustParse: "+want.Error() {
					t.Error("the panic value is not the fixed prefix and the error's message")
				}
				if message != c.message {
					t.Error("the panic value is not the message written in the test")
				}
			}()
			rrn.MustParse(c.input)
		}()
	}
}

// TestEmptyInputGivesTheSentinelItself holds the contract of the security
// guide for an empty string: Parse and ParseDigits give rrn.ErrInvalidLength
// itself, and not an error that wraps it. TestSQL holds it for Scan.
func TestEmptyInputGivesTheSentinelItself(t *testing.T) {
	for _, c := range []struct {
		name string
		call func(string) (rrn.Number, error)
	}{{"Parse", rrn.Parse}, {"ParseDigits", rrn.ParseDigits}} {
		if _, err := c.call(""); err != rrn.ErrInvalidLength {
			t.Errorf("%s of an empty string is not rrn.ErrInvalidLength itself", c.name)
		}
	}
}

func TestParsingAllocatesNothing(t *testing.T) {
	n := aNumber(t)
	d, h := n.Digits(), n.HumanFormat()
	long := make([]byte, 8<<20)
	for i := range long {
		long[i] = '7'
	}
	longString := string(long)
	digitsBytes, humanBytes := []byte(d), []byte(h)
	// Scan takes an any, and putting a slice in an interface allocates in the
	// caller. Box the value once, outside the measured code.
	var boxed any = humanBytes

	allocs := testing.AllocsPerRun(100, func() {
		if _, err := rrn.Parse(h); err != nil {
			t.Fatal("Parse of the human form failed")
		}
		if !rrn.ValidDigits(d) {
			t.Fatal("ValidDigits")
		}
		if err := n.UnmarshalText(digitsBytes); err != nil {
			t.Fatal("UnmarshalText of the digits failed")
		}
		if err := n.Scan(boxed); err != nil {
			t.Fatal("Scan of the bytes failed")
		}
		// A long text is rejected after its length is read.
		if _, err := rrn.Parse(longString); err != rrn.ErrInvalidLength {
			t.Fatal("a long text did not give rrn.ErrInvalidLength itself")
		}
	})
	if allocs != 0 {
		t.Errorf("parsing allocates %v times per run", allocs)
	}
}
