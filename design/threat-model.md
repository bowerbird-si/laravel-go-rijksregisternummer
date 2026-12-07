# National register number threat model

A Belgian national register number is personal data: it identifies a person and gives their birth date and
gender, where the number says what they are: the day, the month or the year can be unknown. This file
records what the package protects, how, and the tests that show it. The package reads a
fixed format of 11 digits with the standard library only: it has no secret, no storage and no network. The
design is shared with laravel-rust-rijksregisternummer, which owns the test fixtures.

## Assets and trust boundaries

- **The number.** It comes from anywhere an application reads it: a request body, a query string, a form,
  a database column, a file. The application decides who may send one and what it is used for.
- **What a number can reach by accident.** Logs, error messages, error reports, responses and the
  session. A number there is a disclosure.
- **The repository's own numbers.** A real person's number in a test, an example or a doc would be a
  disclosure by the package itself.

## Controls

- **Printing and logging.** `String`, `GoString`, `Format` and `LogValue` give `xx.xx.xx-xxx.xx` for
  a number, and an empty string for the zero value, so `fmt` prints that for a nonzero `Number`
  with every verb it hands to the type, and the built-in handlers of `log/slog` log it for a
  nonzero `Number` given as an attribute (`redaction_test.go::TestFmtNeverPrintsANumber`,
  `TestSlogNeverLogsANumber`). A handler that resolves a `LogValuer` attribute before it writes
  gets the same; what any handler writes is its own decision, made before or after it resolves.
  `HumanFormat` and `Digits` give the number to code that asks for it. Where `fmt` prints the raw
  bytes, and what the handlers write of a value that holds a `Number`, is listed below and pinned
  by `redaction_test.go::TestFmtPrintsRawBytesWhereItCannotReachTheNumber`.
- **Errors and panics.** No error message contains the input: the sentinels have fixed messages, `Scan`
  builds its error from the kind of a value it cannot read and never the value, and `MustParse`
  panics with a fixed prefix and the error's message
  (`privacy_test.go::TestErrorsNeverContainTheInput`, `TestScanNamesTheKindNotTheValue`; the panic
  is exercised by `rrn_test.go::TestMustParse`).
- **Intentional serialization.** `MarshalText` and `AppendText` write the human form, and `Value` writes
  the digits, for JSON and SQL. The docs say that a `Number` in a response or a column is a decision to
  send or keep personal data.
- **The validation rule.** When a rule runs, for a field that is present and not blank after the
  middleware, `rrnrule.Any` and `rrnrule.Digits` fail every value they cannot trust to be the
  submitted text: a field typed `rrn.Number` bound from request input, a named string type with
  `UnmarshalText`, and `json.Number` (`rrnrule/rule_test.go::TestTypesThatReadTextFail`,
  `TestTypedFieldInARequest`). Their default messages name the field only
  (`rrnrule/rule_test.go::TestMessages`).
- **Query filters.** With `QueryInto`, `Any` fails a typed default as soon as the query has a parameter,
  and the request then loses data or fails. The guide says to bind the number as a `*string`, and what
  happens to the other parameters (`rrnrule/query_test.go`).
- **Untrusted input.** `Parse` keeps at most 11 bytes that are not separators in a fixed buffer,
  and reads on only to reject the twelfth. `ParseDigits` checks the length before it reads a
  byte; `Format` returns a text that is not 11 ASCII digits as it is. `UnmarshalText` and `Scan`
  read through them. None of these panics on any input (`fuzz_test.go::FuzzParse`, whose corpus
  runs in `scripts/kit ci`; it covers the parsers, `Clean` and `Format`). `Clean` reads the whole
  input and allocates what it keeps, so a long input costs time in its length and memory in what
  is kept. A failing input that the fuzzing writes under `testdata/fuzz` is looked at as any
  number here is, before it is committed.
- **The repository's numbers.** Every number-shaped value in every tracked file, in every file
  name and in the text of every symbolic link is listed in the fixtures' `synthetic.json`, with
  one exception: inside a longer run of digits, a value the register never assigns needs no
  entry. Every listed value follows the owner's rule: a valid number is for a birth year from
  2090 to 2099, complete or not; every other is one the register never assigns, for a wrong check
  digit, a sequence of 000 or 999, a month outside the four bands, or a date that does not exist
  with a day of 1 to 31. Each number is what PHP's `create` makes of its inputs, with a kind the
  format knows, and each derived value what its named rule makes, or, for the one rule that says
  so, the input of the case it names. No tracked file builds a birthday from a date before 2090,
  or from an unknown year, outside a line of Go code whose line comment says it makes no number,
  with the count of its calls and the reason; a marker in a string, in a file that is not Go, or
  with another count has no authority. A call of PHP's `create` in a guide is judged from its
  inputs, in the order the owner's rule reads them, the date before the sequence, and no number
  for a passed date or an unknown year is worked out to judge it: a sequence PHP picks itself is
  classed as such, not supplied. The scan reads the files as text, not through the package's
  parser and not with Go's syntax, and reports a place and a category: the file by its number in
  git's list, the line and the byte, and fixed words, never a number, a path, a key, a call, a
  count read from the file, or an error's message (`synthetic_test.go::TestNoRealPersonsNumber`,
  which the tests at the end of that file check, and whose failure messages keep to the same).
  It leaves alone a token of 40 or 64 hexadecimal characters with a letter in it, and the
  fourteen digits of the time in a Go pseudo-version by Go's own grammar where the file has a
  version: a version field of a directive of `go.mod`, or of a record of `go.sum`. Everything
  else in those two files is read. It does not find a number split across lines, built at run
  time, or encoded in a way it does not decode.
- **Supply chain.** The `rrn` package imports the standard library only. `rrnrule` adds
  `go.laravel.com`; `govulncheck` runs in `scripts/kit ci`.

## What the package does not protect

- **`fmt` where it does not reach the `Number`.** `fmt` calls `Format` with every verb it hands to
  the type, for a `Number` as the operand, through a pointer to a `Number`, and in an exported
  field, as long as no unexported field that is not an embedded struct is on the way. It prints
  the raw bytes in five other operations: `%p`, which gives the address of a pointer, a slice, a
  map, a channel, a function or an unsafe pointer and, for any other value, a diagnostic
  `%!p(type=value)` that prints the value as reflection sees it; `%w` outside `fmt.Errorf`, and in
  `fmt.Errorf` for a value that is not an error, which writes `%!w(type=value)` and the value as
  reflection sees it; a verb for basic types given to a pointer inside a struct, a slice or a map
  that points to another value than a `Number`, which writes a diagnostic and the whole value
  again as reflection sees it; a `Number` in an unexported field of a struct without a method of
  its own, which every verb but `%T` prints as bytes; and an exported `Number` behind an
  unexported field that is not an embedded struct, which prints as bytes with every verb. In a
  diagnostic `fmt` asks no method, and it asks none behind an unexported field. An error prints
  its `Format` method's text if it has one, and else its `Error` method's, with `%v`, `%s`, `%+v`,
  `%x`, `%X` and `%q`, and with `%w` in `fmt.Errorf`. The guide says to pass `n.String()` when
  the format string is not under the application's control
  (`redaction_test.go::TestFmtPrintsRawBytesWhereItCannotReachTheNumber`,
  `TestFmtDoesNotReachANumberBehindAnUnexportedField`,
  `TestAnErrorHoldingANumberPrintsItsMessage`).
- **A `Number` inside a value that is logged or marshaled.** `slog`'s text handler writes the
  text of a `TextAppender` or a `TextMarshaler`, a byte slice as text, an error's message, and
  any other value as `fmt` prints it with `%+v`: so it prints a `Number` in an exported field of
  an ordinary struct redacted, and the bytes of one in an unexported field. `slog`'s JSON handler
  marshals a value as `encoding/json` does: an error's message, unless the error has a
  `MarshalJSON` method, and otherwise what its fields and methods say. So it writes the number of
  a `Number` in an exported field, also behind a pointer to the struct, and leaves an unexported
  field out. A handler's output is the handler's decision, before or after it resolves
  attributes. Log such a value by its fields
  (`redaction_test.go::TestSlogJsonHandlerMarshalsAnEnclosingValue`,
  `TestSlogHandlersOfAValueWithAnUnexportedNumber`,
  `TestSlogHandlersWriteWhatAMethodOfTheValueSays`).
- **Outside the package.** The application's own logs of request bodies, access logs with a query string,
  browser history, and error bags: the guide says to send a number in a request body, to keep it out of
  flashed input with `DontFlash`, and out of field names, map keys and labels, which the framework puts
  into error messages.
- **Issuance.** The package checks the format the pinned PHP package checks. It does not know whether the
  register assigned a number, and it does not check every number the register's own rules describe.

## Release evidence

Before a release: `TestNoRealPersonsNumber` passes on the tracked files and the fixtures' inventory,
`FuzzParse` has run for a few minutes on the candidate, and an independent `review-port` audit and a
security review, by sessions that did not write the package, are recorded in the release pull request.
