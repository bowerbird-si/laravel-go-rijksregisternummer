package rrnrule_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
	"github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule"
)

// The numbers here are made up: 93.09.17-003.77 is for a birth date in the
// 2090s, which nobody is born in yet. They come from the fixtures' inventory.
const (
	digits        = "93091700377"
	human         = "93.09.17-003.77"
	anyMessage    = "This field must be a valid national register number."
	digitsMessage = "This field must be an 11-digit national register number."
)

// RegistrationForm is the form of the validation guide.
type RegistrationForm struct {
	Name           string `json:"name"`
	NationalNumber string `json:"national_number"`
}

func (f *RegistrationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required),
		rule.Field(&f.NationalNumber, rule.Required, rrnrule.Digits()),
	)
}

// digitsForm is the form of the example: the digits only.
type digitsForm struct {
	NationalNumber string `json:"national_number"`
}

func (f *digitsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Digits()))
}

type anyForm struct {
	NationalNumber string `json:"national_number"`
}

func (f *anyForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any()))
}

type optionalForm struct {
	NationalNumber *string `json:"national_number"`
}

func (f *optionalForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

type sometimesForm struct {
	NationalNumber validation.Sometimes[string] `json:"national_number"`
}

func (f *sometimesForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any()))
}

type anyFieldForm struct {
	NationalNumber any `json:"national_number"`
}

func (f *anyFieldForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

type nationalText string

type namedForm struct {
	NationalNumber nationalText `json:"national_number"`
}

func (f *namedForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any()))
}

type typedAnyForm struct {
	NationalNumber rrn.Number `json:"national_number"`
}

func (f *typedAnyForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

type typedPtrAnyForm struct {
	NationalNumber *rrn.Number `json:"national_number"`
}

func (f *typedPtrAnyForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

type typedDigitsForm struct {
	NationalNumber rrn.Number `json:"national_number"`
}

func (f *typedDigitsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Digits()))
}

// typedBatchForm has typed fields under a map.
type typedBatchForm struct {
	Payments map[string]typedAnyForm `json:"payments"`
}

// batchForm has a map, so its keys may contain a dot.
type batchForm struct {
	Payments map[string]anyForm `json:"payments"`
}

// messageForm is anyForm with a message of its own, one that names the
// field, as the validation guide shows.
type messageForm struct {
	NationalNumber string `json:"national_number"`
}

func (f *messageForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("Check the :attribute.")))
}

// messageBatchForm has a map of messageForm, so a submitted key is part of a
// field's path.
type messageBatchForm struct {
	Payments map[string]messageForm `json:"payments"`
}

// labeledForm gives its field a label, and a message that names it.
type labeledForm struct {
	NationalNumber string `json:"national_number"`
}

func (f *labeledForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("Check the :attribute.")).Label("national register number"))
}

// placeholdersForm has a message with each kind of placeholder the framework
// fills in.
type placeholdersForm struct {
	NationalNumber string `json:"national_number"`
}

func (f *placeholdersForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("Item :index, :position, :Attribute, :ATTRIBUTE, :attribute.")))
}

// placeholdersBatchForm has a map of placeholdersForm.
type placeholdersBatchForm struct {
	Payments map[string]placeholdersForm `json:"payments"`
}

// placeholdersListForm has a list of placeholdersForm.
type placeholdersListForm struct {
	Items []placeholdersForm `json:"items"`
}

// placeholdersGroupsForm has a list of placeholdersForm inside a map, so a
// field's path has a key and an index in it.
type placeholdersGroupsForm struct {
	Groups map[string][]placeholdersForm `json:"groups"`
}

// itemForm nests a form one level down.
type itemForm struct {
	Item anyForm `json:"item"`
}

// readingText is a named string type with its own UnmarshalText: the binder
// gives it the digits of a JSON number as text.
type readingText string

func (t *readingText) UnmarshalText(text []byte) error {
	*t = readingText(text)
	return nil
}

// normalizingText keeps only the digits of what it reads.
type normalizingText string

func (t *normalizingText) UnmarshalText(text []byte) error {
	n, err := rrn.Parse(string(text))
	if err != nil {
		return err
	}
	*t = normalizingText(n.Digits())
	return nil
}

// emptyingText reads whatever it is given into empty text.
type emptyingText string

func (t *emptyingText) UnmarshalText([]byte) error {
	*t = ""
	return nil
}

// textForm holds one field of a type the binder reads from text.
type textForm[T any] struct {
	NationalNumber T `json:"national_number"`
}

// modes are the two rules, by name.
var modes = map[string]rrnrule.Rule{"any": rrnrule.Any(), "digits": rrnrule.Digits()}

func ok[T any](r *web.Request) *web.Response {
	if _, err := r.Validate[T](); err != nil {
		return web.Fail(err)
	}
	return web.Text("ok")
}

// checkTextForm validates the field with the given rule.
func checkTextForm[T any](r *web.Request, check rrnrule.Rule) *web.Response {
	var form textForm[T]
	if err := r.ValidateInto(&form, rule.Field(&form.NationalNumber, rule.Required, check)); err != nil {
		return web.Fail(err)
	}
	return web.Text("ok")
}

// blankForm reports what the handler sees for an optional field that a number
// binds into as empty text. With required, rule.Required is on the field.
func blankForm(r *web.Request, check rrnrule.Rule, required bool) *web.Response {
	var form textForm[validation.Sometimes[*emptyingText]]
	var rules []validation.Rule
	if required {
		rules = append(rules, rule.Required)
	}
	if err := r.ValidateInto(&form, rule.Field(&form.NationalNumber, append(rules, check)...)); err != nil {
		return web.Fail(err)
	}
	text := "<nil>"
	if form.NationalNumber.Value != nil {
		text = fmt.Sprintf("%q", string(*form.NationalNumber.Value))
	}
	return web.Text(fmt.Sprintf("present=%v text=%s", form.NationalNumber.Present, text))
}

func newTestApp(t *testing.T) *laraveltest.Client {
	return newTestAppFlashing(t, "national_number")
}

// newTestAppFlashing makes the test app, with DontFlash set to the given
// paths.
func newTestAppFlashing(t *testing.T, dontFlash ...string) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		// A number is personal data: keep it out of the old input the session
		// holds when a browser form is sent back with errors.
		Errors: web.Errors{DontFlash: dontFlash},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/register", func(*web.Request) *web.Response { return web.Text("form") })
				route.Post("/register", func(r *web.Request) *web.Response {
					form, err := r.Validate[RegistrationForm]()
					if err != nil {
						return web.Fail(err)
					}
					return web.Text(form.NationalNumber)
				})
				route.Post("/batch", func(r *web.Request) *web.Response { return ok[batchForm](r) })
				route.Post("/message-batch", func(r *web.Request) *web.Response { return ok[messageBatchForm](r) })
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/any", func(r *web.Request) *web.Response { return ok[anyForm](r) })
				route.Post("/digits", func(r *web.Request) *web.Response { return ok[digitsForm](r) })
				route.Post("/optional", func(r *web.Request) *web.Response { return ok[optionalForm](r) })
				route.Post("/sometimes", func(r *web.Request) *web.Response { return ok[sometimesForm](r) })
				route.Post("/any-field", func(r *web.Request) *web.Response { return ok[anyFieldForm](r) })
				route.Post("/named", func(r *web.Request) *web.Response { return ok[namedForm](r) })
				route.Post("/typed-any", func(r *web.Request) *web.Response { return ok[typedAnyForm](r) })
				route.Post("/typed-ptr-any", func(r *web.Request) *web.Response { return ok[typedPtrAnyForm](r) })
				route.Post("/typed-digits", func(r *web.Request) *web.Response { return ok[typedDigitsForm](r) })
				route.Post("/batch", func(r *web.Request) *web.Response { return ok[batchForm](r) })
				// Filters bound with QueryInto (TestQueryInto).
				route.Get("/typed-filter", typedFilterResponse)
				route.Get("/string-filter", func(r *web.Request) *web.Response { return stringFilterResponse(r, nil) })
				route.Get("/default-string-filter", func(r *web.Request) *web.Response {
					notANumber := "not-a-number"
					return stringFilterResponse(r, &notANumber)
				})
				route.Get("/sometimes-typed-filter", sometimesTypedFilterResponse)
				route.Get("/required-typed-filter", func(r *web.Request) *web.Response {
					form := requiredTypedFilter{NationalNumber: rrn.MustParse(digits), Page: 1}
					if err := r.QueryInto(&form); err != nil {
						return web.Fail(err)
					}
					return web.Text(fmt.Sprintf("%s %d", form.NationalNumber.Digits(), form.Page))
				})
				route.Get("/nested-typed-filter", outerTypedFilterResponse)
				route.Get("/nested-string-filter", outerStringFilterResponse)
				route.Get("/present-typed-filter", presentTypedFilterResponse)
				route.Get("/present-string-filter", presentStringFilterResponse)
				route.Post("/typed-batch", func(r *web.Request) *web.Response { return ok[typedBatchForm](r) })
				route.Post("/message-batch", func(r *web.Request) *web.Response { return ok[messageBatchForm](r) })
				route.Post("/labeled", func(r *web.Request) *web.Response { return ok[labeledForm](r) })
				route.Post("/placeholders-batch", func(r *web.Request) *web.Response { return ok[placeholdersBatchForm](r) })
				route.Post("/placeholders-list", func(r *web.Request) *web.Response { return ok[placeholdersListForm](r) })
				route.Post("/placeholders-groups", func(r *web.Request) *web.Response { return ok[placeholdersGroupsForm](r) })
				route.Post("/item", func(r *web.Request) *web.Response { return ok[itemForm](r) })
				// Types the binder reads from text, with a rule chosen per mode.
				for name, check := range modes {
					route.Post("/reading/"+name, func(r *web.Request) *web.Response { return checkTextForm[readingText](r, check) })
					route.Post("/normalizing/"+name, func(r *web.Request) *web.Response { return checkTextForm[normalizingText](r, check) })
					route.Post("/number/"+name, func(r *web.Request) *web.Response { return checkTextForm[json.Number](r, check) })
					route.Post("/blank/"+name, func(r *web.Request) *web.Response { return blankForm(r, check, false) })
					route.Post("/blank-required/"+name, func(r *web.Request) *web.Response { return blankForm(r, check, true) })
				}
			},
		},
	})
}

func TestModesAndHTTPForms(t *testing.T) {
	client := newTestApp(t)
	post := func(path, body string, want int) {
		t.Helper()
		client.PostBody("/api"+path, "application/json", []byte(body)).AssertStatus(want)
	}

	// Any accepts the human form, the digits, and whitespace around them.
	for _, body := range []string{`"` + human + `"`, `"` + digits + `"`, `"93 09 17 003 77"`, `" 93.09.17-003.77 "`} {
		post("/any", `{"national_number":`+body+`}`, 200)
	}
	// Digits accepts exactly 11 digits, with outer whitespace trimmed by Laravel.
	post("/digits", `{"national_number":"`+digits+`"}`, 200)
	post("/digits", `{"national_number":" 93091700377 "}`, 200)
	for _, path := range []string{"/any", "/digits"} {
		for _, body := range []string{`"93.09.17-003.77"`, `"93091700378"`, `"9309170037"`, `"930917003777"`, `"abcdefghijk"`, `"not a number"`, `"٩٣٠٩١٧٠٠٣٧٧"`} {
			if path == "/any" && body == `"93.09.17-003.77"` {
				continue
			}
			post(path, `{"national_number":`+body+`}`, 422)
		}
	}
	client.PostJSON("/api/any", map[string]any{"national_number": "93091700378"}).
		AssertStatus(422).AssertInvalidMessage("national_number", anyMessage)
	client.PostJSON("/api/digits", map[string]any{"national_number": "93.09.17-003.77"}).
		AssertStatus(422).AssertInvalidMessage("national_number", digitsMessage)

	// A named string type without UnmarshalText is read as a string.
	post("/named", `{"national_number":"93.09.17-003.77"}`, 200)
	post("/named", `{"national_number":"nope"}`, 422)

	// A browser form: the number is not flashed into the session, the other field is.
	client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {digits}}).
		AssertOK().AssertSee(digits)
	client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {"93091700378"}}).
		AssertRedirect("/register").
		AssertInvalidMessage("national_number", digitsMessage).
		AssertSessionHasInput("name", "Jane").
		AssertSessionMissingInput("national_number")
	// Without rule.Required a missing number is not caught by the rule.
	// (That is what rule.Required is for; the guide says so.)
	client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {"   "}}).
		AssertRedirect("/register").AssertInvalid("national_number")
}

func TestOptionalSometimesAndNonStringInputs(t *testing.T) {
	client := newTestApp(t)

	// Optional (*string) skips missing, null and blank.
	client.PostJSON("/api/optional", map[string]any{}).AssertOK()
	client.PostJSON("/api/optional", map[string]any{"national_number": nil}).AssertOK()
	client.PostJSON("/api/optional", map[string]any{"national_number": ""}).AssertOK()
	client.PostJSON("/api/optional", map[string]any{"national_number": "   "}).AssertOK()
	client.PostJSON("/api/optional", map[string]any{"national_number": digits}).AssertOK()
	client.PostJSON("/api/optional", map[string]any{"national_number": "bad"}).AssertStatus(422).AssertInvalid("national_number")

	// Sometimes[string]: omitted skips every rule, Required included; null and invalid fail.
	client.PostJSON("/api/sometimes", map[string]any{}).AssertOK()
	client.PostJSON("/api/sometimes", map[string]any{"national_number": human}).AssertOK()
	client.PostJSON("/api/sometimes", map[string]any{"national_number": nil}).AssertStatus(422).AssertInvalid("national_number")
	client.PostJSON("/api/sometimes", map[string]any{"national_number": "bad"}).AssertStatus(422).AssertInvalid("national_number")

	// A JSON number is not a string: it fails on a string field, on an any field
	// and in Sometimes. A JSON number with a leading zero is not JSON at all.
	for _, path := range []string{"/any", "/digits", "/any-field", "/sometimes"} {
		client.PostJSON("/api"+path, map[string]any{"national_number": 93091700377}).AssertStatus(422).AssertInvalid("national_number")
	}
	client.PostJSON("/api/any-field", map[string]any{"national_number": true}).AssertStatus(422).AssertInvalid("national_number")
	client.PostJSON("/api/any-field", map[string]any{"national_number": []any{}}).AssertStatus(422).AssertInvalid("national_number")
	client.PostJSON("/api/any-field", map[string]any{"national_number": map[string]any{}}).AssertStatus(422).AssertInvalid("national_number")
	client.PostBody("/api/any", "application/json", []byte(`{"national_number":093091700377}`)).AssertStatus(400)
}

// TestTypesThatReadTextFail: the binder hands the digits of a JSON number to
// any type with UnmarshalText, and json.Number is a number, so a rule cannot
// know what the request sent for such a field. Every rule fails them.
func TestTypesThatReadTextFail(t *testing.T) {
	client := newTestApp(t)
	messages := map[string]string{"any": anyMessage, "digits": digitsMessage}
	for _, dir := range []string{"reading", "normalizing", "number"} {
		for name := range modes {
			for _, number := range []string{`93091700377`, `"93091700377"`, `"93.09.17-003.77"`} {
				// A json.Number field is filled from a string only: a number
				// fails in the binder, with the binder's message. Every other
				// value reaches the rule, which fails it with its own.
				want := messages[name]
				if dir == "number" && !strings.HasPrefix(number, `"`) {
					want = "The national number field must be a string."
				}
				client.PostBody("/api/"+dir+"/"+name, "application/json", []byte(`{"national_number":`+number+`}`)).
					AssertStatus(422).AssertInvalidMessage("national_number", want)
			}
		}
	}

	// Called directly, the rules answer the same, in every mode.
	ctx := context.Background()
	rules := map[string]rrnrule.Rule{"any": rrnrule.Any(), "digits": rrnrule.Digits(), "zero": {}}
	for name, check := range rules {
		for _, value := range []any{
			json.Number(digits), readingText(digits), normalizingText(human),
			93091700377, int64(93091700377), true, []string{digits}, map[string]string{}, nil, "",
		} {
			if err := check.Validate(ctx, validation.Field{Value: value}); err == nil {
				t.Errorf("the %s rule accepted %#v", name, value)
			}
		}
	}

	// A named string type without UnmarshalText is read as a string: each rule
	// answers for it as for a string.
	const text, humanForm = nationalText(digits), nationalText(human)
	for name, accepted := range map[string][2]bool{
		"any": {true, true}, "zero": {true, true}, "digits": {true, false},
	} {
		for i, value := range []nationalText{text, humanForm} {
			if err := rules[name].Validate(ctx, validation.Field{Value: value}); (err == nil) != accepted[i] {
				t.Errorf("the %s rule answers wrongly for %q of a named string type: %v", name, string(value), err)
			}
		}
	}
}

// TestAValueThatBindsBlankIsSkipped: the rules are not implicit. Laravel skips
// them for a value that binds as blank, so a number read into empty text
// leaves an empty string in the field, never a number. rule.Required rejects it.
func TestAValueThatBindsBlankIsSkipped(t *testing.T) {
	client := newTestApp(t)
	for name := range modes {
		client.PostJSON("/api/blank/"+name, map[string]any{"national_number": 93091700377}).
			AssertOK().AssertSee(`present=true text=""`)
		client.PostJSON("/api/blank-required/"+name, map[string]any{"national_number": 93091700377}).
			AssertStatus(422).AssertInvalid("national_number")
	}
	// The empty text is not a number.
	if rrn.Valid("") {
		t.Error("Valid(\"\") is true")
	}
}

// TestTypedFieldInARequest: the binder has already read a field typed
// rrn.Number, in any form and from a number too, so every rule fails such a
// field. A blank is skipped, as for any rule.
func TestTypedFieldInARequest(t *testing.T) {
	client := newTestApp(t)

	for _, number := range []string{human, digits, "93 09 17 003 77"} {
		client.PostJSON("/api/typed-any", map[string]any{"national_number": number}).
			AssertStatus(422).
			AssertInvalidMessage("national_number", anyMessage)
		client.PostJSON("/api/typed-ptr-any", map[string]any{"national_number": number}).
			AssertStatus(422).
			AssertInvalidMessage("national_number", anyMessage)
	}
	// A JSON number binds to a number, also under a key with a dot.
	client.PostJSON("/api/typed-any", map[string]any{"national_number": 93091700377}).
		AssertStatus(422).
		AssertInvalidMessage("national_number", anyMessage)
	client.PostJSON("/api/typed-batch", map[string]any{
		"payments": map[string]any{"invoice.2026": map[string]any{"national_number": 93091700377}},
	}).AssertStatus(422).AssertInvalid("payments.invoice.2026.national_number")
	client.PostJSON("/api/typed-batch", map[string]any{
		"payments": map[string]any{"invoice": map[string]any{"national_number": digits}},
	}).AssertStatus(422).AssertInvalid("payments.invoice.national_number")

	// A blank is skipped like for any rule: the field is then the zero value.
	client.PostJSON("/api/typed-any", map[string]any{"national_number": ""}).AssertOK()
	client.PostJSON("/api/typed-any", map[string]any{"national_number": nil}).AssertOK()
	client.PostJSON("/api/typed-ptr-any", map[string]any{"national_number": nil}).AssertOK()
	// Text that is not a number fails in the binder, before any rule runs.
	client.PostJSON("/api/typed-any", map[string]any{"national_number": "nope"}).
		AssertStatus(422).
		AssertInvalid("national_number")

	client.PostJSON("/api/typed-digits", map[string]any{"national_number": digits}).
		AssertStatus(422).AssertInvalidMessage("national_number", digitsMessage)
}

// TestTypedFieldWithoutARequest: without request input, Any accepts a typed
// field that holds a number and rejects the zero value, which rule.Required
// alone passes (laravel/go-framework#461). Digits cannot know the form of a
// typed value.
func TestTypedFieldWithoutARequest(t *testing.T) {
	ctx := context.Background()
	validate := func(form any, wantErrors bool) {
		t.Helper()
		errs, err := validation.Validator{}.Validate(ctx, validation.Input{Target: form})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(errs.Messages("national_number")) > 0; got != wantErrors {
			t.Fatalf("%T: errors = %v, want errors: %v", form, errs, wantErrors)
		}
	}
	validate(&typedAnyForm{NationalNumber: rrn.MustParse(human)}, false)
	validate(&typedAnyForm{NationalNumber: rrn.MustParse(digits)}, false)
	validate(&typedAnyForm{}, true)
	number := rrn.MustParse(digits)
	validate(&typedPtrAnyForm{NationalNumber: &number}, false)
	// A nil pointer is a missing field: the rule skips it, and Required fails it.
	validate(&typedPtrAnyForm{}, false)
	validate(&typedDigitsForm{NationalNumber: rrn.MustParse(digits)}, true)

	var nilPointer typedPtrAnyForm
	if errs, err := validation.Validate(ctx, &nilPointer,
		rule.Field(&nilPointer.NationalNumber, rule.Required, rrnrule.Any())); err != nil || len(errs) != 1 {
		t.Fatalf("a nil pointer with Required and Any: errors = %v, %v, want one", errs, err)
	}
	var zero typedAnyForm
	if errs, err := validation.Validate(ctx, &zero, rule.Field(&zero.NationalNumber, rule.Required)); err != nil || len(errs) != 0 {
		t.Fatalf("Required alone: errors = %v, %v", errs, err)
	}
	if errs, err := validation.Validate(ctx, &zero,
		rule.Field(&zero.NationalNumber, rule.Required, rrnrule.Any())); err != nil || len(errs) != 1 {
		t.Fatalf("Required and Any: errors = %v, %v, want one", errs, err)
	}
}

// TestKeysWithDotsAndUnrelatedInput: a rule judges the field's own value only.
func TestKeysWithDotsAndUnrelatedInput(t *testing.T) {
	client := newTestApp(t)
	post := func(path, body string, want int) {
		t.Helper()
		client.PostBody("/api"+path, "application/json", []byte(body)).AssertStatus(want)
	}
	post("/batch", `{"payments":{"invoice.2026":{"national_number":"`+digits+`"}}}`, 200)
	post("/batch", `{"payments":{"invoice.2026":{"national_number":`+digits+`}}}`, 422)
	post("/batch", `{"payments":{"invoice.2026":{"national_number":"bad"}}}`, 422)
	post("/item", `{"item":{"national_number":"`+digits+`"},"item.national_number":`+digits+`}`, 200)
	post("/item", `{"item":{"national_number":"bad"},"item.national_number":"`+digits+`"}`, 422)
}

// TestANumberAsAMapKeyIsInNoMessage: the rules' default messages are fixed
// text, so a submitted map key, which is part of its field's name, is in no
// message: neither in the message of the 422 nor in a field's messages. The
// framework still puts the key under errors, as the key of its entry: so a
// form must not take a number as a key.
func TestANumberAsAMapKeyIsInNoMessage(t *testing.T) {
	client := newTestApp(t)
	body := `{"payments":{"` + digits + `":{"national_number":"bad"}}}`
	res := client.PostBody("/api/batch", "application/json", []byte(body))
	var rejected struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	if res.Status != 422 || json.Unmarshal([]byte(res.Body), &rejected) != nil {
		t.Fatalf("a bad number under a map key gave %d", res.Status)
	}
	if rejected.Message != anyMessage {
		t.Error("the message of the 422 is not the rule's fixed text")
	}
	if len(rejected.Errors) != 1 {
		t.Fatalf("the 422 has %d entries under errors, want one", len(rejected.Errors))
	}
	for field, messages := range rejected.Errors {
		if !strings.Contains(field, digits) {
			t.Error("the framework no longer puts a submitted map key under errors: the guide's warning is out of date")
		}
		if len(messages) != 1 || messages[0] != anyMessage {
			t.Error("the message under a map key is not the rule's fixed text")
		}
	}
}

func TestMessages(t *testing.T) {
	ctx := context.Background()
	form := anyForm{NationalNumber: "invalid"}
	errs, err := validation.Validate(ctx, &form,
		rule.Field(&form.NationalNumber, rrnrule.Any().Message("Enter a valid :attribute.")).Label("national register number"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := errs.Messages("national_number"); len(got) != 1 || got[0] != "Enter a valid national register number." {
		t.Fatalf("Message: got %v", got)
	}
	errs, err = validation.Validate(ctx, &form,
		rule.Field(&form.NationalNumber, rule.Message(rrnrule.Any().Message("ignored"), "Check the :attribute.")),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := errs.Messages("national_number"); len(got) != 1 || got[0] != "Check the national number." {
		t.Fatalf("rule.Message: got %v", got)
	}
	// A rejected value gives one error, with the default message and nothing
	// added to it: in digits, in the human form and with spaces, and as
	// letters. The failure does not print the message it got.
	for _, value := range []string{"93091700378", "93.09.17-003.78", "93 09 17 003 78", "abcdefghijk"} {
		f := anyForm{NationalNumber: value}
		errs, err := validation.Validate(ctx, &f)
		if err != nil {
			t.Fatal(err)
		}
		if got := errs.Messages("national_number"); len(got) != 1 || got[0] != anyMessage {
			t.Errorf("a rejected value gave %d messages for the field, and the first is not the rule's default message", len(got))
		}
	}
}

// TestALabelIsInMessagesOnly: a message with :attribute gets the field's
// label, and, for a field without one, a label the framework makes from its
// path: the path in lowercase words, kept as it is when a segment is a
// number. A field inside a map is named by its key there. Under errors a
// field is named by its path, with a label or without. An empty Message
// keeps the default.
func TestALabelIsInMessagesOnly(t *testing.T) {
	ctx := context.Background()
	// An empty Message keeps the default, for each rule: on a rule that has
	// its default, and on one that was given another message before.
	for _, c := range []struct {
		check rrnrule.Rule
		want  string
	}{{rrnrule.Any(), anyMessage}, {rrnrule.Digits(), digitsMessage}} {
		for _, check := range []rrnrule.Rule{c.check.Message(""), c.check.Message("previous").Message("")} {
			form := anyForm{NationalNumber: "invalid"}
			errs, err := validation.Validate(ctx, &form, rule.Field(&form.NationalNumber, check))
			if err != nil {
				t.Fatal(err)
			}
			if got := errs.Messages("national_number"); len(got) != 1 || got[0] != c.want {
				t.Errorf("an empty Message gave a message that is not the default %q", c.want)
			}
		}
	}

	// Without a label, the framework makes one from the path, in lowercase
	// words.
	type camelForm struct {
		LastName string
	}
	camel := camelForm{LastName: "invalid"}
	errs, err := validation.Validate(ctx, &camel, rule.Field(&camel.LastName, rrnrule.Any().Message("Check the :attribute.")))
	if err != nil {
		t.Fatal(err)
	}
	if got := errs.Messages("LastName"); len(got) != 1 || got[0] != "Check the last name." {
		t.Errorf("a field in camel case got %v", got)
	}

	type rejected struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	client := newTestApp(t)
	// A label goes into the message. Under errors the field keeps its path.
	res := client.PostBody("/api/labeled", "application/json", []byte(`{"national_number":"bad"}`))
	var labeled rejected
	if res.Status != 422 || json.Unmarshal([]byte(res.Body), &labeled) != nil || labeled.Message != "Check the national register number." {
		t.Errorf("a labeled field gave %d with the message %q", res.Status, labeled.Message)
	}
	if messages := labeled.Errors["national_number"]; len(labeled.Errors) != 1 || len(messages) != 1 || messages[0] != "Check the national register number." {
		t.Error("a labeled field is not named by its path under errors")
	}

	// A field inside a map is named by its key in that label: in lowercase
	// words for a key that is a word, and as the path is for a key that is a
	// number. So a message that names the field carries a submitted key.
	for key, message := range map[string]string{
		"guest": "Check the payments.guest.national number.",
		digits:  "Check the payments." + digits + ".national_number.",
	} {
		res := client.PostBody("/api/message-batch", "application/json", []byte(`{"payments":{"`+key+`":{"national_number":"bad"}}}`))
		var batch rejected
		if res.Status != 422 || json.Unmarshal([]byte(res.Body), &batch) != nil || batch.Message != message {
			t.Errorf("a field under a map key got the message %q, want %q", batch.Message, message)
		}
		path := "payments." + key + ".national_number"
		if messages := batch.Errors[path]; len(batch.Errors) != 1 || len(messages) != 1 || messages[0] != message {
			t.Error("a field under a map key is not named by its path under errors")
		}
	}
}

// TestTheFrameworksPlaceholders: the framework fills a message's placeholders
// in, in one pass. :attribute is the label, and :Attribute and :ATTRIBUTE the
// same with a capital first letter and in capitals. :index and :position are
// the index of the field in a list, counted from 0 and from 1; a map key that
// is a whole number is taken for an index. A path with such a segment in it
// stays as it is, every segment of it, and a digit inside a word is no number.
// A label goes in as it is: a placeholder written in it stays. None of this
// is the package's doing: the test holds what the validation guide says of it.
func TestTheFrameworksPlaceholders(t *testing.T) {
	client := newTestApp(t)
	for _, c := range []struct {
		name, route, body, path, message string
	}{
		{
			"a map keyed by a word", "/placeholders-batch", `{"payments":{"guest":{"national_number":"bad"}}}`,
			"payments.guest.national_number",
			"Item :index, :position, Payments.guest.national number, PAYMENTS.GUEST.NATIONAL NUMBER, payments.guest.national number.",
		},
		{
			"a map keyed by a word with a digit in it", "/placeholders-batch", `{"payments":{"room2":{"national_number":"bad"}}}`,
			"payments.room2.national_number",
			"Item :index, :position, Payments.room2.national number, PAYMENTS.ROOM2.NATIONAL NUMBER, payments.room2.national number.",
		},
		{
			"a map keyed by a number", "/placeholders-batch", `{"payments":{"` + digits + `":{"national_number":"bad"}}}`,
			"payments." + digits + ".national_number",
			"Item " + digits + ", 93091700378, Payments." + digits + ".national_number, PAYMENTS." + digits + ".NATIONAL_NUMBER, payments." + digits + ".national_number.",
		},
		{
			"a list", "/placeholders-list", `{"items":[{"national_number":"bad"}]}`,
			"items.0.national_number",
			"Item 0, 1, Items.0.national_number, ITEMS.0.NATIONAL_NUMBER, items.0.national_number.",
		},
		{
			"a list inside a map keyed by a word", "/placeholders-groups", `{"groups":{"guest":[{"national_number":"bad"}]}}`,
			"groups.guest.0.national_number",
			"Item 0, 1, Groups.guest.0.national_number, GROUPS.GUEST.0.NATIONAL_NUMBER, groups.guest.0.national_number.",
		},
	} {
		res := client.PostBody("/api"+c.route, "application/json", []byte(c.body))
		var got struct {
			Message string              `json:"message"`
			Errors  map[string][]string `json:"errors"`
		}
		if res.Status != 422 || json.Unmarshal([]byte(res.Body), &got) != nil || got.Message != c.message || len(got.Errors) != 1 ||
			len(got.Errors[c.path]) != 1 || got.Errors[c.path][0] != c.message {
			t.Errorf("%s: the 422 is not the message and the path the guide describes", c.name)
		}
	}

	// A rule of the framework's own names the field by that label too.
	for key, message := range map[string]string{
		"guest": "The payments.guest.national number field is required.",
		digits:  "The payments." + digits + ".national_number field is required.",
	} {
		res := client.PostBody("/api/batch", "application/json", []byte(`{"payments":{"`+key+`":{}}}`))
		var got struct {
			Message string              `json:"message"`
			Errors  map[string][]string `json:"errors"`
		}
		path := "payments." + key + ".national_number"
		if res.Status != 422 || json.Unmarshal([]byte(res.Body), &got) != nil || got.Message != message || len(got.Errors) != 1 ||
			len(got.Errors[path]) != 1 || got.Errors[path][0] != message {
			t.Errorf("a rule of the framework under the map key %q did not name the field by the label the guide describes", key)
		}
	}

	// A label goes in as it is.
	ctx := context.Background()
	form := anyForm{NationalNumber: "invalid"}
	errs, err := validation.Validate(ctx, &form, rule.Field(&form.NationalNumber, rrnrule.Any().Message("Check the :attribute.")).Label("literal :attribute"))
	if err != nil {
		t.Fatal(err)
	}
	if got := errs.Messages("national_number"); len(got) != 1 || got[0] != "Check the literal :attribute." {
		t.Error("a label with a placeholder written in it did not go in as it is")
	}
}

// TestAFailedBrowserFormFlashesTheErrors: DontFlash keeps a field's value out
// of the old input, and only a field whose path it lists. The errors are
// flashed whatever it lists, each under its field's path. So a submitted map
// key reaches the session in that path, and a message that names the field
// reaches it with them: the guide says to keep numbers out of map keys, and
// to write fixed messages.
func TestAFailedBrowserFormFlashesTheErrors(t *testing.T) {
	path := "payments." + digits + ".national_number"
	message := "Check the payments." + digits + ".national_number."
	form := url.Values{"payments[" + digits + "][national_number]": {"bad"}}

	// The application lists the field of its own form only: the value under
	// the map is flashed too.
	newTestApp(t).From("/register").Post("/message-batch", form).
		AssertRedirect("/register").
		AssertSessionHasInput(path, "bad").
		AssertInvalidMessage(path, message)

	// With the field's path under any key listed, the value stays out of the
	// old input. The errors do not stay out of the session.
	const underAnyKey = "payments.*.national_number"
	newTestAppFlashing(t, "national_number", underAnyKey).From("/register").Post("/message-batch", form).
		AssertRedirect("/register").
		AssertSessionMissingInput(path).
		AssertInvalidMessage(path, message)
	newTestAppFlashing(t, "national_number", underAnyKey).From("/register").Post("/batch", form).
		AssertRedirect("/register").
		AssertSessionMissingInput(path).
		AssertInvalidMessage(path, anyMessage)
}

// ContactFilter is the optional field of the validation guide.
type ContactFilter struct {
	NationalNumber *string `json:"national_number"`
}

func (f *ContactFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

// TestGuideSnippets keeps the validation guide's code compiling.
func TestGuideSnippets(t *testing.T) {
	var form RegistrationForm
	var filter ContactFilter
	_ = rule.Field(&form.NationalNumber, rrnrule.Any().Message("Enter a valid :attribute.")).Label("national register number")
	_ = rule.Field(&form.NationalNumber, rule.Message(rrnrule.Any(), "Check the :attribute."))
	_, _ = validation.Validate(context.Background(), &filter)

	// The walkthrough's handler.
	_ = func(r *web.Request) *web.Response {
		form, err := r.Validate[RegistrationForm]()
		if err != nil {
			return web.Fail(err)
		}
		// The rule has passed, so ParseDigits cannot fail here.
		n, _ := rrn.ParseDigits(form.NationalNumber)
		year, _ := n.BirthYear()
		return web.Text(fmt.Sprint(year))
	}
}
