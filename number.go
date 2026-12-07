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
// xx.xx.xx-xxx.xx for a number and "" for the zero value, so fmt prints that
// for a Number with every verb it hands to the type, and log/slog's built-in
// handlers log the same for a Number given as an attribute. Where fmt prints
// the raw bytes instead, and what a log handler may write, Format and LogValue
// say. HumanFormat and Digits give the number, and MarshalText writes it.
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
// fmt hands a verb to the type for a Number as the operand, through a pointer
// to a Number, and in an exported field, also of a struct in one, and so on,
// as long as no unexported field that is not an embedded struct is on the
// way. It keeps three verbs for itself. %T gives the type's name only. %p
// gives the address of a pointer, a slice, a map, a channel, a function or an
// unsafe pointer; for any other value it writes a diagnostic,
// %!p(type=value), and prints the value as reflection sees it, with no method
// asked: so %p of a Number shows its bytes, as an array of them, and so does
// %p of a struct or of an array that holds one. %w is for an error in
// fmt.Errorf, where it writes what the error prints with %v: what its Format
// method says if it has one, and else what its Error method says. Anywhere
// else, in fmt.Sprintf, fmt.Fprintf and fmt.Printf, and in fmt.Errorf for a
// value that is not an error, %w writes the diagnostic %!w(type=value) and
// prints the value as reflection sees it, with no method asked: the bytes of
// a Number, and of any value that holds the Number by value, an error or a
// pointer to the Number included. A pointer to another value inside a
// struct, a slice or a map prints as an address there.
// In a diagnostic fmt asks no method. It asks none either for a Number in an
// unexported field of a struct that has no method of its own: every verb but
// %T shows the bytes, %v without a diagnostic, %s as the digits. A String
// method on that struct covers %v, %s and %+v. And it asks none behind an
// unexported field that is not an embedded struct, so an exported Number
// there prints as bytes. The last place is a verb for basic types, such as
// %s, given to a pointer inside a struct, a slice or a map that points to
// another value than a Number: fmt writes a diagnostic, %!s(*T=value), and
// prints the value again as reflection sees it, bytes of a Number behind the
// pointer included. With %v the same value shows addresses only.
// An error without a Format method prints what its Error method says with
// %v, %s, %+v, %x, %X and %q, and with %w in fmt.Errorf; its other verbs print
// the error as reflection sees it.
//
// When the format string is not under your control, pass n.String(): no verb
// gets behind a string.
func (n Number) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, n.String())
}

// LogValue is what log/slog logs for a Number: what String prints, with the
// built-in text handler and the built-in JSON handler, which resolve a
// LogValuer attribute before they write. Without it, slog would use
// MarshalText and write the number.
//
// slog calls it for a Number given as an attribute's value, a pointer
// included. What a handler writes is the handler's decision, made before or
// after it resolves attributes: the built-in handlers write the string, and a
// handler of your own may write anything, so pass n.String() to one you do not
// control. Any other value that holds a Number is logged as slog logs that
// value. The text handler writes the text of a TextAppender or a
// TextMarshaler, a byte slice as text, an error's message, and any other
// value as fmt prints it with %+v: so it prints the Number in an exported
// field of an ordinary struct redacted, and the bytes of one in an unexported
// field. The JSON handler marshals any other value as encoding/json does: an
// error's message, unless the error has a MarshalJSON method, and otherwise
// what its fields and methods say. So it writes the number of a Number in an
// exported field of an ordinary struct, also behind a pointer to the struct,
// and leaves an unexported field out. Log such a value by its fields, or give
// it a LogValue method of its own.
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
