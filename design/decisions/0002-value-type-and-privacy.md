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
- `String`, `GoString`, `Format` and `LogValue` return `xx.xx.xx-xxx.xx`, and an empty string for the
  zero value. `fmt` prints that for a `Number` with every verb it hands to the type, and `slog`'s
  built-in handlers log it for a nonzero `Number` given as an attribute. `HumanFormat`
  (`yy.mm.dd-nnn.cc`) and `Digits` give the number to code that asks for it. (The first release
  audit found that `%d` and `%c` printed the digits and that both `slog` handlers logged the
  number. The second found the promise wider than what `fmt` keeps, so the next bullet says where
  it stops.)
- `fmt` prints the raw bytes where a verb does not fit a value and it writes a diagnostic
  `%!verb(type=value)`: for `%p`, and for `%w` in `fmt.Sprintf`, given to a `Number` or to a value
  that holds it, is no error and has no pointer in it; for a verb for basic types given to a
  pointer inside a struct, a slice or a map; and in an unexported field of another struct without
  a `Format` method. A log handler that does not resolve a `LogValuer` attribute decides itself
  what it writes; `Resolve`, `String` and `fmt` all give the redacted form. The guide says so,
  and says to pass `n.String()` where the format string or the handler is not under the
  application's control. A value that holds a `Number` is marshaled as it is marshaled: JSON of
  an enclosing struct, and `slog`'s JSON handler for one, write the number through
  `MarshalText`. Split storage of the digits was considered and not done: a reader who knows the
  type can put any two arrays together.
- No error message and no panic contains the input. The sentinels have fixed messages, `Scan` names
  the kind of a value it cannot read, never the value (a type's name can carry a struct tag), and
  `MustParse` panics with a fixed prefix and the error's message.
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
  where the application needs it, and to log a struct that holds a `Number` by its fields.
- Changing what `String`, `Format`, `LogValue`, `MarshalText` or `Value` write is a breaking change.
