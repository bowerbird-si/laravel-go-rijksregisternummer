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

// The default message of each mode: fixed text, the same for every field. It
// names no field and no value. A field inside a map is named by a key that
// was submitted, and the framework puts the field's label where :attribute
// stands, a label it makes from the path when the field has none. So a
// default message has no placeholder.
const (
	anyMessage    = "This field must be a valid national register number."
	digitsMessage = "This field must be an 11-digit national register number."
)

// Rule is a Laravel for Go validation rule that checks a Belgian
// identification number of the National Register. The zero value is the same
// as Any.
//
// The field is a string, a *string, a validation.Sometimes[string] or a named
// string type without UnmarshalText. The rule is not implicit, like most of
// the framework's own: a field that is missing, null or bound blank is
// skipped, and an omitted Sometimes field skips every rule. In a filter bound
// with QueryInto, start a Sometimes field without Present. Add rule.Required
// when the field must be sent.
//
// The binder hands the digits of a JSON number to any type on the generic
// UnmarshalText path, and a rule cannot see which form was sent either. So
// when the rule runs, it fails a field typed rrn.Number that was bound from
// request input, and a named string type with UnmarshalText or json.Number.
// Bind the number as a string in a form, and in a filter bound with
// QueryInto: there Any fails a typed default as soon as the query has a
// parameter, and Laravel then drops every parameter, or answers 400 when one
// of them is required. Without request input, Any accepts a typed field that
// holds a number, and rejects the zero value; see checkBound.
//
// A value that binds as blank is skipped before the rule runs. A type whose
// UnmarshalText reads a number into empty text leaves its bound text empty, so
// Parse rejects that text; rule.Required rejects the field.
type Rule struct {
	mode    mode
	message string
}

var _ validation.Rule = Rule{}

// Any returns a Rule that accepts what rrn.Parse accepts: the separators
// removed, then a valid number. It is PHP's new Rijksregisternummer($v). The
// handler reads the field with rrn.Parse.
//
// Its message is "This field must be a valid national register number.": fixed
// text, the same for every field.
func Any() Rule { return Rule{mode: modeAny} }

// Digits returns a Rule that accepts exactly 11 digits that make a valid
// number. It is PHP's RijksregisternummerHelper::isValid. The handler reads the
// field with rrn.ParseDigits.
//
// Its message is "This field must be an 11-digit national register number.":
// fixed text, the same for every field.
func Digits() Rule { return Rule{mode: modeDigits} }

// Message returns a copy of r that reports text instead of its default
// message. An empty text keeps the default. The framework replaces the
// placeholders of the message, in one pass, with a label in which :index and
// :position are replaced first: :attribute is the field's label, or, when it
// has none, a label it makes from the path, which holds the submitted key of
// a map. :index and :position come from the first of the field's keys and
// indices that reads as an integer, in a label you set or not. So write
// fixed text there too, and keep the positions out of labels.
func (r Rule) Message(text string) Rule {
	r.message = text
	return r
}

// Validate checks field against r. It returns nil, or a *validation.Failure
// whose Rule is "rrn". It returns no other error. The default message is
// fixed text; a message given with Message is the caller's.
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

// readsText reports whether a rule must fail a bound value of type t, because
// it cannot be trusted to be the text that was submitted. The binder gives a
// type with UnmarshalText, on its generic text path, the digits of a JSON
// number as text. json.Number is not on that path (the binder fills it from a
// string only); it is excluded by policy, because the type names a number.
func readsText(t reflect.Type) bool {
	return t == jsonNumberType || reflect.PointerTo(t).Implements(textUnmarshalerType)
}

// checkBound checks a field that holds an rrn.Number. Binding has already read
// the text with rrn.Parse, and it hands a JSON number's digits to rrn.Number
// as text. A rule cannot tell either from the bound value, and Field.Path does
// not locate the submitted value exactly (a key may contain a dot). So only
// Any accepts a typed value, and only where the request carries no input at
// all: then the value was set in code. That is not a check of where this one
// value came from: with QueryInto, Any fails a typed default as soon as the
// query has a parameter, and Laravel then drops every parameter, or answers
// 400 when a dropped parameter would be required. Where Any accepts a typed
// value it must hold a number, because rule.Required alone passes a zero
// rrn.Number.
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
