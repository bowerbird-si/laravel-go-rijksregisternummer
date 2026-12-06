package rrn

// Provenance: the logic of this file is translated from
// setbased/rijksregisternummer 1.6.1 (RijksregisternummerHelper::create,
// computeCheckDigits and adjustMonth, and Rijksregisternummer::create,
// https://github.com/SetBased/php-rijksregisternummer), MIT licence. See
// NOTICE.

import "time"

// Birth is the birthday a new number encodes. It is the typed form of the ISO
// date that PHP's create takes, with a way to say that the month or the year
// is unknown. Make one with BornOn, BornInYear or BornUnknown.
//
// The zero Birth is none of these. Create rejects it, so a birthday that was
// forgotten cannot give a number for an unknown birthday.
type Birth struct {
	// year is 1900 to 2099. For an unknown year it is 1900: the year digits
	// are then 00 and the check digits use the 1900s formula.
	year int
	// month is the month, and monthUnknown says it is not known.
	month        time.Month
	monthUnknown bool
	// day is the day of the month, or the day digits 0 to 99 for an unknown month.
	day int
	set bool
}

// BornOn is a known birthday. PHP: create('YYYY-MM-DD', …).
func BornOn(year int, month time.Month, day int) Birth {
	return Birth{year: year, month: month, day: day, set: true}
}

// BornInYear is a known year with an unknown month. dayDigits, 0 to 99, fill
// the day digits: PHP accepts any of them when the month is unknown. PHP:
// create('YYYY-00-DD', …).
//
// For the years 1900 and 2000 the number's year reads back as unknown, as in
// PHP.
func BornInYear(year, dayDigits int) Birth {
	return Birth{year: year, day: dayDigits, monthUnknown: true, set: true}
}

// BornUnknown is an unknown year and an unknown month. The year digits are 00
// and the check digits use the 1900s formula. PHP: create('0000-00-DD', …). It
// gives the same number as BornInYear(1900, dayDigits).
func BornUnknown(dayDigits int) Birth {
	return BornInYear(1900, dayDigits)
}

// Create returns the number for a birthday, a sequence number from 1 to 998
// and a kind. PHP: RijksregisternummerHelper::create and
// Rijksregisternummer::create.
//
// Unlike PHP, Create checks its input. The errors, in this order:
// ErrInvalidKind; ErrInvalidDate for the zero Birth; ErrYearOutOfRange;
// ErrInvalidDate for a date that does not exist or day digits outside 0-99
// for an unknown month; and ErrSequenceOutOfRange. Every number Create
// returns passes Parse.
func Create(b Birth, sequence int, kind Kind) (Number, error) {
	firstNine, err := compose(b, sequence, kind)
	if err != nil {
		return Number{}, err
	}
	var digits [11]byte
	write(digits[:2], b.year%100)
	write(digits[2:4], int(b.month)+monthOffset(kind))
	write(digits[4:6], b.day)
	write(digits[6:9], sequence)
	write(digits[9:11], checkOf(firstNine, b.year >= 2000))
	return Number{digits: digits}, nil
}

// ComputeCheckDigits returns the check digits, 1 to 97, that Create writes for
// these inputs. PHP: computeCheckDigits, which returns them as a two-character
// string: fmt.Sprintf("%02d", check). The errors are those of Create.
func ComputeCheckDigits(b Birth, sequence int, kind Kind) (int, error) {
	firstNine, err := compose(b, sequence, kind)
	if err != nil {
		return 0, err
	}
	return checkOf(firstNine, b.year >= 2000), nil
}

// compose checks the input and returns the first nine digits as a number.
func compose(b Birth, sequence int, kind Kind) (uint32, error) {
	if !knownKind(kind) {
		return 0, ErrInvalidKind
	}
	if !b.set {
		return 0, ErrInvalidDate
	}
	if b.year < 1900 || b.year > 2099 {
		return 0, ErrYearOutOfRange
	}
	if b.monthUnknown {
		if b.day < 0 || b.day > 99 {
			return 0, ErrInvalidDate
		}
	} else if !calendarDate(b.year, int(b.month), b.day) {
		return 0, ErrInvalidDate
	}
	if sequence < 1 || sequence > 998 {
		return 0, ErrSequenceOutOfRange
	}
	return uint32(b.year%100)*10_000_000 + uint32(int(b.month)+monthOffset(kind))*100_000 +
		uint32(b.day)*1000 + uint32(sequence), nil
}

func knownKind(kind Kind) bool {
	switch kind {
	case KindRijksregisternummer, KindBisnummerUnknownGender, KindBisnummerKnownGender, KindSelfAssigned:
		return true
	}
	return false
}

// monthOffset is what a kind adds to the month digits: PHP's adjustMonth.
func monthOffset(kind Kind) int {
	switch kind {
	case KindBisnummerUnknownGender:
		return 20
	case KindBisnummerKnownGender:
		return 40
	case KindSelfAssigned:
		return 60
	}
	return 0
}

// write writes value as width digits.
func write(digits []byte, value int) {
	for i := len(digits) - 1; i >= 0; i-- {
		digits[i] = byte('0' + value%10)
		value /= 10
	}
}
