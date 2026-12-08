# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.1.0] - 2026-12-07

### Added

- `rrn.Number`, a valid Belgian national register number (rijksregisternummer, bisnummer or
  self-assigned number), built with `Parse`, `ParseDigits` and `MustParse`, or with `Create` from an
  `rrn.Birth` (`BornOn`, `BornInYear`, `BornUnknown`), a sequence number and an `rrn.Kind`.
- `Valid`, `ValidDigits`, `Clean` with `rrn.Separators` and `rrn.NonDigits`, `Format` and
  `ComputeCheckDigits`.
- The getters of PHP's object: `Birthday`, `BirthYear`, `BirthMonth`, `BirthDayOfMonth`,
  `CheckDigits`, `SequenceNumber`, `Gender`, `Kind`, `IsBis`, `IsRijksregisternummer`,
  `IsSelfAssigned` and `IsKnownBirthday`, with `HumanFormat` and `Digits` for the number itself.
- Sentinel errors that say why a number was rejected: `ErrInvalidLength`, `ErrInvalidCharacters`,
  `ErrInvalidChecksum`, `ErrInvalidMonth`, `ErrInvalidDate`, `ErrSequenceOutOfRange`,
  `ErrYearOutOfRange` and `ErrInvalidKind`. None contains the input.
- `String`, `GoString`, `Format` and `LogValue` give `xx.xx.xx-xxx.xx` (the empty string for the
  zero value), so `fmt` prints that for a nonzero `Number` with every verb it hands to the type,
  and `log/slog`'s built-in handlers log it for a nonzero `Number` given as an attribute.
- JSON and text encoding in the `yy.mm.dd-nnn.cc` form, and `database/sql` storage as 11 digits.
- The PHP parity fixtures, shared with `laravel-rust-rijksregisternummer`.
- `rrnrule`, validation rules for Laravel for Go: `Any` and `Digits`, each with a `Message` method.
  Their default messages are fixed text and name no field, because a field inside a map is named
  by a key that was submitted.
- The guides in `docs/`: getting started, validation in Laravel for Go, a cookbook, migrating from
  PHP, security and privacy, and troubleshooting; and the package's home page.
- Design decisions and a threat model in `design/`.
- The package scaffold.
