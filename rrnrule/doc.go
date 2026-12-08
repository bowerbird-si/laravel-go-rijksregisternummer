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
//	type RegistrationForm struct {
//		NationalNumber string `json:"national_number"`
//	}
//
//	func (f *RegistrationForm) Rules() validation.Rules {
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
// The rules' default messages are fixed text: they name no field and no
// value. A field inside a map is named by a key that was submitted, and a
// message that named the field would carry that key into a log, a session or
// a response. Keep a message you give with Message fixed too: its :attribute
// is the field's label, or, for a field without one, a label the framework
// makes from its path, which holds the submitted key of a map. And keep
// :index and :position out of a label you set: they are replaced in the
// label before it goes into the message.
//
// Bind the field as a string (or *string, or validation.Sometimes[string]), in
// a form and in a filter bound with QueryInto, and read it with rrn.Parse
// after validation. The binder has already read a field typed rrn.Number
// before a rule runs, and gives a JSON number's digits to any type on the
// generic UnmarshalText path, so every rule fails a typed field bound from
// request input, and fails json.Number and a named string type with
// UnmarshalText, when the rule runs. With QueryInto, Any fails a typed default
// as soon as the query has a parameter, and Laravel then drops every
// parameter, or answers 400 when one of them is required. These rules are not
// implicit: a value that binds as blank is skipped, so add rule.Required to
// reject it.
//
// Community package, not affiliated with Laravel.
package rrnrule
