# 1. Be stricter than PHP where PHP accepts what is not a number

Date: 2026-12-05

## Context

setbased/rijksregisternummer 1.6.1 answers some inputs in a way a caller cannot rely on, found by
recording PHP's answers while porting it:

- `clean()` and the `Rijksregisternummer` constructor take any PCRE pattern as
  `$formattingCharacters`. A pattern can remove digits, and a pattern that does not compile makes
  `clean()` return an empty string.
- `isValid()` throws `FallenException` for a number whose check digits match and whose month digits
  are outside 00-12, 20-32, 40-52 and 60-72, such as `83131700162`, instead of returning `false`.
- `isValid()` checks the text with `/^\d{11}$/`, and `$` matches before a final newline. So
  `isValid("93091700377\n")` is `true`, `format()` drops the newline and formats the number, and the
  constructor keeps the newline in `machineFormat()`.
- `create()` and `computeCheckDigits()` check nothing. They make a number of an impossible date, a
  sequence of 0, 999 or more or below 0, and text that is not a date. A year outside 1900-2099 is read
  by its third and fourth character: 1899 and 2199 give a number whose year digits are 99. An unknown
  type throws
  `FallenException`. The object's `create()` throws `UnexpectedValueException` for a result its own
  `isValid()` rejects, and returns the others.

A port promises PHP's behaviour, and each difference has to be a reviewed decision.

## Decision

- `Clean` takes a typed `CleanMode`: `Separators`, PHP's default, or `NonDigits`, PHP's `/\D/`.
  `Parse` cleans with `Separators`. Another cleaning is `ParseDigits(Clean(s, mode))`, or the caller's
  own code followed by `ParseDigits`. A mode other than the two removes nothing.
- `ValidDigits` returns `false` and `ParseDigits` returns `ErrInvalidMonth` for an impossible month.
  No function panics on input.
- Every parser, `Format` included, wants exactly 11 ASCII digits after cleaning. A trailing newline
  makes the text 12 bytes, `ErrInvalidLength`; a retained tab or slash in 11 bytes is
  `ErrInvalidCharacters`. `Format` returns such text unchanged.
- `Create` and `ComputeCheckDigits` check their input and return `ErrInvalidKind`,
  `ErrYearOutOfRange`, `ErrInvalidDate` or `ErrSequenceOutOfRange`. The birthday is a typed `Birth`
  made with `BornOn`, `BornInYear` or `BornUnknown`; the zero `Birth` is `ErrInvalidDate`, so a
  forgotten birthday does not become a number for an unknown birthday. Every number `Create` returns
  passes `Parse`.
- `ParseDigits` reports one sentinel error per check, in PHP's order of checks: length, characters,
  check digits, month, date, sequence. None of them contains the input.
- The PHP results are kept as fixtures, shared with the Rust port. `conformance_test.go` runs every
  case and fails on a case where Go answers differently unless it is listed as a divergence.

## Consequences

- Six rows of `parity.toml` are `diverged` for these reasons, and the README lists each one.
- Text that PHP accepts and Go rejects was never 11 digits, or never a number. Code that relied on
  it needs to clean its input first.
- A caller who used a custom PHP pattern has to write the cleaning in Go.
- If a later PHP release changes one of these answers, the conformance test fails, and the row is
  looked at again; a change to Go's answer is a breaking release.
