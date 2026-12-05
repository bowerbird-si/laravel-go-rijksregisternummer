package rrnrule

import (
	"context"
	"encoding"
	"encoding/json"
	"reflect"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
	"go.laravel.com/validation"
)

// mode selects which text a Rule accepts.
type mode uint8

const (
	modeAny    mode = iota // zero value: separators removed, then validated
	modeDigits             // exactly 11 digits
)

// The default message of each mode. Placeholders such as :attribute expand.
const (
	anyMessage    = "The :attribute field must be a valid Belgian national register number."
	digitsMessage = "The :attribute field must be an 11-digit Belgian national register number."
)

// Rule is a Laravel for Go validation rule that checks a Belgian
// identification number of the National Register. The zero value is the same
// as Any.
//
// The field is a string, a *string, a validation.Sometimes[string] or a named
// string type without UnmarshalText. As for the framework's own rules, a field
// that is missing, null or blank is skipped: add rule.Required when it must be
// sent.
//
// The binder hands the digits of a JSON number to any type that reads itself
// from text, and a rule cannot see which form was sent either. So every rule
// fails a field typed rrn.Number in a request, and always fails a named string
// type with UnmarshalText and json.Number. Bind the number as a string in a
// form. Without a request, Any accepts a typed field that holds a number; see
// checkBound.
//
// A value that binds as blank is skipped before the rule runs. A type whose
// UnmarshalText turns a number into empty text leaves an empty field that way,
// never a number; rule.Required rejects it.
type Rule struct {
	mode    mode
	message string
}

var _ validation.Rule = Rule{}

// Any returns a Rule that accepts what rrn.Parse accepts: the separators
// removed, then a valid number. It is PHP's new Rijksregisternummer($v). The
// handler reads the field with rrn.Parse.
//
// Its message is "The :attribute field must be a valid Belgian national register
// number.".
func Any() Rule { return Rule{mode: modeAny} }

// Digits returns a Rule that accepts exactly 11 digits that make a valid
// number. It is PHP's RijksregisternummerHelper::isValid. The handler reads the
// field with rrn.ParseDigits.
//
// Its message is "The :attribute field must be an 11-digit Belgian national
// register number.".
func Digits() Rule { return Rule{mode: modeDigits} }

// Message returns a copy of r that reports text instead of its default message.
// Placeholders such as :attribute still expand.
func (r Rule) Message(text string) Rule {
	r.message = text
	return r
}

// Validate checks field against r. It returns nil, or a *validation.Failure
// whose Rule is "rrn". It returns no other error, and no message contains the
// number.
func (r Rule) Validate(ctx context.Context, field validation.Field) error {
	if r.check(field) {
		return nil
	}
	return &validation.Failure{Rule: "rrn", Message: r.text()}
}

func (r Rule) check(field validation.Field) bool {
	var bound rrn.Number
	switch value := field.Value.(type) {
	case nil:
		return false
	case *rrn.Number:
		if value == nil {
			return false
		}
		bound = *value
	case rrn.Number:
		bound = value
	default:
		return r.checkText(field.Value)
	}
	return r.checkBound(bound, field)
}

var (
	jsonNumberType      = reflect.TypeFor[json.Number]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// checkText checks a value that holds text: a string, or a named string type
// that the binder fills from a string only.
func (r Rule) checkText(value any) bool {
	text, ok := value.(string)
	if !ok {
		typed := reflect.ValueOf(value)
		if typed.Kind() != reflect.String || readsText(typed.Type()) {
			return false
		}
		text = typed.String()
	}

	var err error
	if r.mode == modeDigits {
		_, err = rrn.ParseDigits(text)
	} else {
		_, err = rrn.Parse(text)
	}
	return err == nil
}

// readsText reports whether the binder gives a type the text of a JSON number
// too, so that the bound value cannot tell what the request sent.
func readsText(t reflect.Type) bool {
	return t == jsonNumberType || reflect.PointerTo(t).Implements(textUnmarshalerType)
}

// checkBound checks a field that holds an rrn.Number. Binding has already read
// the text with rrn.Parse, and it hands a JSON number's digits to rrn.Number
// as text. A rule cannot tell either from the bound value, and Field.Path does
// not locate the submitted value exactly. So only Any accepts a typed value,
// and only where no request was sent: then the value was set in code. There it
// must hold a number, because rule.Required alone passes a zero rrn.Number.
func (r Rule) checkBound(value rrn.Number, field validation.Field) bool {
	return r.mode == modeAny && !value.IsZero() && len(field.Input()) == 0
}

func (r Rule) text() string {
	if r.message != "" {
		return r.message
	}
	if r.mode == modeDigits {
		return digitsMessage
	}
	return anyMessage
}
