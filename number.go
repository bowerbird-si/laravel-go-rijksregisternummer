package rrn

// Provenance: the logic of this file is translated from
// setbased/rijksregisternummer 1.6.1 (the Rijksregisternummer object's
// getters, https://github.com/SetBased/php-rijksregisternummer), MIT licence.
// See NOTICE.

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"
)

// Sentinel errors, for errors.Is. None of their messages contains the input.
// Parse and ParseDigits report them in this order: ErrInvalidLength,
// ErrInvalidCharacters, ErrInvalidChecksum, ErrInvalidMonth, ErrInvalidDate,
// ErrSequenceOutOfRange.
var (
	// ErrInvalidLength reports text that is not 11 bytes long once cleaned.
	// PHP's isValid returns false.
	ErrInvalidLength = errors.New("rrn: not 11 digits")

	// ErrInvalidCharacters reports 11 bytes of which one is not an ASCII digit.
	// PHP's isValid returns false.
	ErrInvalidCharacters = errors.New("rrn: a character is not a digit")

	// ErrInvalidChecksum reports check digits that match neither formula. PHP's
	// isValid returns false.
	ErrInvalidChecksum = errors.New("rrn: check digits do not match")

	// ErrInvalidMonth reports a number whose check digits match and whose month
	// digits are outside 00-12, 20-32, 40-52 and 60-72. PHP's isValid throws.
	ErrInvalidMonth = errors.New("rrn: month digits are not a kind of number")

	// ErrInvalidDate reports a known month with a date that does not exist. For
	// Create, it also reports a date that does not exist, day digits outside
	// 0-99 for an unknown month, and the zero Birth.
	ErrInvalidDate = errors.New("rrn: impossible birth date")

	// ErrSequenceOutOfRange reports a sequence number outside 1-998.
	ErrSequenceOutOfRange = errors.New("rrn: sequence number outside 1-998")

	// ErrYearOutOfRange reports a year outside 1900-2099 given to Create.
	ErrYearOutOfRange = errors.New("rrn: birth year outside 1900-2099")

	// ErrInvalidKind reports a Kind that is not one of the four declared.
	ErrInvalidKind = errors.New("rrn: unknown kind of number")
)

// Number is a valid identification number: a rijksregisternummer, a bisnummer
// or a self-assigned number. It is the Go form of PHP's Rijksregisternummer
// object.
//
// Every Number other than the zero value is valid. The zero value means "no
// number": IsZero reports it, its getters return zero values and false, and
// HumanFormat and Digits return "".
//
// A Number compares with == and copies by value. Its methods only read it, so
// copies can be used from several goroutines at once. UnmarshalText and Scan
// write into the variable they are called on: don't run them on one variable
// from two goroutines at once.
//
// A Number is personal data. String, GoString and Format give
// xx.xx.xx-xxx.xx, so fmt prints that for a Number with every verb it hands
// to the type, and log/slog's built-in handlers log the same for a Number
// given as an attribute. fmt prints the raw bytes in a diagnostic for a verb
// that does not fit a value: Format and LogValue say where each stops.
// HumanFormat and Digits give the number, and MarshalText writes it.
type Number struct {
	digits [11]byte
}

// Kind is the kind of identification number, told by the month digits. Its
// numeric value is what PHP's getType returns.
type Kind uint8

// The four kinds of number, with PHP's constants TYPE_RIJKSREGISTERNUMMER,
// TYPE_BISNUMMER_UNKNOWN_GENDER, TYPE_BISNUMMER_KNOWN_GENDER and
// TYPE_SELF_ASSIGNED.
const (
	// KindRijksregisternummer is a rijksregisternummer: month digits 00 to 12.
	KindRijksregisternummer Kind = 1
	// KindBisnummerUnknownGender is a bisnummer whose gender is unknown: month
	// digits 20 to 32.
	KindBisnummerUnknownGender Kind = 2
	// KindBisnummerKnownGender is a bisnummer whose gender is known: month
	// digits 40 to 52.
	KindBisnummerKnownGender Kind = 4
	// KindSelfAssigned is a self-assigned number: month digits 60 to 72.
	KindSelfAssigned Kind = 5
)

// String returns the name of the kind, and "Kind(n)" for a value that is not
// one of the four.
func (k Kind) String() string {
	switch k {
	case KindRijksregisternummer:
		return "rijksregisternummer"
	case KindBisnummerUnknownGender:
		return "bisnummer with unknown gender"
	case KindBisnummerKnownGender:
		return "bisnummer with known gender"
	case KindSelfAssigned:
		return "self-assigned number"
	}
	return "Kind(" + strconv.Itoa(int(k)) + ")"
}

// Gender is the gender a number encodes. PHP's getGender returns it as a
// string.
type Gender uint8

const (
	// GenderUnknown is PHP's ''. A bisnummer with unknown gender has it.
	GenderUnknown Gender = iota
	// GenderMale is PHP's 'M': an odd sequence number.
	GenderMale
	// GenderFemale is PHP's 'F': an even sequence number.
	GenderFemale
)

// String returns PHP's getGender value: "M", "F" or "".
func (g Gender) String() string {
	switch g {
	case GenderMale:
		return "M"
	case GenderFemale:
		return "F"
	}
	return ""
}

// Date is a calendar date, as a number encodes a known birthday. It is the Go
// form of the ISO date string that PHP's getBirthday returns.
//
// Only Birthday makes a Date, from a valid number. A Date made by hand is not
// checked: String prints its fields as they are.
type Date struct {
	// Year is 1900 to 2099.
	Year int
	// Month is 1 to 12.
	Month time.Month
	// Day is 1 to 31.
	Day int
}

// String returns d as YYYY-MM-DD, the format of PHP's getBirthday.
func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// IsZero reports whether n is the zero value, Number{}.
func (n Number) IsZero() bool {
	return n == Number{}
}

// redacted is what fmt prints for a Number.
const redacted = "xx.xx.xx-xxx.xx"

// String returns xx.xx.xx-xxx.xx for a number and "" for the zero value. It
// never returns the digits, so a Number printed or logged as it is does not
// give away a person's number. A value that holds a Number, and a diagnostic
// of fmt, are printed as fmt prints them: see Format. HumanFormat has the
// number. Format and LogValue give the same.
//
// PHP's __toString and humanFormat return the number; String differs on purpose.
func (n Number) String() string {
	if n.IsZero() {
		return ""
	}
	return redacted
}

// GoString returns what %#v prints: the same as String.
func (n Number) GoString() string {
	return n.String()
}

// Format makes every verb fmt hands to the type print what String prints, so
// %d, %c, %x and the others give no digit either.
//
// fmt calls it for a Number it can reach: as a value, through a pointer, and
// in an exported field of a struct, a slice or a map, at any depth. It does
// not reach the Number, and prints its raw bytes, where a verb does not fit a
// value and it writes a diagnostic %!verb(type=value): for %p, and for %w in
// fmt.Sprintf, given to a Number, or to a value that holds the Number, is no
// error and has no pointer in it; for a verb for basic types given to a
// pointer inside a struct, a slice or a map, such as %s; and for a Number in
// an unexported field of another struct that has no Format method of its own.
// A String method alone covers %v, %s and %+v.
// An error that holds a Number prints what its Error method says with %v, %s
// and %w.
//
// When the format string is not under your control, pass n.String(): no verb
// gets behind a string.
func (n Number) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, n.String())
}

// LogValue is what log/slog logs for a Number: what String prints, with the
// built-in text handler and the built-in JSON handler, and with any handler
// that resolves a LogValuer attribute before it writes. Without it, slog
// would use MarshalText and write the number.
//
// slog calls it for a Number given as an attribute's value, a pointer
// included. A handler that does not resolve attributes decides itself what it
// writes: Resolve, String and fmt all give xx.xx.xx-xxx.xx, and what the
// handler writes is its own decision, so pass n.String() to one you do not
// control. Any other value that holds a Number is logged as slog logs that
// value: the text handler formats it with %+v, as fmt does, and so reaches
// the Number; the JSON handler marshals it, and so writes the number. Log
// such a value by its fields, or give it a LogValue method of its own.
func (n Number) LogValue() slog.Value {
	return slog.StringValue(n.String())
}

// HumanFormat returns yy.mm.dd-nnn.cc, or "" for the zero value.
//
// It is PHP's __toString and humanFormat.
func (n Number) HumanFormat() string {
	if n.IsZero() {
		return ""
	}
	d := n.digits
	return string(d[0:2]) + "." + string(d[2:4]) + "." + string(d[4:6]) + "-" + string(d[6:9]) + "." + string(d[9:11])
}

// Digits returns the 11 digits, or "" for the zero value.
//
// It is PHP's machineFormat, which keeps a trailing newline. A Number never
// holds one.
func (n Number) Digits() string {
	if n.IsZero() {
		return ""
	}
	return string(n.digits[:])
}

// field returns the digits from i to j as a number.
func (n Number) field(i, j int) int {
	value := 0
	for _, b := range n.digits[i:j] {
		value = value*10 + int(b-'0')
	}
	return value
}

// month reports the month digits as stored: 0 to 72 for a valid number.
func (n Number) month() int {
	return n.field(2, 4)
}

// Kind returns the kind of number. PHP: getType.
func (n Number) Kind() Kind {
	if n.IsZero() {
		return 0
	}
	return kindOf(n.month())
}

// kindOf returns the kind told by month digits.
func kindOf(month int) Kind {
	switch {
	case month <= 12:
		return KindRijksregisternummer
	case 20 <= month && month <= 32:
		return KindBisnummerUnknownGender
	case 40 <= month && month <= 52:
		return KindBisnummerKnownGender
	default:
		return KindSelfAssigned
	}
}

// birthMonth returns the month of birth, 0 when it is unknown.
func (n Number) birthMonth() int {
	month := n.month()
	switch kindOf(month) {
	case KindBisnummerUnknownGender:
		return month - 20
	case KindBisnummerKnownGender:
		return month - 40
	case KindSelfAssigned:
		return month - 60
	}
	return month
}

// birthYear returns the year of birth.
func (n Number) birthYear() int {
	year := 1900 + n.field(0, 2)
	if n.born2000() {
		year += 100
	}
	return year
}

// born2000 reports whether the check digits are the 2000s formula's. The two
// formulas never give the same check digits for the same first nine digits.
func (n Number) born2000() bool {
	return n.field(9, 11) != checkOf(n.firstNine(), false)
}

// firstNine returns the digits before the check digits as a number.
func (n Number) firstNine() uint32 {
	return uint32(n.field(0, 9))
}

// IsRijksregisternummer reports whether n is a rijksregisternummer. PHP:
// isRijksregisternummer.
func (n Number) IsRijksregisternummer() bool {
	return n.Kind() == KindRijksregisternummer
}

// IsBis reports whether n is a bisnummer, with a known or an unknown gender.
// PHP: isBis.
func (n Number) IsBis() bool {
	kind := n.Kind()
	return kind == KindBisnummerUnknownGender || kind == KindBisnummerKnownGender
}

// IsSelfAssigned reports whether n is a self-assigned number. PHP:
// isSelfAssigned.
func (n Number) IsSelfAssigned() bool {
	return n.Kind() == KindSelfAssigned
}

// IsKnownBirthday reports whether the month of birth is known. PHP:
// isKnownBirthday.
func (n Number) IsKnownBirthday() bool {
	return !n.IsZero() && n.birthMonth() != 0
}

// Birthday returns the birthday, or false when the month is unknown (month
// digits 00, 20, 40 or 60) or n is the zero value. PHP: getBirthday.
func (n Number) Birthday() (Date, bool) {
	if !n.IsKnownBirthday() {
		return Date{}, false
	}
	return Date{Year: n.birthYear(), Month: time.Month(n.birthMonth()), Day: n.field(4, 6)}, true
}

// BirthYear returns the year of birth and true. It returns false when the year
// is unknown: the year digits are 00 and the month is unknown, for the years
// 1900 and 2000. It returns false for the zero value. PHP: getBirthYear.
func (n Number) BirthYear() (int, bool) {
	if n.IsZero() || (n.field(0, 2) == 0 && n.birthMonth() == 0) {
		return 0, false
	}
	return n.birthYear(), true
}

// BirthMonth returns the month of birth, or false when it is unknown or n is
// the zero value. PHP: getBirthMonth.
func (n Number) BirthMonth() (time.Month, bool) {
	if !n.IsKnownBirthday() {
		return 0, false
	}
	return time.Month(n.birthMonth()), true
}

// BirthDayOfMonth returns the day of birth, or false when the month is unknown
// or n is the zero value. PHP: getBirthDayOfMonth.
func (n Number) BirthDayOfMonth() (int, bool) {
	if !n.IsKnownBirthday() {
		return 0, false
	}
	return n.field(4, 6), true
}

// CheckDigits returns the last two digits as a number, 1 to 97, and 0 for the
// zero value. PHP: getCheckDigits.
func (n Number) CheckDigits() int {
	if n.IsZero() {
		return 0
	}
	return n.field(9, 11)
}

// SequenceNumber returns digits 7 to 9 as a number, 1 to 998, and 0 for the
// zero value. PHP: getSequenceNumber.
func (n Number) SequenceNumber() int {
	if n.IsZero() {
		return 0
	}
	return n.field(6, 9)
}

// Gender returns the gender a number encodes, and GenderUnknown for the zero
// value. PHP: getGender.
func (n Number) Gender() Gender {
	switch {
	case n.IsZero() || n.Kind() == KindBisnummerUnknownGender:
		return GenderUnknown
	case n.SequenceNumber()%2 == 1:
		return GenderMale
	default:
		return GenderFemale
	}
}
