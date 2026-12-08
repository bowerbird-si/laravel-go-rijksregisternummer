# laravel-go-rijksregisternummer

Validate, format, parse and create Belgian national register numbers in Go and Laravel for Go, ported from setbased/rijksregisternummer.

A port of [setbased/rijksregisternummer](https://github.com/SetBased/php-rijksregisternummer) 1.6.1.
A number such as `93.09.17-003.77` has 11 digits: the birth date, a sequence number and two check
digits. It is a rijksregisternummer, a bisnummer or a self-assigned number, told by the month digits.
The `rrn` package parses, checks, formats, creates and stores numbers using the standard library only.
The `rrnrule` package adds validation rules for Laravel for Go.

A register number is personal data, so `fmt` prints `xx.xx.xx-xxx.xx` for a nonzero `Number` with
every verb it hands to the type, `log/slog`'s built-in handlers log the same for a nonzero `Number`
given as an attribute, no error of the parsers contains one, and the validation rules' default messages
are fixed text that name no field. Every number in this guide is made up and cannot be anybody's today.

Install the module:

```sh
go get github.com/bowerbird-si/laravel-go-rijksregisternummer
```

| If you want to… | Read |
| --- | --- |
| Install the package, parse, check, create and store numbers, and send them as JSON | [Getting started](getting-started.md) |
| Check a submitted number in a Laravel for Go form | [Validation in Laravel for Go](validation.md) |
| Ship a registration form, a filter or a database read | [Cookbook](cookbook.md) |
| Find the Go equivalent of a PHP call, and see where Go is stricter | [Migrating from PHP](migrating-from-php.md) |
| Know what the package keeps from leaking, and what is left to the application | [Security and privacy](security.md) |
| Fix an error or a surprise | [Troubleshooting](troubleshooting.md) |

Community package, not affiliated with Laravel.
