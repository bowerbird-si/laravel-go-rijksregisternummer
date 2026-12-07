# Migrating from PHP

This page lists each setbased/rijksregisternummer 1.6.1 call with its Go equivalent, and the inputs where Go gives a different answer.

```php
use SetBased\Rijksregisternummer\Rijksregisternummer;
use SetBased\Rijksregisternummer\RijksregisternummerHelper;
```

PHP has two APIs: static helpers on `RijksregisternummerHelper` that take the number as a string, and
the `Rijksregisternummer` object. Go has one value type, `rrn.Number`, that holds a valid number, or is
the zero value when there is none. Its methods are the object's getters, and the helpers become a
parse followed by the same method.

Every number on this page is made up and cannot be anybody's today.

## Parsing and validating

| PHP | Go |
| --- | --- |
| `new Rijksregisternummer('93.09.17-003.77')` | `n, err := rrn.Parse("93.09.17-003.77")` |
| `new Rijksregisternummer($v, '/\D/')` | `n, err := rrn.ParseDigits(rrn.Clean(v, rrn.NonDigits))` |
| `new Rijksregisternummer($v, $anyOtherPattern)` | No counterpart: clean the text yourself, then call `rrn.ParseDigits` |
| `new Rijksregisternummer($v, $aPatternThatDoesNotCompile)` | No counterpart. PHP warns, cleans the text to `''` and throws `UnexpectedValueException`; a `CleanMode` always compiles |
| `UnexpectedValueException` from the constructor | An error: `errors.Is` tells which of the six checks failed |
| `RijksregisternummerHelper::isValid('93091700377')` | `rrn.ValidDigits("93091700377")`, or `rrn.ParseDigits` for the reason |
| `RijksregisternummerHelper::isValid(RijksregisternummerHelper::clean($v))` | `rrn.Valid(v)` |
| `RijksregisternummerHelper::clean($v)` | `rrn.Clean(v, rrn.Separators)` |
| `RijksregisternummerHelper::clean($v, '/\D/')` | `rrn.Clean(v, rrn.NonDigits)` |
| `RijksregisternummerHelper::clean($v, $aPatternThatDoesNotCompile)` | No counterpart. PHP warns and returns `''`; a `CleanMode` always compiles |
| `RijksregisternummerHelper::format('93091700377')` | `rrn.Format("93091700377")` |

PHP's constructor puts the rejected text in its exception's message. Go's errors never contain the
input, so an error can go into a log.

`clean()` and `format()` also take `null` in PHP. Go takes a `string`; an empty string gives an empty
string.

## Formatting

| PHP | Go |
| --- | --- |
| `(string)$n`, `$n->__toString()` | `n.HumanFormat()`. `n.String()` returns `xx.xx.xx-xxx.xx`, empty for the zero value |
| `$n->humanFormat()` | `n.HumanFormat()` |
| `$n->machineFormat()` | `n.Digits()` |

A register number is personal data, so `fmt.Println(n)`, `%v` and `%#v` print `xx.xx.xx-xxx.xx` for
a number, an empty string for the zero value, and never the number. Replace string interpolation
such as `"Number: $n"` with a call to `HumanFormat` where the number is meant to appear.

## Reading the parts

Each getter exists on the object and as a helper that takes the 11 digits. Both become a method of
`rrn.Number`:

| PHP | Go |
| --- | --- |
| `getBirthday()`: `'2093-09-17'` or `null` | `n.Birthday()`: an `rrn.Date` and `true`, or `false`. `Date.String()` gives `"2093-09-17"` |
| `getBirthYear()`: `int` or `null` | `n.BirthYear()`: `int, bool` |
| `getBirthMonth()`: `int` or `null` | `n.BirthMonth()`: `time.Month, bool` |
| `getBirthDayOfMonth()`: `int` or `null` | `n.BirthDayOfMonth()`: `int, bool` |
| `getCheckDigits()` | `n.CheckDigits()` |
| `getSequenceNumber()` | `n.SequenceNumber()` |
| `getGender()`: `'M'`, `'F'` or `''` | `n.Gender()`: `rrn.GenderMale`, `rrn.GenderFemale` or `rrn.GenderUnknown`; `String()` gives PHP's letter |
| `getType()` | `n.Kind()`; `int(n.Kind())` is PHP's number |
| `isBis()` | `n.IsBis()` |
| `isKnownBirthday()` | `n.IsKnownBirthday()` |
| `isRijksregisternummer()` | `n.IsRijksregisternummer()` |
| `isSelfAssigned()` | `n.IsSelfAssigned()` |
| `RijksregisternummerHelper::getBirthday('93091700377')` | `rrn.MustParse("93091700377").Birthday()`, or `ParseDigits` with its error for input you don't control |

PHP's helpers expect a clean, valid number, and answer something for anything else: the shared test
cases keep what they answer for a number `isValid()` rejects. Go's methods exist on a number that
`Parse`, `ParseDigits` or `Create` made, and on the zero value; every one of those is valid. So the
getters are compared where PHP's `isValid()` says `true`. For a number it rejects, the tests check the
error Go gives instead, and the getters of an unknown birth year are tested inside the package.

## Constants

| PHP | Go | Value |
| --- | --- | --- |
| `RijksregisternummerHelper::TYPE_RIJKSREGISTERNUMMER` | `rrn.KindRijksregisternummer` | 1 |
| `RijksregisternummerHelper::TYPE_BISNUMMER_UNKNOWN_GENDER` | `rrn.KindBisnummerUnknownGender` | 2 |
| `RijksregisternummerHelper::TYPE_BISNUMMER_KNOWN_GENDER` | `rrn.KindBisnummerKnownGender` | 4 |
| `RijksregisternummerHelper::TYPE_SELF_ASSIGNED` | `rrn.KindSelfAssigned` | 5 |

## Creating

PHP takes the birthday as ISO text. Go takes an `rrn.Birth`:

| PHP | Go |
| --- | --- |
| `RijksregisternummerHelper::create('2093-09-17', 3, RijksregisternummerHelper::TYPE_RIJKSREGISTERNUMMER)` | `rrn.Create(rrn.BornOn(2093, time.September, 17), 3, rrn.KindRijksregisternummer)`, then `n.Digits()`: `93091700377` |
| `Rijksregisternummer::create('2093-09-17', 3)` | `rrn.Create(rrn.BornOn(2093, time.September, 17), 3, rrn.KindRijksregisternummer)` |
| `create('2096-00-99', 998)` | `rrn.Create(rrn.BornInYear(2096, 99), 998, rrn.KindRijksregisternummer)` |
| `create('0000-00-DD', …)` | `rrn.Create(rrn.BornUnknown(dayDigits), …)` |
| `RijksregisternummerHelper::computeCheckDigits('2093-09-17', 3, 1)`: `'77'` | `rrn.ComputeCheckDigits(rrn.BornOn(2093, time.September, 17), 3, rrn.KindRijksregisternummer)`: `77` |

The kind has no default in Go: pass `rrn.KindRijksregisternummer` where PHP's call leaves it out.
`BornUnknown` takes the two day digits, 0 to 99. This guide gives no complete call with it: the
register assigns the numbers of an unknown birth year too, so a made-up one can be somebody's.
`ComputeCheckDigits` returns an `int`; `fmt.Sprintf("%02d", check)` gives PHP's two characters.

## Where Go is stricter

| Input | PHP | Go |
| --- | --- | --- |
| `isValid('83131700162')`: check digits match, month 13 | Throws `FallenException` | `ValidDigits` is `false`; `ParseDigits` returns `rrn.ErrInvalidMonth` |
| `isValid("93091700377\n")` | `true` | `ValidDigits` is `false`; `ParseDigits` returns `rrn.ErrInvalidLength` |
| `format("93091700377\n")` | `'93.09.17-003.77'` | `Format` returns the text unchanged |
| `new Rijksregisternummer("93091700377\n")` | Keeps the newline in `machineFormat()` | `rrn.ErrInvalidLength` |
| `create('2093-02-30', 1)` | A number `isValid()` rejects | `rrn.ErrInvalidDate` |
| `create('2093-09-17', 0)` or `999` | A number `isValid()` rejects | `rrn.ErrSequenceOutOfRange` |
| `create('1899-02-30', 998)` | A number `isValid()` rejects: PHP reads the third and fourth character of the year | `rrn.ErrYearOutOfRange` |
| `create('2199-10-19', 2)` | `99101900254`, the number of 2099-10-19: PHP reads the third and fourth character of the year | `rrn.ErrYearOutOfRange` |
| `create('not-a-date', 999)` | A number for an unknown birthday | Doesn't compile: the birthday is an `rrn.Birth` |
| `create('2093-09-17', 3, 3)` | Throws `FallenException` | `rrn.ErrInvalidKind` |
| `create('2093-09-17', -3)` | Text with a minus sign in it, which is not a number | `rrn.ErrSequenceOutOfRange` |

PHP's object `Rijksregisternummer::create()` throws `UnexpectedValueException` where the helper makes
something its own `isValid()` rejects, and returns the 2199 number above as it is. Go returns the same
typed error from `Create` and `ComputeCheckDigits`, and every number `Create` returns passes `Parse`.

The zero `rrn.Birth` is `rrn.ErrInvalidDate`, so a birthday that was never set does not become a
number for an unknown birthday.

## Validation rules

PHP's package has no Laravel validation rule. In Laravel for Go, `rrnrule.Any()` applies the
constructor's check to a form field and `rrnrule.Digits()` applies `isValid()`. See
[Validation in Laravel for Go](validation.md).

The shared test cases and PHP's answers are in [`testdata/conformance`](../testdata/conformance).
