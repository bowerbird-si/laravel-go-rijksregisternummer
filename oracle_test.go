package rrn_test

import (
	"fmt"
	"strings"
	"time"
	"unicode"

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

// laterFormula reports whether check is what the formula for a person born in
// 2000 or later gives for the first nine digits: 97 minus the remainder of
// the first nine digits plus 2,000,000,000, modulo 97. The sum is worked out
// in uint32, as the package does: in a native int it overflows where int is
// 32 bits wide, and the oracle then disagrees with the fixtures.
func laterFormula(base, check int) bool {
	return uint32(check) == 97-(uint32(base)+2_000_000_000)%97
}

func bornLater(d string) bool {
	return laterFormula(atoi(d[0:9]), atoi(d[9:11]))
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
	later := laterFormula(base, check)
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

// createOracle is what PHP's create makes of these inputs, whatever they
// are. An unknown year (0) uses the 1900 formula.
func createOracle(year, month, day, sequence, kind int, monthUnknown bool) string {
	if monthUnknown {
		month = 0
	}
	return phpCreate(fmt.Sprintf("%04d-%02d-%02d", year, month, day), sequence, kind)
}

// phpInt is (int) on a piece of a string, as PHP reads it: a run of digits at
// the start, with an optional sign; else 0.
func phpInt(text string) int {
	text = strings.TrimLeftFunc(text, unicode.IsSpace)
	sign := 1
	switch {
	case strings.HasPrefix(text, "-"):
		sign, text = -1, text[1:]
	case strings.HasPrefix(text, "+"):
		text = text[1:]
	}
	end := 0
	for end < len(text) && isDigit(text[end]) {
		end++
	}
	if end == 0 {
		return 0
	}
	return sign * atoi(text[:end])
}

// padded writes n with zeros in front until it is width characters long.
func padded(n, width int) string {
	return fmt.Sprintf("%0*d", width, n)
}

// phpCreate is what PHP's RijksregisternummerHelper::create() returns for a
// birthday, a sequence and a kind, as the fixtures' owner works it out. PHP
// reads the birthday by character position: the year is the first four
// characters, the month the sixth and seventh, the day the ninth and tenth.
// The year digits of the number are the third and fourth character. The check
// digits use the 1900 base, with 2,000,000 added for a year of 2000 or later,
// and PHP makes a number of any sequence, of four digits too.
func phpCreate(birthday string, sequence, kind int) string {
	piece := func(from, to int) int {
		if from >= len(birthday) {
			return 0
		}
		if to > len(birthday) {
			to = len(birthday)
		}
		return phpInt(birthday[from:to])
	}
	offset, known := kindOffset(kind)
	if !known {
		return ""
	}
	year, month, day := piece(0, 4), piece(5, 7)+offset, piece(8, 10)
	// In int64, as PHP's integers are: the sum exceeds a 32-bit int.
	number := int64(year%100)*10_000 + int64(month)*100 + int64(day)
	if year >= 2000 {
		number += 2_000_000
	}
	number = number*1_000 + int64(sequence)
	return padded(piece(2, 4), 2) + padded(month, 2) + padded(day, 2) + padded(sequence, 3) + padded(int(97-number%97), 2)
}
