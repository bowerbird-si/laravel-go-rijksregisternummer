# Security and privacy

A Belgian national register number is personal data. This page says what the package does to keep one from leaking, and what is left to the application.

The package reads a fixed format of 11 digits with the standard library only: it has no secret, no
storage and no network, and it sends nothing anywhere. The threat model behind this page, with the
tests that hold each control, is in [`design/threat-model.md`](../design/threat-model.md).

## Trust boundaries

- **Input.** A number arrives in a request body, a query string, a form, a database column or a
  file. The application decides who may send one. The package reads it as text, or as 11 digits,
  and rejects everything else with an error. Empty input gives the zero value through
  `UnmarshalText`, and SQL `NULL` through `Scan`; an empty string through `Parse`, `ParseDigits` or
  `Scan` is `rrn.ErrInvalidLength`. The functions that read a value do not panic on any input.
  `MustParse` panics on purpose, with a fixed prefix and the error's message, and nothing of the
  input.
- **Output.** A number can leave through logs, error messages, error reports, responses, the
  session and the database. The package keeps a `Number` itself out of the first two when it is
  printed or logged as it is. A value that holds one, a format string that does not reach the
  `Number`, and a log handler the application supplies, are the application's. For the rest, the
  application decides, and the package says when it writes one.

## What the package does

- **Its own printing methods never give the number.** `String`, `GoString`, `Format` and
  `LogValue` return `xx.xx.xx-xxx.xx` for a nonzero `Number`, and an empty string for the zero
  value. So `fmt` prints `xx.xx.xx-xxx.xx` for a `Number` with every verb it hands to the type,
  and `log/slog`'s built-in handlers log it for a `Number` given as an attribute's value
  (`redaction_test.go`). `MarshalText` is the method that writes the number, for JSON.
  `HumanFormat` and `Digits` give it to code that asks for it.
- **Its errors do not name the input.** The parsers and the constructors return one of eight
  sentinels with a fixed message. `Scan` builds one error from the kind of a value it cannot
  read, never from the value. `MustParse` panics with a fixed prefix and the error's message.
- **Its validation rules fail what they cannot trust, when they run.** A rule runs for a field
  that is present and not blank; through a request, after the framework's `TrimStrings`
  middleware. It then fails every value that is not the text that was submitted: a field typed
  `rrn.Number` bound from request input, a named string type with `UnmarshalText`, and
  `json.Number`. Their default messages are fixed text, and name no field and no value.
- **It checks its own numbers.** Every number in this repository is made up. Each is listed in the
  test fixtures' inventory, `testdata/conformance/synthetic.json`, or is one the register never
  assigns, by the fixtures owner's rule. A number of the inventory is for a birth year from 2090
  to 2099, which nobody is born in yet, or is one the register never assigns by that rule. A test
  fails when a tracked file, a file name or the text of a symbolic link holds a number-shaped
  value that is neither, and when a file builds a number from a date that has passed or from an
  unknown year. The scan is a backstop, not a proof: it reads text, and it is reviewed before
  2090.

## What the application must still do

- **Anything that does not call those methods.** A value that holds a `Number`, a verb `fmt` keeps
  for itself, and a log handler of your own write what they write, and that can be the number:
  JSON of an enclosing struct, and `slog`'s JSON handler for one, write the number of an exported
  field. Pass `n.String()` to a boundary you don't control: it is a string already, and nothing is
  done to it. Log a value that holds a `Number` by its fields, or give its type a `LogValue`
  method. `redaction_test.go` pins how `fmt` and `slog` treat a `Number` today; the package
  promises only what its own printing methods return.
- **A response or a column.** `MarshalText` writes the human form and `Value` the digits. A `Number`
  in a response is sent on purpose; one in a column is kept. Send and store it only where the
  application needs it, and for as long as it needs it.
- **The transport.** Send the number in a request body. A query string can be stored in a browser's
  history and in access logs: that depends on the browser and on the logging.
- **The session.** When a browser form fails validation, Laravel flashes the submitted fields, and
  the errors. `DontFlash` keeps a field's value out of the old input, for each path it lists. It does
  not keep the errors out: each is in the session under its field's path. And it leaves the map
  around a field it lists: the old input still holds the map, the key in it. The framework leaves
  out, itself, the fields named `password`, `password_confirmation` and `current_password`, at any
  depth, and the top-level `_form`. The errors of a validation that names no bag, as `Validate` does,
  go in the bag a top-level `_form` names, and a visitor chooses that value. The body methods
  `Validate`, `ValidateInto`, `ValidateIn` and `ValidateIntoBag` each select a bag. `QueryInto` leaves
  the bag unchanged. A failure without an explicit bag or `_form` takes the bag that is current
  when the response is written. Name the bag on the validation that can fail, as `ValidateIn` does,
  and return the failure before another body validation runs. See
  [Validation in Laravel for Go](validation.md).
- **Names.** Do not use a number as a field name, a map key or a label. The framework puts the
  field's path, with a submitted key in it, under `errors` of a 422 and of the 400 a filter answers,
  and into the session's errors, and it leaves a submitted key in the old input for as long as the
  map around it is flashed. A rule of the framework's can name a field by its label, which comes
  from its name, its path or a label set on it, and can name another field that way when it compares
  two. So a number there can come back in the response and in the session. The package's rules
  name no field in their default messages: a field inside a map is named by a key that was
  submitted.
- **Query filters.** A filter value that fails its rules is dropped, and the request goes on with
  the default: 200. It gets a 400 instead when the parameter cannot be dropped because the field
  is required, or when the default it falls back to fails a rule. When the number must constrain
  a lookup, check that the filter holds one before the lookup.
- **Messages you write.** The rules' default messages are fixed text. A `Message` text, a label or
  a `rule.Message` text of your own can name anything. The framework replaces the placeholders of the
  message, in one pass, with a label in which `:index` and `:position` are replaced first:
  `:attribute` is the field's label, or, for a field without one, a label it makes from the path,
  which holds a submitted map key. `:index` and `:position` come from the first of the field's keys
  and indices that reads as an integer, in a label you set or not, so they name a submitted key
  too; for `:position` one more than the largest int is the smallest. Keep the number out of them
  and out of labels, and write them as fixed text.
- **Issuance.** The package checks the format the PHP package checks. It does not know whether the
  register assigned a number, and it rejects a bisnummer whose day field is above 31 when the month
  is known, a shape Belgium's social security register documents; with an unknown month the day
  digits may be 00 to 99. Accepting such a number is the application's call.

## Reporting a vulnerability

Report privately, as [SECURITY.md](../SECURITY.md) says.
