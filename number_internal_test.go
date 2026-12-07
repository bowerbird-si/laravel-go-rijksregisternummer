package rrn

import "testing"

// digitsOf builds a number from its digits without validation, for a number
// that ParseDigits rejects on purpose.
func digitsOf(firstNine string, born2000 bool) Number {
	var n Number
	copy(n.digits[:9], firstNine)
	check := checkOf(n.firstNine(), born2000)
	n.digits[9], n.digits[10] = byte('0'+check/10), byte('0'+check%10)
	return n
}

// The register never assigns sequence 999, so a number with it is nobody's.
// It is the only safe way to reach the branch where the year is unknown:
// every valid number with an unknown birth year may be a real person's.
func TestUnknownYearReadsBackAsUnknown(t *testing.T) {
	for _, born2000 := range []bool{false, true} {
		// Year digits 00 and month digits 00: PHP reads the year as unknown.
		n := digitsOf("000000999", born2000)
		if n.born2000() != born2000 {
			t.Errorf("born2000() = %v, want %v", n.born2000(), born2000)
		}
		if year, known := n.BirthYear(); known || year != 0 {
			t.Errorf("BirthYear = %d, %v; PHP gives null for year 00 with an unknown month", year, known)
		}
		if d, ok := n.Birthday(); ok || d != (Date{}) {
			t.Errorf("Birthday = %v, %v; want unknown", d, ok)
		}
		if m, ok := n.BirthMonth(); ok || m != 0 {
			t.Errorf("BirthMonth = %d, %v; want unknown", m, ok)
		}
		if d, ok := n.BirthDayOfMonth(); ok || d != 0 {
			t.Errorf("BirthDayOfMonth = %d, %v; want unknown", d, ok)
		}
		if n.IsKnownBirthday() {
			t.Error("IsKnownBirthday for an unknown birthday")
		}
		if n.birthYear() != map[bool]int{false: 1900, true: 2000}[born2000] {
			t.Errorf("birthYear = %d", n.birthYear())
		}
		if _, err := ParseDigits(n.Digits()); !is(err, ErrSequenceOutOfRange) {
			t.Errorf("ParseDigits of a sequence-999 number: %v", err)
		}
	}

	// Year digits 00 with month digits 20 (a bisnummer whose month is
	// unknown): the year is unknown too, as PHP reads it.
	n := digitsOf("002000999", false)
	if year, known := n.BirthYear(); known || year != 0 {
		t.Errorf("BirthYear = %d, %v; PHP gives null", year, known)
	}
	// Year digits 00 with a known month: the year is 1900, or 2000 with the
	// other check digits.
	for born2000, want := range map[bool]int{false: 1900, true: 2000} {
		n := digitsOf("000100999", born2000)
		if year, known := n.BirthYear(); !known || year != want {
			t.Errorf("BirthYear = %d, %v; want %d, true", year, known, want)
		}
	}
}

// BornUnknown is the same birthday as BornInYear with the year 1900: PHP's
// create('0000-00-DD', …) and create('1900-00-DD', …) give the same number.
// The birthdays are compared as they are, not through Create: the register
// gives numbers for an unknown birth date, so no such number is made up here.
func TestBornUnknownIsThe1900Base(t *testing.T) {
	for _, day := range []int{0, 37, 99} {
		if BornUnknown(day) != BornInYear(1900, day) { // privacy-scan: makes no number, 2 calls: birthdays compared as values
			t.Errorf("the two birthdays differ for day digits %d", day)
		}
	}
	// It rejects what the others reject.
	if _, err := Create(BornUnknown(100), 997, KindRijksregisternummer); !is(err, ErrInvalidDate) { // privacy-scan: makes no number, 1 call: day digits 100 are refused with ErrInvalidDate
		t.Errorf("day digits 100: %v", err)
	}
}

// The century comes from the check digits, and the two formulas never agree.
func TestCenturyComesFromTheCheckDigits(t *testing.T) {
	var differ, samples int
	for part := uint32(0); part < 200000; part += 997 {
		samples++
		if checkOf(part, false) == checkOf(part, true) {
			differ++
		}
	}
	if differ != 0 {
		t.Errorf("%d of %d first-nine values have equal check digits under both formulas", differ, samples)
	}
	// 2 000 000 000 mod 97 is 68, so the 2000s check is 68 less, around the
	// corner, than the 1900s check.
	if got := checkOf(0, false) - checkOf(0, true); got != 68 {
		t.Errorf("difference at 0 = %d, want 68", got)
	}
}

func is(err, want error) bool {
	return err == want
}
