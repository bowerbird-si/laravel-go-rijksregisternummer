package rrn

// Provenance: the logic of this file is translated from
// setbased/rijksregisternummer 1.6.1 (RijksregisternummerHelper::clean, format
// and isValid, and the Rijksregisternummer constructor,
// https://github.com/SetBased/php-rijksregisternummer), MIT licence. See
// NOTICE.

import (
	"database/sql"
	"database/sql/driver"
	"encoding"
	"fmt"
	"log/slog"
	"reflect"
)

// text is what Clean and the parsers read: a string, or the bytes of
// UnmarshalText and Scan, without copying them to a string first.
type text interface {
	~string | ~[]byte
}

// CleanMode says which characters Clean removes. It is the typed form of the
// $formattingCharacters pattern of PHP's clean.
type CleanMode uint8

const (
	// Separators removes '.', '-' and the space, wherever they are in the text.
	// It is PHP's default, '/[\.\-\ ]/'. Other whitespace stays.
	Separators CleanMode = iota
	// NonDigits removes every byte that is not an ASCII digit 0 to 9. It is
	// PHP's '/\D/', byte by byte.
	NonDigits
)

// Clean returns s without the characters that mode removes. PHP:
// RijksregisternummerHelper::clean($v, $formattingCharacters). PHP also takes
// null, which it cleans to "". A mode other than the two declared removes
// nothing, where PHP returns "" for a pattern it cannot compile.
func Clean(s string, mode CleanMode) string {
	return clean(s, mode)
}

func clean[T text](s T, mode CleanMode) T {
	switch mode {
	case Separators:
		return strip(s, isSeparator)
	case NonDigits:
		return strip(s, func(b byte) bool { return !isDigit(b) })
	}
	return s
}

func isSeparator(b byte) bool {
	return b == '.' || b == '-' || b == ' '
}

// strip returns s without the bytes that drop selects. It returns s itself
// when there is nothing to remove.
func strip[T text](s T, drop func(byte) bool) T {
	first := 0
	for first < len(s) && !drop(s[first]) {
		first++
	}
	if first == len(s) {
		return s
	}
	// The buffer is as long as the bytes that stay, not as long as s.
	kept := first
	for i := first; i < len(s); i++ {
		if !drop(s[i]) {
			kept++
		}
	}
	out := make([]byte, 0, kept)
	out = append(out, s[:first]...)
	for i := first; i < len(s); i++ {
		if !drop(s[i]) {
			out = append(out, s[i])
		}
	}
	return T(out)
}

// Format returns s as yy.mm.dd-nnn.cc when s is exactly 11 ASCII digits, and
// s unchanged otherwise. It does not check the check digits. PHP:
// RijksregisternummerHelper::format. PHP also takes null.
//
// PHP accepts one trailing newline and drops it; Format returns such a text
// unchanged.
func Format(s string) string {
	if !elevenDigits(s) {
		return s
	}
	return s[:2] + "." + s[2:4] + "." + s[4:6] + "-" + s[6:9] + "." + s[9:]
}

// Parse removes the separators from s and returns the number it holds. PHP:
// new Rijksregisternummer($v). For another cleaning, use
// ParseDigits(Clean(s, mode)).
//
// The errors are those of ParseDigits.
func Parse(s string) (Number, error) {
	return parse(s)
}

// ParseDigits returns the number in s, which must be exactly 11 ASCII digits
// that make a valid number. PHP: RijksregisternummerHelper::isValid, which
// takes a number that was cleaned already, followed by the constructor.
//
// The errors, in this order: ErrInvalidLength, ErrInvalidCharacters,
// ErrInvalidChecksum, ErrInvalidMonth (PHP throws for it), ErrInvalidDate,
// ErrSequenceOutOfRange.
func ParseDigits(s string) (Number, error) {
	return parseDigits(s)
}

// Valid reports whether Parse accepts s.
func Valid(s string) bool {
	_, err := Parse(s)
	return err == nil
}

// ValidDigits reports whether ParseDigits accepts s. PHP:
// RijksregisternummerHelper::isValid, which throws for an impossible month and
// accepts one trailing newline.
func ValidDigits(s string) bool {
	_, err := ParseDigits(s)
	return err == nil
}

// MustParse calls Parse and panics if it fails. The panic message names the
// error and never s. Use it in tests and examples.
func MustParse(s string) Number {
	n, err := Parse(s)
	if err != nil {
		panic("rrn.MustParse: " + err.Error())
	}
	return n
}

// parse is Parse, for text. It keeps the bytes that are not separators in a
// fixed buffer, so a number never allocates.
func parse[T text](s T) (Number, error) {
	var kept [11]byte
	n := 0
	for i := 0; i < len(s); i++ {
		if isSeparator(s[i]) {
			continue
		}
		if n == len(kept) {
			return Number{}, ErrInvalidLength
		}
		kept[n] = s[i]
		n++
	}
	if n != len(kept) {
		return Number{}, ErrInvalidLength
	}
	return validate(kept)
}

// parseDigits is ParseDigits, for text.
func parseDigits[T text](s T) (Number, error) {
	if len(s) != 11 {
		return Number{}, ErrInvalidLength
	}
	var digits [11]byte
	copy(digits[:], s)
	return validate(digits)
}

// validate checks 11 bytes and returns the number they make.
func validate(digits [11]byte) (Number, error) {
	for _, b := range digits {
		if !isDigit(b) {
			return Number{}, ErrInvalidCharacters
		}
	}
	n := Number{digits: digits}

	// The check digits come first, as in PHP: they decide the century.
	if check := n.CheckDigits(); check != checkOf(n.firstNine(), false) && check != checkOf(n.firstNine(), true) {
		return Number{}, ErrInvalidChecksum
	}
	if month := n.month(); !knownMonth(month) {
		return Number{}, ErrInvalidMonth
	}
	// Month digits 00, 20, 40 and 60 mean an unknown birthday, and any day
	// digits go with them.
	if born := n.birthMonth(); born != 0 && !calendarDate(n.birthYear(), born, n.field(4, 6)) {
		return Number{}, ErrInvalidDate
	}
	if sequence := n.SequenceNumber(); sequence < 1 || sequence > 998 {
		return Number{}, ErrSequenceOutOfRange
	}
	return n, nil
}

// knownMonth reports whether month digits are 0-12, 20-32, 40-52 or 60-72.
func knownMonth(month int) bool {
	return month <= 12 || 20 <= month && month <= 32 || 40 <= month && month <= 52 || 60 <= month && month <= 72
}

// century is what the 2000s formula adds to the first nine digits. The sum,
// up to 2,999,999,999, fits in a uint32 and not in an int32: so firstNine is
// a uint32, and the sum does not wrap.
const century = 2000000000

// checkOf returns the check digits of the first nine digits of a number: 97
// minus their remainder modulo 97, which is 97 itself for a remainder of 0.
// With born2000 set, century is added first. PHP's computeCheckDigits and
// isValid use both.
func checkOf(firstNine uint32, born2000 bool) int {
	if born2000 {
		return int(97 - (firstNine+century)%97)
	}
	return int(97 - firstNine%97)
}

// elevenDigits reports whether s is exactly 11 ASCII digits.
func elevenDigits(s string) bool {
	if len(s) != 11 {
		return false
	}
	for i := range 11 {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

// calendarDate reports whether year, month and day are a real date, as PHP's
// checkdate does.
func calendarDate(year, month, day int) bool {
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	if day <= 28 {
		return true
	}
	return day <= daysIn(month, year)
}

// daysIn is the number of days of a month, with February 29 in a leap year.
func daysIn(month, year int) int {
	switch month {
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// AppendText implements encoding.TextAppender. It appends the HumanFormat
// form, and nothing for the zero value.
func (n Number) AppendText(b []byte) ([]byte, error) {
	if n.IsZero() {
		return b, nil
	}
	d := n.digits
	b = append(b, d[0:2]...)
	b = append(b, '.')
	b = append(b, d[2:4]...)
	b = append(b, '.')
	b = append(b, d[4:6]...)
	b = append(b, '-')
	b = append(b, d[6:9]...)
	b = append(b, '.')
	return append(b, d[9:11]...), nil
}

// MarshalText implements encoding.TextMarshaler with the HumanFormat form,
// yy.mm.dd-nnn.cc, or empty text for the zero value. JSON and form data
// therefore carry the number: a Number in a response is a decision to send
// personal data.
func (n Number) MarshalText() ([]byte, error) {
	return n.AppendText(make([]byte, 0, 15))
}

// UnmarshalText implements encoding.TextUnmarshaler. Empty text gives the zero
// value, so the zero value reads back. Anything else is read by Parse: the
// yy.mm.dd-nnn.cc form and the 11 digits both decode. On an error, n is left
// as it was.
func (n *Number) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*n = Number{}
		return nil
	}
	parsed, err := parse(text)
	if err != nil {
		return err
	}
	*n = parsed
	return nil
}

// Value implements database/sql/driver.Valuer with the 11 digits, which fit a
// CHAR(11) column. The zero value is NULL.
func (n Number) Value() (driver.Value, error) {
	if n.IsZero() {
		return nil, nil
	}
	return n.Digits(), nil
}

// Scan implements database/sql.Scanner. NULL gives the zero value. A string or
// bytes are read by Parse, so an empty column is ErrInvalidLength and never
// becomes NULL after a read and a write. A value of any other type is an
// error that names the kind of the value, never the value. On an error, n is
// left as it was.
func (n *Number) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*n = Number{}
		return nil
	case string:
		return scanInto(n, v)
	case []byte:
		return scanInto(n, v)
	default:
		return fmt.Errorf("rrn: cannot scan a %s into Number", reflect.ValueOf(src).Kind())
	}
}

// scanInto reads s into n, and leaves n as it was when s is not a number.
func scanInto[T text](n *Number, s T) error {
	parsed, err := parse(s)
	if err != nil {
		return err
	}
	*n = parsed
	return nil
}

var (
	_ encoding.TextAppender    = Number{}
	_ encoding.TextMarshaler   = Number{}
	_ encoding.TextUnmarshaler = (*Number)(nil)
	_ driver.Valuer            = Number{}
	_ sql.Scanner              = (*Number)(nil)
	_ fmt.Formatter            = Number{}
	_ slog.LogValuer           = Number{}
)
