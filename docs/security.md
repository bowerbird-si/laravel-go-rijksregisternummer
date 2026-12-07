# Security and privacy

A Belgian national register number is personal data. This page says what the package does to keep one from leaking, and what is left to the application.

The package reads a fixed format of 11 digits with the standard library only: it has no secret, no
storage and no network, and it sends nothing anywhere. The threat model behind this page, with the
tests that hold each control, is in [`design/threat-model.md`](../design/threat-model.md).

## Trust boundaries

- **Input.** A number arrives in a request body, a query string, a form, a database column or a
  file. The application decides who may send one. The package reads it as text, or as 11 digits, and
  rejects everything else with an error. No input makes it panic.
- **Output.** A number can leave through logs, error messages, error reports, responses, the
  session and the database. The package keeps it out of the first two on its own. For the others,
  the application decides, and the package says when it writes one.

## What the package does

- **It does not print a number by accident.** `fmt` gives `xx.xx.xx-xxx.xx` for a `Number` it can
  reach: as a value, through a pointer, in an exported field, in a slice or in a map, with every
  verb it hands to the type. `log/slog` logs the same for a `Number` given as an attribute's value.
  `HumanFormat` and `Digits` give the number to code that asks for it.
- **Its errors do not name the input.** Every error is one of eight sentinels with a fixed message.
  `Scan` names the kind of a value it cannot read, never the value. `MustParse` panics with the
  error's message only.
- **Its validation rules fail what they cannot trust.** `rrnrule.Any` and `rrnrule.Digits` fail every
  value that is not the text that was submitted: a field typed `rrn.Number` bound from request input,
  a named string type with `UnmarshalText`, and `json.Number`. Their default messages name the
  field only.
- **It checks its own numbers.** Every number in this repository is made up and listed in the test
  fixtures' inventory. A test fails when a tracked file holds a valid number that the inventory does
  not list, or when a listed number could be somebody's: a valid number here is for a birth date
  nobody has yet, or is one the register never assigns. That guarantee is for a time: it is reviewed
  before the first of those birth years.

## What the application must still do

- **`fmt` where it does not reach the `Number`.** It prints the raw bytes with `%p` and `%w`, on
  the `Number` or on any value that holds it, and in what it prints for a verb a value cannot
  answer, such as `%s` given to a pointer inside a struct. It does the same for a `Number` in an
  unexported field of another struct that has no `Format` method; a `String` method alone covers
  `%v`, `%s` and `%+v`. Don't format a `Number`, or a value that holds one, with a format string
  you don't control: pass `n.String()`.
- **A value that holds a `Number`.** JSON of it, and `slog`'s JSON handler for it, write the number
  through `MarshalText`. Log such a value by its fields, or give it a `LogValue` method.
- **A response or a column.** `MarshalText` writes the human form and `Value` the digits. A `Number`
  in a response is sent on purpose; one in a column is kept. Send and store it only where the
  application needs it, and for as long as it needs it.
- **The transport.** Send the number in a request body. A query string is stored in a browser's
  history and in access logs, whoever logs it.
- **The session.** When a browser form fails validation, Laravel flashes the submitted fields.
  Keep the number out with `DontFlash`: see [Validation in Laravel for Go](validation.md).
- **Names.** Do not use a number as a field name, a map key or a label. The framework puts those
  into its messages and under `errors`, so a number there comes back in the response.
- **Query filters.** A filter value that fails its rules is dropped, and the request goes on with
  the default: 200. It gets a 400 instead when the parameter cannot be dropped because the field
  is required, or when the default it falls back to fails a rule. When the number must constrain
  a lookup, check that the filter holds one before the lookup.
- **Messages you write.** The rules' default messages name the field only. A `Message` text, a label
  or a `rule.Message` text of your own can name anything: keep the number out of them.
- **Issuance.** The package checks the format the PHP package checks. It does not know whether the
  register assigned a number, and it rejects a bisnummer whose day field is above 31, a shape
  Belgium's social security register documents. Accepting such a number is the application's call.

## Reporting a vulnerability

Report privately, as [SECURITY.md](../SECURITY.md) says.
