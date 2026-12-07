# Troubleshooting

Common failures with this package, each with its cause and its fix: the parse errors, the validation rule, the redaction and the database.

Every number on this page is made up and cannot be anybody's today.

## `rrn.ErrInvalidLength` for a number in the human format

**Symptom.** `ParseDigits` rejects a number written `yy.mm.dd-nnn.cc` or with spaces between the
groups.

**Cause.** `ParseDigits` wants exactly 11 ASCII digits, and counts the separators.

**Fix.** Call `Parse`: it removes dots, dashes and spaces first, and nothing else. To remove
everything that is not an ASCII digit, as PHP's `isValid()` does, call `Clean` with `rrn.NonDigits`
and then `ParseDigits`.

## `rrn.ErrInvalidCharacters` for 11 bytes

**Symptom.** `Parse` or `ParseDigits` returns `rrn.ErrInvalidCharacters` for text that reads as a
number.

**Cause.** After the cleaning, the text is 11 bytes and one of them is not an ASCII digit: a tab, a
slash, a letter, or a digit of another script, which takes more than one byte. A trailing newline
is not this case: `Parse` keeps it on purpose, so the text is 12 bytes and the error is
`rrn.ErrInvalidLength`.

**Fix.** `Clean` with `rrn.NonDigits` removes everything that is not an ASCII digit. Then call
`ParseDigits`.

## `rrn.ErrInvalidChecksum` for one wrong digit

**Symptom.** A number a person typed is rejected, and the rest of it looks right.

**Cause.** The last two digits do not match what the first nine digits make. One digit is wrong,
most likely.

**Fix.** Ask for the number again. `ErrInvalidDate`, `ErrInvalidMonth` and `ErrSequenceOutOfRange`
mean something else: the digits are consistent, but no number is like that.

## `rrn.ErrInvalidDate` for a bisnummer with a day above 31

**Symptom.** A number Belgium's social security register gives, with a day field above 31, is
rejected.

**Cause.** The package checks the format of setbased/rijksregisternummer 1.6.1, which rejects a day
that is not a date when the month is known. It cannot tell such a number from a wrong date.

**Fix.** If the application must accept those, it needs a check of its own for them, and a decision
about what it stores.

## `Create` returns `rrn.ErrYearOutOfRange` for 1899 or 2100

**Cause.** The year digits of such a year read back as another century: PHP's `create()` makes a
number that `getBirthYear()` reads as 1999, or as 2000. Go refuses the input.

**Fix.** The format has no such year. If the birthday must be recorded, decide how, outside the
number.

## The rule passes a field that was not sent

**Symptom.** A request without the number is accepted, although the field has a rule.

**Cause.** The rules are not implicit, like most of Laravel's own: a field that is missing, `null`
or blank is skipped.

**Fix.** Add `rule.Required` to the field. See [Validation in Laravel for Go](validation.md).

## A 422 with "The national number field must be a string."

**Symptom.** A JSON client's request fails before any rule runs.

**Cause.** The client sent a JSON number. A number that starts with a zero cannot be a JSON number
at all, and a JSON number loses it.

**Fix.** Send the number as a JSON string.

## Every request with a field typed `rrn.Number` fails, or a filter comes back with its defaults

**Symptom.** A form with a field typed `rrn.Number` always gets a 422, or a filter bound with
`QueryInto` answers 200 with its starting values.

**Cause.** A rule cannot see which form was submitted for a typed field. It fails such a field
whenever the request carries input, and the framework then drops query parameters or fails the
request.

**Fix.** Bind the number as a `string` in a form, and as a `*string` in a filter. Parse it after
validation.

## `fmt` prints a `Number`, or a value that holds one, as bytes

**Symptom.** `fmt` prints `%!p(rrn.Number={[56 51 …]})` or `{[56 51 …]}` for a `Number` given to
`%p` or `%w`, for an error that holds one, or for a struct that holds one.

**Cause.** `fmt` calls `Format` with every verb it hands to the type, which is every verb but `%T`,
`%p` and `%w`. It prints raw bytes in five cases. `%p` of a `Number` writes a diagnostic,
`%!p(type=value)`. `%w` is for an error in `fmt.Errorf`, where it writes what the error prints
with `%v`; in `fmt.Sprintf`, and in `fmt.Errorf` for a value that is not an error, it writes the
diagnostic `%!w(type=value)`, which shows the value as reflection sees it. A `Number` in an
unexported field of a struct without a method of its own is printed by reflection, as bytes, with
every verb but `%T`. The same for one behind an unexported field that is not an embedded struct.
And a verb for basic types, such as `%s`, given to a pointer inside a struct, a slice or a map
writes a diagnostic that shows the value as reflection sees it.

**Fix.** Use another verb. Give a struct with an unexported `Number` field a `String` method, for
`%v`, `%s` and `%+v`, or a `Format` method, for every verb but `%p` and `%w`; or log it by its
fields. Wrap an error with `%w` in `fmt.Errorf` only. When the format string is not under your
control, pass `n.String()`: no verb gets behind a string.

## A JSON log line shows the number

**Symptom.** `slog`'s JSON handler writes a number in full for a struct that holds a `Number`.

**Cause.** The handler marshals the struct, and `MarshalText` writes the number on purpose.

**Fix.** Pass the `Number` itself as the attribute, log the struct by its fields, or give the struct
a `LogValue` method. See [Security and privacy](security.md).

## `Scan` fails on a number column

**Symptom.** Reading a column gives `rrn: cannot scan a int64 into Number`.

**Cause.** `Scan` reads a string or bytes, as `Parse` does. A number that starts with a zero cannot
be an integer.

**Fix.** Store the number in a `CHAR(11)` column, which is what `Value` writes.
