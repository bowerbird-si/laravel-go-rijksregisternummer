# laravel-go-rijksregisternummer

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-rijksregisternummer/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-rijksregisternummer/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-rijksregisternummer) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-rijksregisternummer/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20185%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`setbased/rijksregisternummer`](https://github.com/SetBased/php-rijksregisternummer): validate, format, parse and create Belgian national register numbers (rijksregisternummers, bisnummers and self-assigned numbers) for Go and Laravel for Go. Community package, not affiliated with Laravel. A number such as `93.09.17-003.77` has 11 digits: the birth date, a sequence number and two check digits. The `rrn` package parses, checks, formats and creates numbers with the standard library only; `rrnrule` adds validation rules for Laravel for Go. The tests compare the output with fixtures that the PHP package generates.

**Status:** alpha. The API may still change before 1.0.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-rijksregisternummer
```

```go
package rrn_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The numbers in the examples are made up: they are for birth dates in the
// 2090s, which nobody is born in yet.

// The quick start: the README shows this example, and CI runs it.
func Example() {
	n, err := rrn.Parse("93.09.17-003.77")
	if err != nil {
		log.Fatal("not a register number")
	}
	birthday, _ := n.Birthday()
	fmt.Println(n.HumanFormat(), birthday, n.Gender())
	// Output:
	// 93.09.17-003.77 2093-09-17 M
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles and runs it. The package name is
`rrn`. Every number in this README and in the guide is made up and cannot be anybody's today.

A register number is personal data, so `fmt` prints `xx.xx.xx-xxx.xx` for a nonzero `Number` with
every verb it hands to the type, `log/slog`'s built-in handlers log the same for a nonzero `Number`
given as an attribute, and no error of the parsers contains one. Ask for the number with `HumanFormat` or
`Digits` when the application means to use it:

```go
n := rrn.MustParse("93091700377")
fmt.Println(n)               // xx.xx.xx-xxx.xx
fmt.Println(n.HumanFormat()) // 93.09.17-003.77
fmt.Println(n.Digits())      // 93091700377
```

To create a number, and to learn why one was rejected:

```go
n, err := rrn.Create(rrn.BornOn(2094, time.June, 30), 2, rrn.KindRijksregisternummer) // 94.06.30-002.76
_, err = rrn.ParseDigits("93091700378") // rrn.ErrInvalidChecksum
```

In a Laravel for Go app, check a submitted field with a rule:

```go
func (f *RegistrationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any()),
	)
}
```

See [Validation in Laravel for Go](docs/validation.md) for the two rules, the field types they accept and
how to keep the number out of the session.

## PHP parity

<!-- kit:parity -->
Follows [setbased/rijksregisternummer](https://github.com/SetBased/php-rijksregisternummer) 1.6.1 (commit `b1a3f85c7bfa`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 44 | 37 | 7 | 0 | 185 | 2026-12-07 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-rijksregisternummer/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

Each difference is a `diverged` row in [`parity.toml`](parity.toml). The conformance tests run every
case PHP answered, and a case where Go answers differently fails unless it is a listed difference. The
reasons are in
[`design/decisions/0001-stricter-than-php.md`](design/decisions/0001-stricter-than-php.md) and
[`design/decisions/0002-value-type-and-privacy.md`](design/decisions/0002-value-type-and-privacy.md).

- **Cleaning takes a mode, not a pattern.** PHP's `clean()` and the `Rijksregisternummer` constructor
  take any PCRE pattern as `$formattingCharacters`. Go's `Clean` takes a typed `CleanMode`:
  `rrn.Separators` (dots, dashes and spaces, PHP's default `'/[\.\-\ ]/'`) or `rrn.NonDigits` (PHP's
  `'/\D/'`). `Parse` cleans with `Separators`; for the other mode, call
  `rrn.ParseDigits(rrn.Clean(s, rrn.NonDigits))`. So Go cannot remove digits, and has no pattern that
  fails to compile, where PHP's `clean()` returns an empty string. PHP also takes `null`, which a Go
  `string` cannot hold.
- **An impossible month is `false`, not an exception.** For a number whose check digits match but whose
  month digits are outside 00-12, 20-32, 40-52 and 60-72, such as `93131700110`, PHP's `isValid()`
  throws `FallenException`. Go's `ValidDigits` returns `false`, and `ParseDigits` returns
  `rrn.ErrInvalidMonth`.
- **No trailing newline.** PHP's regular expression ends in `$`, which accepts one trailing newline:
  `isValid("93091700377\n")` is `true`, `format()` drops the newline and formats the number, and the
  constructor keeps it in `machineFormat()`. Go wants exactly 11 digits everywhere: `ValidDigits`
  returns `false`, `Format` returns the text unchanged, and `ParseDigits` and `Parse` return
  `rrn.ErrInvalidLength`.
- **`Create` checks its input.** PHP's `create()` and `computeCheckDigits()` make a number of whatever
  they are given: an impossible date such as 30 February, a sequence of 0, 999 or more or below 0, a
  year outside 1900 to 2099 (PHP reads the third and fourth character of the year: 1899 and 2199
  give a number whose year digits are 99), or text that is not a date. For an unknown type they
  throw `FallenException`. The object's `Rijksregisternummer::create()` throws
  `UnexpectedValueException` for a number `isValid()` rejects, and returns the others. Go's `Create`
  and `ComputeCheckDigits` return `rrn.ErrInvalidDate`, `rrn.ErrSequenceOutOfRange`,
  `rrn.ErrYearOutOfRange` or `rrn.ErrInvalidKind` instead, and every number `Create` returns passes
  `Parse`.
- **`String` never gives the number.** PHP's `__toString()` returns `93.09.17-003.77`. Go's `String`
  and `GoString` return `xx.xx.xx-xxx.xx` for a number, and an empty string for the zero value, so
  `fmt` prints that for a nonzero `Number` with every verb it hands to the type, and `log/slog`'s
  built-in handlers log it for a nonzero `Number` given as an attribute.
  [Security and privacy](docs/security.md) says where each stops, and how to keep the number out of
  a value that holds one. `HumanFormat` returns what PHP's `__toString()` and `humanFormat()` return.

## Installation and configuration

```sh
go get github.com/bowerbird-si/laravel-go-rijksregisternummer
```

There is nothing to configure. Import `github.com/bowerbird-si/laravel-go-rijksregisternummer` for the
`rrn` package, which uses the standard library only, and
`github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule` for the validation rules. The
[guide](docs/index.md) covers [getting started](docs/getting-started.md),
[validation](docs/validation.md) and [migrating from PHP](docs/migrating-from-php.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-rijksregisternummer` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

The `rrn` package needs Go 1.27 or later and nothing else. Only `rrnrule` uses the framework.

<!-- kit:counts -->
87 tests · 185 PHP fixtures · 1 fuzz target (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-rijksregisternummer`](https://github.com/bowerbird-si/laravel-rust-rijksregisternummer): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests of every size are welcome: bug reports, failing test cases, docs fixes and new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first. Please use only made-up numbers in issues and tests, never a real person's.

## Credits

Based on [setbased/rijksregisternummer](https://github.com/SetBased/php-rijksregisternummer) (MIT). Its
licence notice is in [NOTICE](NOTICE).

## Status and licence

Alpha. Install it with `go get github.com/bowerbird-si/laravel-go-rijksregisternummer`. Maintenance status is
active. MIT licence, see [LICENSE](LICENSE).

Community package, not affiliated with Laravel.
