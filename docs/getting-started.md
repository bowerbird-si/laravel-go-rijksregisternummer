# Getting started

This page installs the module, then shows how to parse, check, create, format and store a national register number with the rrn package.

```sh
go get github.com/bowerbird-si/laravel-go-rijksregisternummer
```

The module needs Go 1.27 or later. The `rrn` package imports the standard library only and has no
configuration. Its name is `rrn`, shorter than the import path:

```go
import "github.com/bowerbird-si/laravel-go-rijksregisternummer"
```

Every number on this page is made up and cannot be anybody's today: a full birth date is a birthday
nobody has yet, and an incomplete birth date has a year in the 2090s. That holds until those years
come.

## The number

A number is 11 ASCII digits, written `yy.mm.dd-nnn.cc`:

| Digits | Meaning | In `93.09.17-003.77` |
| --- | --- | --- |
| 1-2 | The last two digits of the birth year | `93` |
| 3-4 | The birth month, plus an offset that tells the kind of number | `09` |
| 5-6 | The day of birth | `17` |
| 7-9 | The sequence number, 1 to 998: odd for a man, even for a woman | `003` |
| 10-11 | The check digits | `77` |

The month digits tell the kind of number:

| Month digits | Kind | Constant |
| --- | --- | --- |
| 00 to 12 | Rijksregisternummer | `rrn.KindRijksregisternummer` |
| 20 to 32 | Bisnummer, gender unknown | `rrn.KindBisnummerUnknownGender` |
| 40 to 52 | Bisnummer, gender known | `rrn.KindBisnummerKnownGender` |
| 60 to 72 | Self-assigned number | `rrn.KindSelfAssigned` |

Month digits of 00, 20, 40 or 60 mean the month of birth is unknown; the day digits can then be
anything from 00 to 99. When the year digits are 00 as well, the year is unknown too.

The check digits are 97 minus the remainder of the first nine digits divided by 97. For a person born
in 2000 or later, 2,000,000,000 is added to the first nine digits first. The two formulas never give
the same check digits, so the check digits also tell the century.

The package checks this format, the one setbased/rijksregisternummer 1.6.1 checks. It does not know
whether the register assigned a number. The year digits read as 1900 to 1999, or as 2000 to 2099 by
the check digits' formula. Belgium's social security register also documents bisnummers with a day
field above 31: this parser rejects those when the month is known, with `rrn.ErrInvalidDate`, as the
PHP package does.

Every `rrn.Number` other than the zero value holds a valid number. The zero value `rrn.Number{}` means
"no number": `IsZero` reports it, `HumanFormat` and `Digits` return an empty string, and the getters
return zero values and `false`. Values compare with `==`.

## A number is personal data

A register number identifies a person. The package keeps it out of logs unless you ask for it:

```go
n := rrn.MustParse("93091700377")
fmt.Println(n)               // xx.xx.xx-xxx.xx
fmt.Printf("%#v\n", n)       // xx.xx.xx-xxx.xx
fmt.Println(n.HumanFormat()) // 93.09.17-003.77
fmt.Println(n.Digits())      // 93091700377
```

- `String`, `GoString`, `Format` and `LogValue` return `xx.xx.xx-xxx.xx` for a number, and an empty
  string for the zero value. So `fmt` prints that for a nonzero `Number` with every verb it hands to
  the type, and `log/slog`'s built-in handlers log it for a nonzero `Number` given as an attribute.
- `HumanFormat` returns `yy.mm.dd-nnn.cc` and `Digits` the 11 digits. Call them when the application
  means to use or send the number.
- No error message and no panic of the package contains the input. `MustParse` panics with a
  fixed prefix and the error's message.

`fmt` prints the raw bytes where it does not reach the `Number`. It hands a verb to the type for a
`Number` as the operand, through a pointer to it and in an exported field, with every verb but
`%T`, `%p` and `%w`, unless an unexported field that is not an embedded struct is on the way to
the field. `%p` of a `Number` writes a diagnostic with its bytes, `%!p(rrn.Number=…)`. `%w` is for
an error in `fmt.Errorf`; anywhere else, such as `fmt.Sprintf`, it writes a diagnostic that shows
the value as reflection sees it: the bytes of the `Number`, or of any value that holds it, an
error included. A `Number` in an unexported field of a struct without a `String` or `Format`
method prints as bytes with every verb but `%T`. A verb for basic types, such as `%s`, given to a
pointer inside a struct, a slice or a map writes a diagnostic that shows the value as reflection
sees it, bytes included. When the format string is not under your control, pass `n.String()`: no
verb gets behind a string. And a value that holds a `Number` is marshaled as that value is
marshaled: JSON of an enclosing struct, and `slog`'s JSON handler for one, write the number where
the field is exported. Log such a value by its fields, or give it a `LogValue` method. A log
handler of your own decides what it writes, before or after it resolves attributes: pass
`n.String()` to one you don't control. [Security and privacy](security.md) lists each case with
its shape.

## Parse and check

| Function | Accepts |
| --- | --- |
| `Parse` | The 11 digits after removing every dot, dash and space, wherever they are |
| `ParseDigits` | Exactly 11 ASCII digits, nothing around them |

```go
a, err := rrn.Parse("93.09.17-003.77")   // the human format
b, err := rrn.Parse("93 09 17 003 77")   // spaces
c, err := rrn.ParseDigits("93091700377") // the digits only
```

All three give the same number. `Parse` removes the same characters as PHP's default, so a tab, a
newline or a slash stays: the text is then not 11 digits, or one of the 11 bytes is not a digit.
`Valid` and `ValidDigits` answer the same questions with a `bool`.

When a number is rejected, the error says why. `Parse` and `ParseDigits` check in this order and report
the first problem:

| Error | Problem |
| --- | --- |
| `rrn.ErrInvalidLength` | Not 11 bytes long (after cleaning, for `Parse`) |
| `rrn.ErrInvalidCharacters` | 11 bytes, and one is not an ASCII digit |
| `rrn.ErrInvalidChecksum` | The check digits match neither formula |
| `rrn.ErrInvalidMonth` | The month digits are outside 00-12, 20-32, 40-52 and 60-72 |
| `rrn.ErrInvalidDate` | A known month, and a date that does not exist, such as 30 February |
| `rrn.ErrSequenceOutOfRange` | The sequence number is 000 or 999 |

```go
n, err := rrn.ParseDigits(input)
switch {
case errors.Is(err, rrn.ErrInvalidLength), errors.Is(err, rrn.ErrInvalidCharacters):
	// Not shaped like a number.
case errors.Is(err, rrn.ErrInvalidChecksum):
	// A typing error, most likely: "93091700378" ends here.
case err != nil:
	// Shaped like a number, but no number is like it.
default:
	fmt.Println(n.Kind()) // rijksregisternummer
}
```

Every error comes with the zero value.

`MustParse` calls `Parse` and panics on an error. Use it for a number you know when you write the
code, and in tests:

```go
var example = rrn.MustParse("93.09.17-003.77")
```

## Read the parts

| Method | Returns | For `93.09.17-003.77` |
| --- | --- | --- |
| `Birthday` | An `rrn.Date` and `true`, or `false` when the month is unknown | `2093-09-17`, `true` |
| `BirthYear` | The year and `true`, or `false` when the year is unknown | `2093`, `true` |
| `BirthMonth` | A `time.Month` and `true`, or `false` when the month is unknown | `September`, `true` |
| `BirthDayOfMonth` | The day and `true`, or `false` when the month is unknown | `17`, `true` |
| `SequenceNumber` | 1 to 998 | `3` |
| `CheckDigits` | 1 to 97 | `77` |
| `Gender` | `rrn.GenderMale`, `rrn.GenderFemale` or `rrn.GenderUnknown` | `M` |
| `Kind` | One of the four kinds | `rijksregisternummer` |
| `IsRijksregisternummer`, `IsBis`, `IsSelfAssigned` | The kind, as a `bool` | `true`, `false`, `false` |
| `IsKnownBirthday` | Whether the month of birth is known | `true` |

`rrn.Date` prints as `YYYY-MM-DD`. `Gender` prints as `M`, `F` or an empty string, and `Kind` by its
name. A bisnummer with unknown gender, such as `93.29.17-002.24`, has `rrn.GenderUnknown`; every other
kind has the gender of its sequence number.

When the month is unknown, only the year is known. The year is unknown too when its digits are 00:
then `BirthYear` gives `false`.

```go
n := rrn.MustParse("96.00.99-002.43")
year, ok := n.BirthYear()   // 2096, true
_, known := n.Birthday()    // false
fmt.Println(n.IsKnownBirthday()) // false
```

## Create

`Create` takes a birthday, a sequence number from 1 to 998 and a kind:

```go
n, err := rrn.Create(rrn.BornOn(2093, time.September, 17), 2, rrn.KindBisnummerUnknownGender)
fmt.Println(n.HumanFormat()) // 93.29.17-002.24
```

Make the birthday with one of three functions:

| Function | Birthday | PHP's birthday text |
| --- | --- | --- |
| `rrn.BornOn(year, month, day)` | A known date | `'YYYY-MM-DD'` |
| `rrn.BornInYear(year, dayDigits)` | A known year, an unknown month; `dayDigits` 0 to 99 fill the day digits | `'YYYY-00-DD'` |
| `rrn.BornUnknown(dayDigits)` | An unknown year and month; `dayDigits` 0 to 99 fill the day digits | `'0000-00-DD'` |

The register assigns numbers with an unknown birth date too, so a made-up one can be somebody's:
use `BornUnknown` for a birthday the register gave, never to make a number up.

```go
n, err := rrn.Create(rrn.BornInYear(2096, 99), 2, rrn.KindRijksregisternummer)
fmt.Println(n.HumanFormat()) // 96.00.99-002.43
```

The year digits are 00 for an unknown year, and for the years 1900 and 2000 with an unknown month,
so those three read back as an unknown year, as in PHP. `BornUnknown` and `BornInYear` with 1900
make the same number.

`Create` checks its input, in this order, and every number it returns passes `Parse`:

| Error | Input |
| --- | --- |
| `rrn.ErrInvalidKind` | A `Kind` that is not one of the four constants |
| `rrn.ErrInvalidDate` | The zero `rrn.Birth`, a date that does not exist, or day digits outside 0-99 for an unknown month |
| `rrn.ErrYearOutOfRange` | A year outside 1900-2099 |
| `rrn.ErrSequenceOutOfRange` | A sequence outside 1-998 |

The zero `rrn.Birth` is reported before the year; a real birthday's year is checked before its date.

`ComputeCheckDigits` takes the same arguments and returns the check digits as an `int`, 1 to 97. PHP
returns them as two characters; `fmt.Sprintf("%02d", check)` writes them that way.

## Clean and format

`Clean` removes characters from text without checking it. `rrn.Separators` removes dots, dashes and
spaces, PHP's default; `rrn.NonDigits` removes every byte that is not an ASCII digit:

```go
rrn.Clean("93.09.17-003.77", rrn.Separators) // 93091700377
rrn.Clean("9309/1700377", rrn.NonDigits)     // 93091700377
```

To parse after another cleaning than `Parse`'s, pass the cleaned text to `ParseDigits`:

```go
n, err := rrn.ParseDigits(rrn.Clean(input, rrn.NonDigits))
```

`Format` writes 11 ASCII digits as `yy.mm.dd-nnn.cc` and returns any other text unchanged. Like PHP's
`format()`, it does not check the check digits: `Format("93091700378")` is `93.09.17-003.78`.

## JSON and text

`rrn.Number` implements `encoding.TextMarshaler`, `encoding.TextAppender` and
`encoding.TextUnmarshaler`, so it works as a JSON field:

```go
type Person struct {
	Number rrn.Number `json:"number"`
}
```

```json
{"number":"93.09.17-003.77"}
```

- `MarshalText` writes the human format; the zero value writes an empty string. JSON and form data
  therefore carry the number: putting a `Number` in a response is a decision to send personal data.
- `UnmarshalText` reads what `Parse` reads, with or without separators. Empty text gives the zero value.
- A JSON `null` leaves the field as it was: nothing is read into it, where an empty string gives the
  zero value and SQL `NULL` does too.
- On an error, `UnmarshalText` leaves the variable as it was.

To check a number that a client submits to a Laravel for Go app, bind it as a string instead; see
[Validation in Laravel for Go](validation.md#field-types).

## Databases

`rrn.Number` implements `driver.Valuer`, and `*rrn.Number` implements `sql.Scanner`:

- It is stored as the 11 digits, which fit a `CHAR(11)` column.
- The zero value is stored as `NULL`, and `NULL` scans back to the zero value.
- `Scan` reads what `Parse` reads, from a string or bytes. An empty string is `rrn.ErrInvalidLength`, so
  an empty column never turns into `NULL` by being read and written back. A value of any other type is
  an error that names the kind of the value, never the value.
- On an error, `Scan` leaves the variable as it was.

A database is a place where personal data stays for a long time. Store the number only where the
application needs it.

## Goroutines

A `Number` copies by value, and its methods only read it, so copies can be used from several goroutines
at once. `UnmarshalText` and `Scan` write into the variable they are called on: don't run them on one
variable from two goroutines at once.

## Next

To check numbers submitted to a Laravel for Go app, see [Validation in Laravel for Go](validation.md).
Coming from PHP, see [Migrating from PHP](migrating-from-php.md).
