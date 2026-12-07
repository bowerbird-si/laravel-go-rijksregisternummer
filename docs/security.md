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
  printed or logged as it is; what `fmt` prints where it does not reach the `Number` is listed
  below. A value that holds one, and a log handler the application supplies, are the
  application's. For the rest, the application decides, and the package says when it writes one.

## What the package does

- **It does not print a number by accident.** `fmt` gives `xx.xx.xx-xxx.xx` for a nonzero `Number`
  with every verb it hands to the type: as a value, through a pointer, in an exported field, in a
  slice or in a map. `log/slog`'s built-in handlers log the same for a nonzero `Number` given as
  an attribute's value. The zero value prints and logs as an empty string. A handler that
  resolves a `LogValuer` attribute before it writes gets the same, and one that does not decides
  itself what to write. `HumanFormat` and `Digits` give the number to code that asks for it.
- **Its errors do not name the input.** The parsers and the constructors return one of eight
  sentinels with a fixed message. `Scan` builds one error from the kind of a value it cannot
  read, never from the value. `MustParse` panics with a fixed prefix and the error's message.
- **Its validation rules fail what they cannot trust, when they run.** A rule runs for a field
  that is present and not blank; through a request, after the framework's `TrimStrings`
  middleware. It then fails every value that is not the text that was submitted: a field typed
  `rrn.Number` bound from request input, a named string type with `UnmarshalText`, and
  `json.Number`. Their default messages name the field only.
- **It checks its own numbers.** Every number in this repository is made up and listed in the test
  fixtures' inventory. A test fails when a tracked file, a file name or the text of a symbolic
  link holds a number-shaped value that the inventory does not list. One value needs no entry: a
  number-shaped value inside a longer run of digits that the register never assigns. A test
  fails too when a listed number could be somebody's, or when a file builds a birthday from a
  date before 2090 or from an unknown year, outside a line of Go code whose line comment says
  it makes no number, with the count of its calls and the reason. A valid number here is for a
  birth year from 2090 to 2099; every other is one the register never assigns, for one of four
  reasons. The scan reads text, not Go's syntax, and reports a place and a category: the file by
  its number in git's list, the line and the byte, and fixed words; the failure messages of its
  own tests keep to the same. It leaves alone a token of 40 or 64 hexadecimal characters with a
  letter in it, a commit id or a checksum, and the fourteen digits of the time in a Go
  pseudo-version by Go's own grammar where the file has a version: a version field of a
  directive of `go.mod`, or of a record of `go.sum`. Everything else in those two files it
  reads. It does not find a number split across lines, built at run time, or written in a way it
  does not decode. That guarantee is for a time: it is reviewed before the first of those birth
  years.

## What the application must still do

- **`fmt` where it does not reach the `Number`.** For a `Number` as the operand, through a pointer
  to a `Number`, and in an exported field, also of a struct in one, and so on, as long as no
  unexported field that is not an embedded struct is on the way, `fmt` calls `Format` with every
  verb it hands to the type, and gets `xx.xx.xx-xxx.xx`, or the empty string for the zero value.
  In five other operations `fmt` prints the raw bytes instead:
  - **`%p`.** `fmt` keeps it, as it keeps `%T`, which gives the type's name only. `%p` gives the
    address of a pointer, a slice, a map, a channel, a function or an unsafe pointer; for any
    other value it writes a diagnostic, `%!p(type=value)`, and prints the value as reflection
    sees it. So `%p` of a `Number`, of a struct or of an array that holds one shows the bytes.
  - **`%w` outside its place.** `%w` is for an error in `fmt.Errorf`, where it writes what the
    error prints with `%v`: what its `Format` method says if it has one, and else what its
    `Error` method says. In `fmt.Sprintf`, `fmt.Fprintf` and `fmt.Printf`, and in `fmt.Errorf`
    for a value that is not an error, `%w` writes the diagnostic `%!w(type=value)` and prints
    the value as reflection sees it, with no method asked: with the bytes of a `Number`, and of
    any value that holds the `Number` by value, an error or a pointer to the `Number` included.
    A pointer to another value inside a struct, a slice or a map prints as an address there.
  - **Another verb that does not fit a pointer inside a value.** A verb for basic types, such as
    `%s`, given to a pointer inside a struct, a slice or a map that points to another value
    than a `Number`, writes a diagnostic, `%!s(*T=value)`, and prints the whole value again as
    reflection sees it, with the bytes of a `Number` behind that pointer. `%v` of the same
    value shows addresses only.
  - **An unexported field.** `fmt` asks no method of a struct for a value in an unexported
    field. A `Number` there prints its bytes with every verb but `%T`: as an array of codes
    with `%v` and `%d`, as the digits with `%s` and `%q`, and inside a diagnostic for each
    byte with a verb that fits no byte, such as `%t`. `%v` gives no diagnostic. A method of
    the struct's own comes first: `String` covers `%v`, `%s` and `%+v`, and `Format` every
    verb but `%p` and `%w`. A pointer directly to a `Number` is not this case: `fmt` calls
    `Format` through it.
  - **An unexported field on the way.** An exported `Number` behind an unexported field that is
    not an embedded struct prints as bytes too, with every verb `fmt` hands to the type: `fmt`
    asks no method from that field on. An unexported embedded struct does not stop it.

  An error without a `Format` method prints what its `Error` method says with `%v`, `%s`, `%+v`,
  `%x`, `%X` and `%q`; its other verbs print the error as reflection sees it. Don't format a
  `Number`, or a value that holds one, with a format string you don't control: pass `n.String()`.
- **A value that holds a `Number`.** `slog`'s text handler formats an ordinary struct as `fmt`
  does with `%+v`: it prints a `Number` in an exported field redacted, and the bytes of one in
  an unexported field. JSON of the value, and `slog`'s JSON handler for it, write the number
  through `MarshalText` where an exported field holds the `Number`, or a pointer to a struct
  that does; an unexported field is left out. Both handlers write an error's message, unless the
  error has a `MarshalJSON` method for the JSON handler. A type's own `MarshalText`, `MarshalJSON`
  or `Format` method decides what is written instead. Log such a value by its fields, or give it
  a `LogValue` method.
- **A log handler of your own, or a logging boundary you don't control.** What a handler writes is
  its decision, made before or after it resolves attributes. The built-in handlers resolve a
  `Number` attribute and write `xx.xx.xx-xxx.xx` for a nonzero `Number`, an empty string for
  the zero value; a handler of your own may write anything, and `Resolve`, `String` and `fmt`
  all give what `String` gives if it asks. Pass `n.String()` to a boundary you don't control: it
  is a string already, and nothing is done to it.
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
