// Package rrn validates, formats, parses and creates Belgian identification
// numbers of the National Register: rijksregisternummers, bisnummers and
// self-assigned numbers, written yy.mm.dd-nnn.cc.
//
// It is a Go port of setbased/rijksregisternummer
// (https://github.com/SetBased/php-rijksregisternummer) with the standard
// library only. For a Laravel for Go validation rule, see
// github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule.
//
// A Number works as a JSON field (encoding.TextMarshaler and
// encoding.TextUnmarshaler, in the yy.mm.dd-nnn.cc form) and as a database
// column (driver.Valuer and sql.Scanner, as the 11 digits).
//
// A number is personal data. No error message and no panic in this package
// contains the input. String, GoString, Format and LogValue give
// xx.xx.xx-xxx.xx for a number, and "" for the zero value, so fmt prints that
// for a nonzero Number with every verb it hands to the type, and log/slog's
// built-in handlers log it for a nonzero Number given as an attribute. What
// fmt and slog write where they do not call those methods is not promised:
// the repository's security guide, docs/security.md, says to pass n.String()
// at a boundary the application does not control. HumanFormat and Digits give
// the number, and MarshalText writes it.
//
// Community package, not affiliated with Laravel.
package rrn
