# 2. One value type that keeps the number out of logs

Date: 2026-12-05

## Context

PHP passes numbers around as strings, or as a `Rijksregisternummer` object whose `__toString()`
returns the number. Go needs a value that cannot hold an invalid number, and has to choose what each
of its text interfaces writes:

- `String` and `GoString`, which `fmt` calls for `%v`, `%s` and `%#v`, and so every logger and error
  message that formats a value;
- `MarshalText` for JSON and form data;
- `driver.Valuer` for the database.

A national register number is personal data: it identifies a person and gives their birth date and
gender. A number that ends up in a log, an error report or a panic message is a leak.

## Decision

- `Number` holds 11 validated ASCII digits in an unexported array. It is comparable and copies by
  value. The zero value means "no number": `IsZero` reports it, `HumanFormat` and `Digits` return an
  empty string, and the getters return zero values and `false`.
- `String` and `GoString` return `xx.xx.xx-xxx.xx`, and an empty string for the zero value. `fmt`
  never prints a number, inside a struct, a slice or a map either. `HumanFormat` (`yy.mm.dd-nnn.cc`)
  and `Digits` give the number to code that asks for it.
- No error message and no panic contains the input. The sentinels have fixed messages, `Scan` names
  the type of a value it cannot read, not the value, and `MustParse` panics with the error's message
  only.
- `MarshalText` writes the human format, the form people read, and the zero value as empty text.
  `UnmarshalText` reads what `Parse` reads, and empty text gives the zero value. The package doc says
  that a `Number` in a response is a decision to send personal data.
- `driver.Valuer` writes the 11 digits, which fit a `CHAR(11)` column. The zero value is `NULL`. `Scan`
  reads what `Parse` reads and rejects an empty string, so an empty column never turns into `NULL` by a
  read and a write. On an error, `UnmarshalText` and `Scan` leave the variable as it was.
- Parsing does not allocate, so validating a number leaves no copy of it on the heap.

## Consequences

- `String` differs from PHP's `__toString()`; `parity.toml` lists it as `diverged`, and the README and
  the migration guide point to `HumanFormat`.
- A developer who prints a number while debugging sees `xx.xx.xx-xxx.xx` and has to call
  `HumanFormat`. That is the point.
- JSON and the database still carry the number. The guide says so, and says to store and send it only
  where the application needs it.
- Changing what `String`, `MarshalText` or `Value` write is a breaking change.
