package rrn_test

import (
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The oracle is a second reading of the register's format, written for the
// tests only and without the package. The tests compare the package's answer
// with it, so a bug in the package cannot agree with itself. It never holds a
// number of its own: every number it checks comes from the fixtures.

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func atoi(d string) int {
	n := 0
	for i := range len(d) {
		n = n*10 + int(d[i]-'0')
	}
	return n
}

func two(n int) string { return string([]byte{'0' + byte(n/10%10), '0' + byte(n%10)}) }

func three(n int) string {
	return string([]byte{'0' + byte(n/100%10), '0' + byte(n/10%10), '0' + byte(n%10)})
}

// bornLater reports whether the check digits use the formula for a person born
// in 2000 or later: 97 minus the remainder of the first nine digits plus
// 2,000,000,000, modulo 97.
func bornLater(d string) bool {
	return atoi(d[9:11]) == 97-(atoi(d[0:9])+2_000_000_000)%97
}

func century(yy int, later bool) int {
	if later {
		return 2000 + yy
	}
	return 1900 + yy
}

// band is the month of birth that month digits encode: 0 when it is unknown,
// and -1 when the digits are no kind of number.
func band(mm int) int {
	switch {
	case mm <= 12:
		return mm
	case mm >= 20 && mm <= 32:
		return mm - 20
	case mm >= 40 && mm <= 52:
		return mm - 40
	case mm >= 60 && mm <= 72:
		return mm - 60
	}
	return -1
}

func realDate(year, month, day int) bool {
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	return day <= time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// formatError is the first check that 11 digits fail, in the order the package
// documents: length, characters, check digits, month, date, sequence. It is
// nil for a valid number.
func formatError(d string) error {
	if len(d) != 11 {
		return rrn.ErrInvalidLength
	}
	for i := range 11 {
		if !isDigit(d[i]) {
			return rrn.ErrInvalidCharacters
		}
	}
	yy, mm, dd := atoi(d[0:2]), atoi(d[2:4]), atoi(d[4:6])
	sequence, check, base := atoi(d[6:9]), atoi(d[9:11]), atoi(d[0:9])
	later := check == 97-(base+2_000_000_000)%97
	if !later && check != 97-base%97 {
		return rrn.ErrInvalidChecksum
	}
	month := band(mm)
	if month < 0 {
		return rrn.ErrInvalidMonth
	}
	if month > 0 && !realDate(century(yy, later), month, dd) {
		return rrn.ErrInvalidDate
	}
	if sequence < 1 || sequence > 998 {
		return rrn.ErrSequenceOutOfRange
	}
	return nil
}

// parseError is formatError for text a parser reads: ParseDigits wants exactly
// 11 bytes, Parse the digits left after the separators are removed.
func parseError(s string, cleaned bool) error {
	if cleaned {
		s = cleanOracle(s, rrn.Separators)
	}
	return formatError(s)
}

// cleanOracle is Clean, byte by byte: Separators removes dots, dashes and
// spaces; NonDigits removes every byte that is not an ASCII digit.
func cleanOracle(s string, mode rrn.CleanMode) string {
	out := make([]byte, 0, len(s))
	for i := range len(s) {
		b := s[i]
		keep := b != '.' && b != '-' && b != ' '
		if mode == rrn.NonDigits {
			keep = isDigit(b)
		}
		if keep {
			out = append(out, b)
		}
	}
	return string(out)
}

// formatOracle is Format: the human form for exactly 11 ASCII digits, and the
// text unchanged otherwise.
func formatOracle(s string) string {
	if len(s) != 11 {
		return s
	}
	for i := range 11 {
		if !isDigit(s[i]) {
			return s
		}
	}
	return s[:2] + "." + s[2:4] + "." + s[4:6] + "-" + s[6:9] + "." + s[9:]
}

// kindOffset is what a kind adds to the month digits.
func kindOffset(kind int) (int, bool) {
	switch kind {
	case 1:
		return 0, true
	case 2:
		return 20, true
	case 4:
		return 40, true
	case 5:
		return 60, true
	}
	return 0, false
}

// createError is the first check that Create fails for these inputs, in its
// documented order: kind, the zero Birth, year, date, sequence. A birthday
// that is not a date (isDate false) is the zero Birth.
func createError(isDate bool, year, month, day, sequence, kind int, monthUnknown bool) error {
	if _, known := kindOffset(kind); !known {
		return rrn.ErrInvalidKind
	}
	if !isDate {
		return rrn.ErrInvalidDate
	}
	if year < 1900 || year > 2099 {
		return rrn.ErrYearOutOfRange
	}
	if monthUnknown {
		if day < 0 || day > 99 {
			return rrn.ErrInvalidDate
		}
	} else if !realDate(year, month, day) {
		return rrn.ErrInvalidDate
	}
	if sequence < 1 || sequence > 998 {
		return rrn.ErrSequenceOutOfRange
	}
	return nil
}

// createOracle is the number Create makes for inputs that pass createError.
// An unknown year (0) uses the 1900 formula.
func createOracle(year, month, day, sequence, kind int, monthUnknown bool) string {
	offset, _ := kindOffset(kind)
	if monthUnknown {
		month = 0
	}
	first := two(year%100) + two(month+offset) + two(day) + three(sequence)
	base := atoi(first)
	if year >= 2000 {
		base += 2_000_000_000
	}
	return first + two(97-base%97)
}
