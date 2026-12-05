// Package rrnrule provides a Laravel for Go validation rule for Belgian
// identification numbers of the National Register: rijksregisternummers,
// bisnummers and self-assigned numbers.
//
// It is the Laravel adapter of github.com/bowerbird-si/laravel-go-rijksregisternummer,
// a Go port of setbased/rijksregisternummer
// (https://github.com/SetBased/php-rijksregisternummer).
//
// Use a Rule alongside built-in validation rules:
//
//	type PaymentForm struct {
//		NationalNumber string `json:"national_number"`
//	}
//
//	func (f *PaymentForm) Rules() validation.Rules {
//		return validation.For(f,
//			rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any()),
//		)
//	}
//
// A number is personal data. When a browser form fails validation, Laravel
// flashes the submitted fields to the session: keep this one out of it with
// Errors: web.Errors{DontFlash: []string{"national_number"}} in the
// application's options.
//
// Bind the field as a string (or *string, or validation.Sometimes[string]) and
// read it with rrn.Parse after validation. The binder has already read a field
// typed rrn.Number before a rule runs, and gives a JSON number's digits to any
// type with UnmarshalText, so in a request every rule fails a typed field, and
// it always fails json.Number and a named string type with UnmarshalText. A
// value that binds as blank is skipped, as for every rule: add rule.Required
// to reject it.
//
// Community package, not affiliated with Laravel.
package rrnrule
