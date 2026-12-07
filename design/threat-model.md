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

- **Printing and logging.** `String`, `GoString`, `Format` and `LogValue` give `xx.xx.xx-xxx.xx`, so
  `fmt` prints that for a `Number` it can reach, with every verb it hands to the type, and the
  built-in handlers of `log/slog`, with any handler that resolves a `LogValuer` attribute, log it
  for a `Number` given as an attribute (`redaction_test.go::TestFmtNeverPrintsANumber`,
  `TestSlogNeverLogsANumber`). The zero value prints and logs as an empty string. A handler that
  does not resolve attributes writes what it decides. `HumanFormat` and `Digits` give the number
  to code that asks for it. Where `fmt` does not reach the `Number` is listed below, and pinned by
  `redaction_test.go::TestFmtPrintsRawBytesWhereItCannotReachTheNumber`.
- **Errors and panics.** No error message contains the input: the sentinels have fixed messages, `Scan`
  builds its error from the kind of a value it cannot read and never the value, and `MustParse`
  panics with the error's message only (`privacy_test.go::TestErrorsNeverContainTheInput`,
  `TestScanNamesTheKindNotTheValue`; the panic is exercised by `rrn_test.go::TestMustParse`).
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
  name and in the text of every symbolic link is listed in the fixtures' `synthetic.json`, and
  every listed value follows the owner's rule: a valid number is for a birth year from 2090 to
  2099, complete or not; every other is one the register never assigns, for a wrong check digit,
  a sequence of 000 or 999, a month outside the four bands, or a date that does not exist with
  a day of 1 to 31. Each number is what PHP's `create` makes of its inputs, and each derived
  value what its named rule makes. No tracked file builds a birthday from a date before 2090, or
  from an unknown year, outside lines marked as making no number, with their reason. The scan
  reads the files as text, not through the package's parser and not with Go's syntax, and
  reports a place and a category, never a number, a path that holds one, a key or a call
  (`synthetic_test.go::TestNoRealPersonsNumber`, which the tests at the end of that file check). It does not
  find a number split across lines, built at run time, or encoded in a way it does not decode.
- **Supply chain.** The `rrn` package imports the standard library only. `rrnrule` adds
  `go.laravel.com`; `govulncheck` runs in `scripts/kit ci`.

## What the package does not protect

- **`fmt` where it does not reach the `Number`.** It prints the raw bytes with `%w`, on the
  `Number` or on any value that holds it by value, and with `%p` on a struct or an array that
  holds it; `%p` on a pointer, a slice or a map prints an address. It prints them too in its
  diagnostic for a verb a value cannot answer, such as `%s` given to a pointer inside a struct,
  and in an unexported field of another struct without a `Format` method. The guide says to pass
  `n.String()` when the format string is not under the application's control
  (`redaction_test.go::TestFmtPrintsRawBytesWhereItCannotReachTheNumber`).
- **A `Number` inside a value that is marshaled.** JSON of an enclosing struct, and `slog`'s JSON handler
  for one, write the number through `MarshalText`. Log such a value by its fields
  (`redaction_test.go::TestSlogJsonHandlerMarshalsAnEnclosingValue`).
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
