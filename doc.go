// Package rrn validates, formats, parses and creates Belgian identification
// numbers of the National Register: rijksregisternummers, bisnummers and
// self-assigned numbers, written yy.mm.dd-nnn.cc.
//
// It is a Go port of setbased/rijksregisternummer
// (https://github.com/SetBased/php-rijksregisternummer) with the standard
// library only. For a Laravel for Go validation rule, see
// github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule.
//
// A number is personal data. No error message and no panic in this package
// contains the input, and fmt never prints a number: String returns
// xx.xx.xx-xxx.xx. HumanFormat and Digits give the number itself.
//
// Community package, not affiliated with Laravel.
package rrn
