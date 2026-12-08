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

- **Printing and logging.** The package's own printing methods never give the number: `String`,
  `GoString`, `Format` and `LogValue` return `xx.xx.xx-xxx.xx` for a number, and an empty string
  for the zero value. So `fmt` prints that for a nonzero `Number` with every verb it hands to the
  type, and the built-in handlers of `log/slog` log it for a nonzero `Number` given as an
  attribute (`redaction_test.go::TestEachPrintingMethodNeverGivesTheNumber`, `TestFmtNeverPrintsANumber`,
  `TestSlogNeverLogsANumber`).
  `HumanFormat` and `Digits` give the number to code that asks for it. What `fmt` and `slog`
  write where they do not call those methods is no promise of the package: `redaction_test.go`
  pins how they treat a `Number` today, so that a change in Go is seen and the guide is read
  again.
- **Errors and panics.** No error message contains the input: the sentinels have fixed messages, `Scan`
  builds its error from the kind of a value it cannot read and never the value, and `MustParse`
  panics with a fixed prefix and the error's message
  (`privacy_test.go::TestErrorsNeverContainTheInput`, `TestCleanedDigitsAreInNoMessage`,
  `TestScanNamesTheKindNotTheValue`; the panic is exercised by `rrn_test.go::TestMustParse` and by
  `TestCleanedDigitsAreInNoMessage`, for a text with separators too).
- **Intentional serialization.** `MarshalText` and `AppendText` write the human form, and `Value` writes
  the digits, for JSON and SQL. The docs say that a `Number` in a response or a column is a decision to
  send or keep personal data.
- **The validation rule.** When a rule runs, for a field that is present and not blank after the
  middleware, `rrnrule.Any` and `rrnrule.Digits` fail every value they cannot trust to be the
  submitted text: a field typed `rrn.Number` bound from request input, a named string type with
  `UnmarshalText`, and `json.Number` (`rrnrule/rule_test.go::TestTypesThatReadTextFail`,
  `TestTypedFieldInARequest`). Their default messages are fixed text, the same for every field:
  a field inside a map is named by a key that was submitted, and a message that named the field
  would carry it, as the label the framework makes from the path when the field has none, and
  through `:index` and `:position`, which come from the first of the path's keys and indices that
  reads as an integer, in a message or in a label you set
  (`rrnrule/rule_test.go::TestANumberAsAMapKeyIsInNoMessage`, `TestMessages`,
  `TestALabelIsInMessagesOnly`, `TestTheFrameworksPlaceholders`, `TestQueryIntoWithAMap`).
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
- **The repository's numbers.** Every number in the repository is made up. Every number-shaped
  value in every tracked file, in every file name and in the text of every symbolic link is
  either listed in the fixtures' `synthetic.json`, as PHP's `create` makes it from made-up
  inputs or as a named rule derives it, or one the register never assigns by the fixtures
  owner's rule, which the Go scan applies with arithmetic of its own. Each number of the
  inventory is for a year from 2090 on, which nobody is born in yet, or is one that rule never
  assigns: the first check of the scan holds the inventory to it. No tracked file builds a
  number from a date that has passed or from an unknown year, outside a line of Go code whose
  line comment says it makes no number. The scan is a backstop, not a proof: it reads the files
  as text and names a finding by the file's number in git's list, the line and the byte, never
  by what it found (`synthetic_test.go::TestNoRealPersonsNumber`; the tests at the end of that
  file check the scan itself). It does not find a number split across lines, built at run time,
  or encoded in a way it does not decode, and it is reviewed before 2090.
- **Supply chain.** The `rrn` package imports the standard library only. `rrnrule` adds
  `go.laravel.com`; `govulncheck` runs in `scripts/kit ci`.

## What the package does not protect

- **Anything that does not call the package's printing methods.** A value that holds a `Number`,
  a verb `fmt` keeps for itself, and a log handler of the application's write what they write,
  and that can be the number: JSON of an enclosing struct, and `slog`'s JSON handler for one,
  write the number of an exported field (`redaction_test.go::TestSlogJsonHandlerMarshalsAnEnclosingValue`).
  The guide says to pass `n.String()` at a boundary the application does not control, and to log
  a value that holds a `Number` by its fields.
- **Outside the package.** The application's own logs of request bodies, access logs with a query string,
  browser history, and error bags: the guide says to send a number in a request body, to keep it out of
  flashed input with `DontFlash`, and out of field names, map keys and labels. `DontFlash` keeps a
  field's value out of the old input only: the errors of a failed browser form are flashed under each
  field's path, and the map around a listed field stays in the old input, its keys with it
  (`rrnrule/rule_test.go::TestAFailedBrowserFormFlashesTheErrors`). The framework names a field by
  its path under `errors`, and a rule of its own can name the field by its label, set or made from
  its path, as can any message with `:attribute`, and another field by its label when it compares
  two. Of the old input, the framework leaves out itself only the fields named `password`,
  `password_confirmation` and `current_password`, and the top-level `_form`. The errors of a failed
  validation go in the bag that validation names with `ValidateIn` and, when it names none, in the one a
  top-level `_form` names, which a visitor chooses, or else in the bag that is current when the response
  is written: the guide says to name the bag on the validation that can fail, and to return its failure
  at once.
- **Issuance.** The package checks the format the pinned PHP package checks. It does not know whether the
  register assigned a number, and it does not check every number the register's own rules describe.

## Release evidence

Before a release: `TestNoRealPersonsNumber` passes on the tracked files and the fixtures' inventory,
`FuzzParse` has run for a few minutes on the candidate, and an independent `review-port` audit and a
security review, by sessions that did not write the package, are recorded in the release pull request.
