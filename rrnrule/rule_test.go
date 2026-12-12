package rrnrule_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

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

// nameForm is a form with one field and no rule: the name this test submits
// to it binds, and nothing is validated.
type nameForm struct {
	Name string `json:"name"`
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
				// A handler that names its error bag (TestAFailedBrowserFormFlashesTheErrors).
				route.Post("/register-in", func(r *web.Request) *web.Response {
					form, err := r.ValidateIn[RegistrationForm]("fixed-bag")
					if err != nil {
						return web.Fail(err)
					}
					return web.Text(form.NationalNumber)
				})
				// A handler that names a bag on one validation and on the next names none
				// (TestAFailedBrowserFormFlashesTheErrors).
				route.Post("/register-then", func(r *web.Request) *web.Response {
					if _, err := r.ValidateIn[nameForm]("fixed-bag"); err != nil {
						return web.Fail(err)
					}
					form, err := r.Validate[RegistrationForm]()
					if err != nil {
						return web.Fail(err)
					}
					return web.Text(form.NationalNumber)
				})
				// Keep the initial failure across a later body or query validation.
				for _, c := range []struct {
					path        string
					body, query bool
				}{
					{path: "/register-saved", body: true},
					{path: "/register-saved-query", query: true},
					{path: "/register-saved-body-query", body: true, query: true},
				} {
					route.Post(c.path, func(r *web.Request) *web.Response {
						form, saved := r.Validate[RegistrationForm]()
						if saved == nil {
							return web.Text(form.NationalNumber)
						}
						if c.body {
							if _, err := r.ValidateIn[nameForm]("after"); err != nil {
								return web.Fail(err)
							}
						}
						if c.query {
							var query nameForm
							if err := r.QueryInto(&query, rule.Field(&query.Name, rule.Required)); err != nil {
								return web.Fail(err)
							}
							if query.Name != "filter" {
								return web.Text("query binding failed")
							}
						}
						return web.Fail(saved)
					})
				}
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
					form := requiredTypedFilter{NationalNumber: digitsNumber, Page: 1}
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
				route.Post("/labeled-placeholders-batch", func(r *web.Request) *web.Response { return ok[labeledPlaceholdersBatch](r) })
				route.Post("/other-labeled-batch", func(r *web.Request) *web.Response { return ok[otherLabeledBatch](r) })
				route.Post("/position-label-batch", func(r *web.Request) *web.Response { return ok[positionLabelBatch](r) })
				route.Post("/fixed-position-label-batch", func(r *web.Request) *web.Response { return ok[fixedPositionLabelBatch](r) })
				// A filter with a map (TestQueryIntoWithAMap).
				route.Get("/required-map-filter", requiredMapFilterResponse)
				route.Get("/optional-map-filter", optionalMapFilterResponse)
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

// rejection is the whole body of a validation error: a message at the top,
// and under errors the messages of each field that failed.
type rejection struct {
	Message string
	Errors  map[string][]string
}

// body returns the rejection as Go decodes its JSON, to compare a whole body
// with it.
func (r rejection) body() map[string]any {
	fields := make(map[string]any, len(r.Errors))
	for path, messages := range r.Errors {
		list := make([]any, len(messages))
		for i, message := range messages {
			list[i] = message
		}
		fields[path] = list
	}
	return map[string]any{"message": r.Message, "errors": fields}
}

// assertRejected fails the test unless res has the status, and its JSON is
// the rejection of one field: message at the top and as the one message under
// path, and no other decoded member. The failure names the case only: a
// response can hold what was submitted.
func assertRejected(t *testing.T, res *webtest.Response, status int, name, path, message string) {
	t.Helper()
	assertRejection(t, res, status, name, rejection{Message: message, Errors: map[string][]string{path: {message}}})
}

// assertRejection fails the test unless res has the status, and its body is
// want as JSON decodes it: the same members, with their names as written and
// in any order, no member named twice, and no other decoded member. A member
// the framework adds can hold what was submitted, and so can a second member
// that hides the first. The failure names the case only.
func assertRejection(t *testing.T, res *webtest.Response, status int, name string, want rejection) {
	t.Helper()
	if res.Status != status || !isRejection([]byte(res.Body), want) {
		t.Errorf("%s: the response is not the status and the whole body the guide describes", name)
	}
}

// isRejection reports whether body is want as JSON decodes it: the same
// members, with their names as written and in any order, no member named
// twice, and no other decoded member.
func isRejection(body []byte, want rejection) bool {
	var got map[string]any
	return !duplicates(json.NewDecoder(bytes.NewReader(body))) &&
		json.Unmarshal(body, &got) == nil && reflect.DeepEqual(got, want.body())
}

// duplicates reads one JSON value from dec and reports whether it cannot be
// read, or an object in it names a member twice, at any depth: Go's decoder
// keeps the last of two members with one name.
func duplicates(dec *json.Decoder) bool {
	token, err := dec.Token()
	if err != nil {
		return true
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return false
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			token, err := dec.Token()
			if err != nil {
				return true
			}
			name := token.(string)
			if seen[name] {
				return true
			}
			seen[name] = true
			if duplicates(dec) {
				return true
			}
		}
		_, err = dec.Token()
		return err != nil
	case '[':
		for dec.More() {
			if duplicates(dec) {
				return true
			}
		}
		_, err = dec.Token()
		return err != nil
	}
	return false
}

// TestIsRejectionReadsTheWholeBody: the comparison of a rejection sees every
// decoded member, with its name as written and in any order, and refuses a
// member named twice, at the top and under errors: Go's decoder would keep
// the last and hide the first.
func TestIsRejectionReadsTheWholeBody(t *testing.T) {
	want := rejection{Message: anyMessage, Errors: map[string][]string{"national_number": {anyMessage}}}
	const field = `,"errors":{"national_number":["` + anyMessage + `"]}}`
	for _, c := range []struct {
		name string
		body string
		want bool
	}{
		{"the body as the framework writes it", `{"message":"` + anyMessage + `"` + field, true},
		{"the members in another order, with whitespace", " { \"errors\" : { \"national_number\" : [ \"" + anyMessage + "\" ] } , \"message\" : \"" + anyMessage + "\" } ", true},
		{"a member named twice at the top", `{"message":"another","errors":{"national_number":["` + anyMessage + `"]},"message":"` + anyMessage + `"}`, false},
		{"a member named twice under errors", `{"message":"` + anyMessage + `","errors":{"national_number":["another"],"national_number":["` + anyMessage + `"]}}`, false},
		{"another member at the top", `{"audit":"another","message":"` + anyMessage + `"` + field, false},
		{"another field under errors", `{"message":"` + anyMessage + `","errors":{"audit":["another"],"national_number":["` + anyMessage + `"]}}`, false},
		{"a name in another case", `{"Message":"` + anyMessage + `"` + field, false},
		{"a second message for the field", `{"message":"` + anyMessage + `","errors":{"national_number":["` + anyMessage + `","another"]}}`, false},
		{"text after the body", `{"message":"` + anyMessage + `"` + field + ` {}`, false},
		{"not JSON", `<html>another</html>`, false},
	} {
		if got := isRejection([]byte(c.body), want); got != c.want {
			t.Errorf("%s: the comparison of the body answered wrongly", c.name)
		}
	}
}

// assertStatusIs fails the test unless res has the status. The failure names
// the case only: the framework's own assertion prints the response, which can
// hold what was submitted.
func assertStatusIs(t *testing.T, res *webtest.Response, status int, name string) {
	t.Helper()
	if res.Status != status {
		t.Errorf("%s: the response does not have the status the guide describes", name)
	}
}

// assertBodyIs fails the test unless res has the status and the body. The
// failure names the case only.
func assertBodyIs(t *testing.T, res *webtest.Response, status int, name, body string) {
	t.Helper()
	if res.Status != status || res.Body != body {
		t.Errorf("%s: the response is not the status and the body the guide describes", name)
	}
}

// assertRedirectsTo fails the test unless the response to the request the
// test sent is a redirect to location. The failure names the case only: the
// framework's own assertion prints the response, which can hold what was
// submitted. Redirect documents the status and destination.
func assertRedirectsTo(t *testing.T, res *webtest.Response, location, name string) {
	t.Helper()
	sent := res
	if len(res.Redirects) > 0 {
		sent = res.Redirects[0]
	}
	if sent.Status != http.StatusFound || sent.Header.Get("Location") != location {
		t.Errorf("%s: the response is not the redirect the guide describes", name)
	}
}

// flashed returns the session of the request the test sent, which holds what
// that request flashed for the next request.
func flashed(t *testing.T, res *webtest.Response) *session.Session {
	t.Helper()
	sent := res
	if len(res.Redirects) > 0 {
		sent = res.Redirects[0]
	}
	if sent.Request == nil || !sent.Request.HasSession() {
		t.Fatal("the request the test sent had no session")
	}
	return sent.Request.Session()
}

// object is a map as the session decodes it.
type object = map[string]any

// assertOldInputIs fails the test unless the old input in the session is
// want, the whole of it: no key more, and under each key nothing more. The
// failure names the case only: old input is what was submitted. "_old_input"
// is the session's key for the old input, which the framework does not
// export.
func assertOldInputIs(t *testing.T, s *session.Session, name string, want object) {
	t.Helper()
	got, _ := s.Value[object]("_old_input")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: the old input in the session is not what the guide says, as a whole", name)
	}
}

// assertFlashedErrors fails the test unless one error bag, and no other, is
// flashed in the session: bag, or the default bag for "", with one field,
// path, that has one message. The failure names the case only.
func assertFlashedErrors(t *testing.T, s *session.Session, name, bag, path, message string) {
	t.Helper()
	bags := s.ErrorBags()
	errs, flashedIn := bags[cmp.Or(bag, session.DefaultBag)]
	if len(bags) != 1 || !flashedIn || !oneFieldError(errs, path, message) {
		t.Errorf("%s: the errors in the session are not one message under the field's path in the one bag, as the guide says", name)
	}
}

// isFailure reports whether err is what a rule of this package returns for a
// value it refuses: a failure named "rrn" with message, no value for another
// placeholder, and no other error. An empty message asks for no error at all.
func isFailure(err error, message string) bool {
	if message == "" {
		return err == nil
	}
	failure, ok := err.(*validation.Failure)
	return ok && failure != nil && failure.Rule == "rrn" && failure.Message == message && len(failure.Replace) == 0
}

// oneFieldError reports whether errs is one field error, for path, with want
// as its one message, or nothing at all when want is empty.
func oneFieldError(errs validation.Errors, path, want string) bool {
	if want == "" {
		return len(errs) == 0
	}
	return len(errs) == 1 && errs[0].Field == path && len(errs[0].Messages) == 1 && errs[0].Messages[0] == want
}

// parsed is text as a number for a test. A failure is a fixed sentence: an
// error can name what it was given.
func parsed(t testing.TB, text string) rrn.Number {
	t.Helper()
	n, err := rrn.Parse(text)
	if err != nil {
		t.Fatal("a number a test uses was not parsed")
	}
	return n
}

// digitsNumber is digits as a number, for the handlers of the filters, which
// have no test to fail. A panic here is a fixed sentence.
var digitsNumber = func() rrn.Number {
	n, err := rrn.ParseDigits(digits)
	if err != nil {
		panic("the number the filters start from was not parsed")
	}
	return n
}()

// labeledPlaceholdersForm has a fixed label, a message with the placeholders,
// and a rule of the framework's that names another field.
type labeledPlaceholdersForm struct {
	NationalNumber string `json:"national_number"`
	Other          string `json:"other"`
}

func (f *labeledPlaceholdersForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("Item :index, :position, :ATTRIBUTE, :attribute."), rule.Same(&f.Other)).Label("fixed label"),
	)
}

// labeledPlaceholdersBatch has a map of labeledPlaceholdersForm.
type labeledPlaceholdersBatch struct {
	Payments map[string]labeledPlaceholdersForm `json:"payments"`
}

// positionLabelForm has a label with the position placeholders in it, a
// message with each form of :attribute, and a rule of the framework's that
// names another field.
type positionLabelForm struct {
	NationalNumber string `json:"national_number"`
	Other          string `json:"other"`
}

func (f *positionLabelForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("Item :index, :position, :Attribute, :ATTRIBUTE, :attribute."), rule.Same(&f.Other)).Label("row :index/:position :attribute"),
	)
}

// positionLabelBatch has a map of positionLabelForm.
type positionLabelBatch struct {
	Payments map[string]positionLabelForm `json:"payments"`
}

// fixedPositionLabelForm has a label with the position placeholders in it,
// and a message with :attribute only.
type fixedPositionLabelForm struct {
	NationalNumber string `json:"national_number"`
}

func (f *fixedPositionLabelForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("Check the :attribute.")).Label("fixed :index at :position"),
	)
}

// fixedPositionLabelBatch has a map of fixedPositionLabelForm.
type fixedPositionLabelBatch struct {
	Payments map[string]fixedPositionLabelForm `json:"payments"`
}

// otherLabeledForm is labeledPlaceholdersForm with a label on the other field
// too.
type otherLabeledForm struct {
	NationalNumber string `json:"national_number"`
	Other          string `json:"other"`
}

func (f *otherLabeledForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any().Message("At :index, :position, :attribute."), rule.Same(&f.Other)).Label("local label"),
		rule.Field(&f.Other).Label("the other field"),
	)
}

// otherLabeledBatch has a map of otherLabeledForm.
type otherLabeledBatch struct {
	Payments map[string]otherLabeledForm `json:"payments"`
}

func TestModesAndHTTPForms(t *testing.T) {
	client := newTestApp(t)
	// A failure names the case only: a response can hold what was submitted.
	post := func(path, body string, want int) {
		t.Helper()
		assertStatusIs(t, client.PostBody("/api"+path, "application/json", []byte(body)), want, path)
	}

	// Any accepts the human form, the digits, and whitespace around them.
	for _, body := range []string{`"` + human + `"`, `"` + digits + `"`, `"93 09 17 003 77"`, `" 93.09.17-003.77 "`} {
		post("/any", `{"national_number":`+body+`}`, 200)
	}
	// Digits accepts exactly 11 digits, with outer whitespace trimmed by Laravel.
	post("/digits", `{"national_number":"`+digits+`"}`, 200)
	post("/digits", `{"national_number":" 93091700377 "}`, 200)
	// Every other value is rejected with the rule's default message, at the
	// top and under the field, and with nothing else in the response.
	defaults := map[string]string{"/any": anyMessage, "/digits": digitsMessage}
	for _, path := range []string{"/any", "/digits"} {
		for _, body := range []string{`"93.09.17-003.77"`, `"93091700378"`, `"9309170037"`, `"930917003777"`, `"abcdefghijk"`, `"not a number"`, `"٩٣٠٩١٧٠٠٣٧٧"`} {
			if path == "/any" && body == `"93.09.17-003.77"` {
				continue
			}
			assertRejected(t, client.PostBody("/api"+path, "application/json", []byte(`{"national_number":`+body+`}`)), 422, "a rejected value under "+path[1:], "national_number", defaults[path])
		}
	}
	assertRejected(t, client.PostJSON("/api/any", map[string]any{"national_number": "93091700378"}), 422, "a wrong check digit under Any", "national_number", anyMessage)
	assertRejected(t, client.PostJSON("/api/digits", map[string]any{"national_number": human}), 422, "the human form under Digits", "national_number", digitsMessage)

	// A named string type without UnmarshalText is read as a string.
	post("/named", `{"national_number":"93.09.17-003.77"}`, 200)
	assertRejected(t, client.PostBody("/api/named", "application/json", []byte(`{"national_number":"nope"}`)), 422, "a named string type, a rejected value", "national_number", anyMessage)

	// A browser form: the number is not flashed into the session, the other
	// field is, and the errors are.
	assertBodyIs(t, client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {digits}}), 200, "an accepted browser form", digits)
	res := client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {"93091700378"}})
	assertRedirectsTo(t, res, "/register", "a failed browser form")
	s := flashed(t, res)
	assertFlashedErrors(t, s, "a failed browser form", "", "national_number", digitsMessage)
	assertOldInputIs(t, s, "a failed browser form", object{"name": "Jane"})
	// A blank number is skipped by the rule, and rule.Required catches it:
	// that is what rule.Required is for, as the guide says.
	res = client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {"   "}})
	assertRedirectsTo(t, res, "/register", "a blank number")
	s = flashed(t, res)
	assertFlashedErrors(t, s, "a blank number", "", "national_number", "The national number field is required.")
	assertOldInputIs(t, s, "a blank number", object{"name": "Jane"})
}

func TestOptionalSometimesAndNonStringInputs(t *testing.T) {
	client := newTestApp(t)

	// Optional (*string) skips missing, null and blank.
	for name, body := range map[string]map[string]any{
		"missing": {}, "null": {"national_number": nil}, "blank": {"national_number": ""},
		"spaces": {"national_number": "   "}, "the digits": {"national_number": digits},
	} {
		assertStatusIs(t, client.PostJSON("/api/optional", body), 200, "an optional field, "+name)
	}
	assertRejected(t, client.PostJSON("/api/optional", map[string]any{"national_number": "bad"}), 422, "an optional field", "national_number", anyMessage)

	// Sometimes[string]: omitted skips every rule, Required included; null and invalid fail.
	assertStatusIs(t, client.PostJSON("/api/sometimes", map[string]any{}), 200, "a Sometimes field, omitted")
	assertStatusIs(t, client.PostJSON("/api/sometimes", map[string]any{"national_number": human}), 200, "a Sometimes field, the human form")
	assertRejected(t, client.PostJSON("/api/sometimes", map[string]any{"national_number": nil}), 422, "a Sometimes field, null", "national_number", "The national number field is required.")
	assertRejected(t, client.PostJSON("/api/sometimes", map[string]any{"national_number": "bad"}), 422, "a Sometimes field, a rejected value", "national_number", anyMessage)

	// A JSON number is not a string: the binder refuses it on a field typed as
	// text with its own message, and the rule refuses it on a field typed any,
	// with its own. A JSON number with a leading zero is not JSON at all: the
	// framework answers 400 with one message, and no field.
	for _, path := range []string{"/any", "/digits", "/sometimes"} {
		assertRejected(t, client.PostJSON("/api"+path, map[string]any{"national_number": 93091700377}), 422, "a JSON number, "+path,
			"national_number", "The national number field must be a string.")
	}
	assertRejected(t, client.PostJSON("/api/any-field", map[string]any{"national_number": 93091700377}), 422, "a JSON number on a field typed any",
		"national_number", anyMessage)
	for name, value := range map[string]any{"a bool": true, "a list": []any{}, "a map": map[string]any{}} {
		assertRejected(t, client.PostJSON("/api/any-field", map[string]any{"national_number": value}), 422, "an any field with "+name, "national_number", anyMessage)
	}
	assertBodyIs(t, client.PostBody("/api/any", "application/json", []byte(`{"national_number":093091700377}`)), 400, "a JSON number with a leading zero", `{"message":"The request body is not valid JSON."}`)
}

// TestTypesThatReadTextFail: the binder hands the digits of a JSON number to
// any type with UnmarshalText, and json.Number is a number, so a rule cannot
// know what the request sent for such a field. Every rule fails them.
func TestTypesThatReadTextFail(t *testing.T) {
	client := newTestApp(t)
	messages := map[string]string{"any": anyMessage, "digits": digitsMessage, "zero": anyMessage}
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
				assertRejected(t, client.PostBody("/api/"+dir+"/"+name, "application/json", []byte(`{"national_number":`+number+`}`)), 422,
					"the "+dir+"/"+name+" field", "national_number", want)
			}
		}
	}

	// Called directly, the rules answer the same, in every mode: a failure
	// named "rrn" with the rule's default message, no value for another
	// placeholder, and no other error. A failure of the test names the rule
	// and the case only.
	ctx := context.Background()
	rules := map[string]rrnrule.Rule{"any": rrnrule.Any(), "digits": rrnrule.Digits(), "zero": {}}
	for name, check := range rules {
		for i, value := range []any{
			json.Number(digits), readingText(digits), normalizingText(human),
			93091700377, int64(93091700377), true, []string{digits}, map[string]string{}, nil, "",
		} {
			if err := check.Validate(ctx, validation.Field{Value: value}); !isFailure(err, messages[name]) {
				t.Errorf("the %s rule did not refuse a value it cannot trust with its default message, case %d", name, i)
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
			want := ""
			if !accepted[i] {
				want = messages[name]
			}
			if err := rules[name].Validate(ctx, validation.Field{Value: value}); !isFailure(err, want) {
				t.Errorf("the %s rule answers wrongly for a named string type, case %d", name, i)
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
		assertBodyIs(t, client.PostJSON("/api/blank/"+name, map[string]any{"national_number": 93091700377}), 200, name+": a blank", `present=true text=""`)
		assertRejected(t, client.PostJSON("/api/blank-required/"+name, map[string]any{"national_number": 93091700377}), 422,
			name+": a blank, required", "national_number", "The national number field is required.")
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
		assertRejected(t, client.PostJSON("/api/typed-any", map[string]any{"national_number": number}), 422, "a typed field", "national_number", anyMessage)
		assertRejected(t, client.PostJSON("/api/typed-ptr-any", map[string]any{"national_number": number}), 422, "a typed pointer field", "national_number", anyMessage)
	}
	// A JSON number binds to a number, also under a key with a dot.
	assertRejected(t, client.PostJSON("/api/typed-any", map[string]any{"national_number": 93091700377}), 422, "a typed field, a JSON number", "national_number", anyMessage)
	assertRejected(t, client.PostJSON("/api/typed-batch", map[string]any{
		"payments": map[string]any{"invoice.2026": map[string]any{"national_number": 93091700377}},
	}), 422, "a typed field under a key with a dot", "payments.invoice.2026.national_number", anyMessage)
	assertRejected(t, client.PostJSON("/api/typed-batch", map[string]any{
		"payments": map[string]any{"invoice": map[string]any{"national_number": digits}},
	}), 422, "a typed field under a map", "payments.invoice.national_number", anyMessage)

	// A blank is skipped like for any rule: the field is then the zero value.
	assertStatusIs(t, client.PostJSON("/api/typed-any", map[string]any{"national_number": ""}), 200, "a blank typed field")
	assertStatusIs(t, client.PostJSON("/api/typed-any", map[string]any{"national_number": nil}), 200, "a null typed field")
	assertStatusIs(t, client.PostJSON("/api/typed-ptr-any", map[string]any{"national_number": nil}), 200, "a null typed pointer")
	// Text that is not a number fails in the binder, before any rule runs.
	assertRejected(t, client.PostJSON("/api/typed-any", map[string]any{"national_number": "nope"}), 422,
		"a typed field, text that is not a number", "national_number", "The national number field is invalid.")

	assertRejected(t, client.PostJSON("/api/typed-digits", map[string]any{"national_number": digits}), 422,
		"a typed field under Digits", "national_number", digitsMessage)
}

// TestTypedFieldWithoutARequest: without request input, Any accepts a typed
// field that holds a number and rejects the zero value, which rule.Required
// alone passes (laravel/go-framework#461). Digits cannot know the form of a
// typed value.
func TestTypedFieldWithoutARequest(t *testing.T) {
	ctx := context.Background()
	// A failure names the form's type and the case: the result is compared
	// whole, and never printed.
	validate := func(i int, form any, want string) {
		t.Helper()
		errs, err := validation.Validator{}.Validate(ctx, validation.Input{Target: form})
		if err != nil {
			t.Fatal("Validate itself failed, before it judged the field")
		}
		if !oneFieldError(errs, "national_number", want) {
			t.Errorf("%T, case %d: the result is not one message for the field alone, or none", form, i)
		}
	}
	// Without request input, Any accepts a typed field that holds a number and
	// rejects the zero value with its default message, which rule.Required
	// alone passes. Digits cannot know the form of a typed value.
	validate(1, &typedAnyForm{NationalNumber: parsed(t, human)}, "")
	validate(2, &typedAnyForm{NationalNumber: parsed(t, digits)}, "")
	validate(3, &typedAnyForm{}, anyMessage)
	number := parsed(t, digits)
	validate(4, &typedPtrAnyForm{NationalNumber: &number}, "")
	// A nil pointer is a missing field: the rule skips it, and Required fails it.
	validate(5, &typedPtrAnyForm{}, "")
	validate(6, &typedDigitsForm{NationalNumber: parsed(t, digits)}, digitsMessage)

	var nilPointer typedPtrAnyForm
	if errs, err := validation.Validate(ctx, &nilPointer,
		rule.Field(&nilPointer.NationalNumber, rule.Required, rrnrule.Any())); err != nil ||
		!oneFieldError(errs, "national_number", "The national number field is required.") {
		t.Fatal("Required and Any on a nil pointer: the result is not Required's message, once, for the field alone")
	}
	var zero typedAnyForm
	if errs, err := validation.Validate(ctx, &zero, rule.Field(&zero.NationalNumber, rule.Required)); err != nil ||
		!oneFieldError(errs, "national_number", "") {
		t.Fatal("Required alone on the zero value: the field has a message")
	}
	if errs, err := validation.Validate(ctx, &zero,
		rule.Field(&zero.NationalNumber, rule.Required, rrnrule.Any())); err != nil ||
		!oneFieldError(errs, "national_number", anyMessage) {
		t.Fatal("Required and Any on the zero value: the result is not Any's default message, once, for the field alone")
	}
}

// TestKeysWithDotsAndUnrelatedInput: a rule judges the field's own value only.
func TestKeysWithDotsAndUnrelatedInput(t *testing.T) {
	client := newTestApp(t)
	// A failure names the case only: a response can hold what was submitted,
	// under a submitted key.
	assertStatusIs(t, client.PostBody("/api/batch", "application/json", []byte(`{"payments":{"invoice.2026":{"national_number":"`+digits+`"}}}`)), 200, "a key with a dot, the digits")
	assertRejected(t, client.PostBody("/api/batch", "application/json", []byte(`{"payments":{"invoice.2026":{"national_number":`+digits+`}}}`)), 422, "a key with a dot, a JSON number",
		"payments.invoice.2026.national_number", "The payments.invoice.2026.national number field must be a string.")
	assertRejected(t, client.PostBody("/api/batch", "application/json", []byte(`{"payments":{"invoice.2026":{"national_number":"bad"}}}`)), 422, "a key with a dot, a rejected value",
		"payments.invoice.2026.national_number", anyMessage)
	assertStatusIs(t, client.PostBody("/api/item", "application/json", []byte(`{"item":{"national_number":"`+digits+`"},"item.national_number":`+digits+`}`)), 200, "a key with a dot beside a nested field, the digits")
	assertRejected(t, client.PostBody("/api/item", "application/json", []byte(`{"item":{"national_number":"bad"},"item.national_number":"`+digits+`"}`)), 422, "a key with a dot beside a nested field, a rejected value",
		"item.national_number", anyMessage)
}

// TestANumberAsAMapKeyIsInNoMessage: the rules' default messages are fixed
// text, so a submitted map key, which is part of its field's path, is in no
// default message: neither in the message of the 422 nor in a field's
// messages. The framework still puts the key under errors, as the key of its
// entry: so a form must not take a number as a key.
func TestANumberAsAMapKeyIsInNoMessage(t *testing.T) {
	client := newTestApp(t)
	body := `{"payments":{"` + digits + `":{"national_number":"bad"}}}`
	assertRejected(t, client.PostBody("/api/batch", "application/json", []byte(body)), 422,
		"a number as a map key", "payments."+digits+".national_number", anyMessage)
}

// TestMessages: a message given with Message or rule.Message is the caller's,
// with the field's label filled in; and a rejected value gives one error with
// the rule's default message, for each rule, and nothing added to it.
func TestMessages(t *testing.T) {
	ctx := context.Background()
	form := anyForm{NationalNumber: "invalid"}
	errs, err := validation.Validate(ctx, &form,
		rule.Field(&form.NationalNumber, rrnrule.Any().Message("Enter a valid :attribute.")).Label("national register number"),
	)
	if err != nil {
		t.Fatal("Validate itself failed, before it judged the field")
	}
	if !oneFieldError(errs, "national_number", "Enter a valid national register number.") {
		t.Fatal("Message with a label did not give the first message of the guide")
	}
	errs, err = validation.Validate(ctx, &form,
		rule.Field(&form.NationalNumber, rule.Message(rrnrule.Any().Message("ignored"), "Check the :attribute.")),
	)
	if err != nil {
		t.Fatal("Validate itself failed, before it judged the field")
	}
	if !oneFieldError(errs, "national_number", "Check the national number.") {
		t.Fatal("rule.Message without a label did not give the second message of the guide")
	}
	// A rejected value gives one error, for each rule, with the default
	// message and nothing added to it: in digits, in the human form and with
	// spaces, and as letters. A number in its human form is rejected by
	// Digits alone, the same way. The failure prints neither the value nor
	// the message it got.
	for _, value := range []string{"93091700378", "93.09.17-003.78", "93 09 17 003 78", "abcdefghijk", human} {
		for _, c := range []struct {
			check   rrnrule.Rule
			message string
		}{{rrnrule.Any(), anyMessage}, {rrnrule.Digits(), digitsMessage}} {
			if value == human && c.check == rrnrule.Any() {
				continue
			}
			f := anyForm{NationalNumber: value}
			errs, err := validation.Validate(ctx, &f, rule.Field(&f.NationalNumber, rule.Required, c.check))
			if err != nil {
				t.Fatal("Validate itself failed, before it judged the field")
			}
			if !oneFieldError(errs, "national_number", c.message) {
				t.Error("a rejected value did not give the rule's default message, once, for the field alone")
			}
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
				t.Fatal("Validate itself failed, before it judged the field")
			}
			if !oneFieldError(errs, "national_number", c.want) {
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
		t.Fatal("Validate itself failed, before it judged the field")
	}
	if !oneFieldError(errs, "LastName", "Check the last name.") {
		t.Error("a field in camel case, without a label, did not get its path in lowercase words")
	}

	client := newTestApp(t)
	// A label goes into the message. Under errors the field keeps its path.
	assertRejected(t, client.PostBody("/api/labeled", "application/json", []byte(`{"national_number":"bad"}`)), 422,
		"a labeled field", "national_number", "Check the national register number.")

	// A field inside a map is named by its key in that label: in lowercase
	// words for a key that is a word, and as the path is for a key that is a
	// number. So a message that names the field carries a submitted key.
	for key, message := range map[string]string{
		"guest": "Check the payments.guest.national number.",
		digits:  "Check the payments." + digits + ".national_number.",
	} {
		res := client.PostBody("/api/message-batch", "application/json", []byte(`{"payments":{"`+key+`":{"national_number":"bad"}}}`))
		assertRejected(t, res, 422, "a field under a map key", "payments."+key+".national_number", message)
	}
}

// TestTheFrameworksPlaceholders: the framework fills a message's placeholders
// in, in one pass, in the message and in nothing it puts there. :attribute is
// the label, and :Attribute and :ATTRIBUTE the same with a capital first
// letter and in capitals. :index and :position come from the first of the
// path's keys and indices that reads as an integer: :index is that key as it
// was sent, and :position that number plus one. A path with a segment that is
// digits only, up to what fits in 64 bits, stays as it is, every segment of
// it when the label is first built; a digit inside a word is no such segment.
// The framework replaces :index and :position in both generated and explicit
// labels. It leaves :attribute within a label as written. A label
// covers :attribute of its own field only: the position placeholders, in the
// message or in a label, and another field's label in a rule of the
// framework's, still carry a submitted key. None of this is the package's
// doing: the test holds what the validation guide says of it.
func TestTheFrameworksPlaceholders(t *testing.T) {
	client := newTestApp(t)
	// Keys too large for this or that are built here, not written out: a
	// written number of that length has windows of eleven digits, and the
	// repository's scan would have to judge each. Every window of these three
	// fails the check digits on both bases, by the owner's rule, and every
	// window of the nines holds the sequence 999 too: so none is a number the
	// register assigns, whatever year its first digits would read as.
	tooLargeForAnInt := strconv.FormatUint(1<<63, 10)
	largestInt := strconv.FormatUint(math.MaxInt, 10)
	tooLargeForBoth := strings.Repeat("9", 21)
	for _, c := range []struct {
		name, route, key, path, message string
	}{
		{"a map keyed by a word", "/placeholders-batch", "guest", "payments.guest.national_number",
			"Item :index, :position, Payments.guest.national number, PAYMENTS.GUEST.NATIONAL NUMBER, payments.guest.national number."},
		{"a map keyed by a word with a digit in it", "/placeholders-batch", "room2", "payments.room2.national_number",
			"Item :index, :position, Payments.room2.national number, PAYMENTS.ROOM2.NATIONAL NUMBER, payments.room2.national number."},
		{"a map keyed by a number", "/placeholders-batch", digits, "payments." + digits + ".national_number",
			"Item " + digits + ", 93091700378, Payments." + digits + ".national_number, PAYMENTS." + digits + ".NATIONAL_NUMBER, payments." + digits + ".national_number."},
		{"a map keyed by a number with a leading zero", "/placeholders-batch", "007", "payments.007.national_number",
			"Item 007, 8, Payments.007.national_number, PAYMENTS.007.NATIONAL_NUMBER, payments.007.national_number."},
		{"a map keyed by a number with a sign", "/placeholders-batch", "-2", "payments.-2.national_number",
			"Item -2, -1, Payments.-2.national number, PAYMENTS.-2.NATIONAL NUMBER, payments.-2.national number."},
		{"a map keyed by a number with a plus", "/placeholders-batch", "+2", "payments.+2.national_number",
			"Item +2, 3, Payments.+2.national number, PAYMENTS.+2.NATIONAL NUMBER, payments.+2.national number."},
		{"a map keyed by a number too large for an int", "/placeholders-batch", tooLargeForAnInt, "payments." + tooLargeForAnInt + ".national_number",
			"Item :index, :position, Payments." + tooLargeForAnInt + ".national_number, PAYMENTS." + tooLargeForAnInt + ".NATIONAL_NUMBER, payments." + tooLargeForAnInt + ".national_number."},
		{"a map keyed by the largest int", "/placeholders-batch", largestInt, "payments." + largestInt + ".national_number",
			"Item " + largestInt + ", " + strconv.Itoa(math.MinInt) + ", Payments." + largestInt + ".national_number, PAYMENTS." + largestInt + ".NATIONAL_NUMBER, payments." + largestInt + ".national_number."},
		{"a map keyed by a number too large for 64 bits", "/placeholders-batch", tooLargeForBoth, "payments." + tooLargeForBoth + ".national_number",
			"Item :index, :position, Payments." + tooLargeForBoth + ".national number, PAYMENTS." + tooLargeForBoth + ".NATIONAL NUMBER, payments." + tooLargeForBoth + ".national number."},
		{"a list", "/placeholders-list", "", "items.0.national_number",
			"Item 0, 1, Items.0.national_number, ITEMS.0.NATIONAL_NUMBER, items.0.national_number."},
		{"a list inside a map keyed by a word", "/placeholders-groups", "guest", "groups.guest.0.national_number",
			"Item 0, 1, Groups.guest.0.national_number, GROUPS.GUEST.0.NATIONAL_NUMBER, groups.guest.0.national_number."},
		{"a list inside a map keyed by :position", "/placeholders-groups", ":position", "groups.:position.0.national_number",
			"Item 0, 1, Groups.1.0.national_number, GROUPS.1.0.NATIONAL_NUMBER, groups.1.0.national_number."},
		{"a list inside a map keyed by a number", "/placeholders-groups", digits, "groups." + digits + ".0.national_number",
			"Item " + digits + ", 93091700378, Groups." + digits + ".0.national_number, GROUPS." + digits + ".0.NATIONAL_NUMBER, groups." + digits + ".0.national_number."},
		{"a list inside a map keyed by a number with a leading zero", "/placeholders-groups", "007", "groups.007.0.national_number",
			"Item 007, 8, Groups.007.0.national_number, GROUPS.007.0.NATIONAL_NUMBER, groups.007.0.national_number."},
	} {
		field := map[string]any{"national_number": "bad"}
		var body map[string]any
		switch c.route {
		case "/placeholders-batch":
			body = map[string]any{"payments": map[string]any{c.key: field}}
		case "/placeholders-list":
			body = map[string]any{"items": []any{field}}
		default:
			body = map[string]any{"groups": map[string]any{c.key: []any{field}}}
		}
		res := client.PostJSON("/api"+c.route, body)
		assertRejected(t, res, 422, c.name, c.path, c.message)
	}

	// Required uses the generated label too. The error key keeps the original
	// path even when a placeholder in the label is filled in.
	for _, c := range []struct {
		name, route, body, path, message string
	}{
		{"a missing field under a map keyed by a word", "/placeholders-batch", `{"payments":{"guest":{}}}`,
			"payments.guest.national_number", "The payments.guest.national number field is required."},
		{"a missing field under a map keyed by a number", "/placeholders-batch", `{"payments":{"` + digits + `":{}}}`,
			"payments." + digits + ".national_number", "The payments." + digits + ".national_number field is required."},
		{"a missing field in a list under a map keyed by a word", "/placeholders-groups", `{"groups":{"Camel_Key":[{}]}}`,
			"groups.Camel_Key.0.national_number", "The groups.Camel_Key.0.national_number field is required."},
		{"a missing field in a list under :position", "/placeholders-groups", `{"groups":{":position":[{}]}}`,
			"groups.:position.0.national_number", "The groups.1.0.national_number field is required."},
		{"a missing field in a list under :index", "/placeholders-groups", `{"groups":{":index":[{}]}}`,
			"groups.:index.0.national_number", "The groups.0.0.national_number field is required."},
		{"a missing field in a list under :attribute", "/placeholders-groups", `{"groups":{":attribute":[{}]}}`,
			"groups.:attribute.0.national_number", "The groups.:attribute.0.national_number field is required."},
		{"a missing field under :position without a numeric segment", "/placeholders-batch", `{"payments":{":position":{}}}`,
			"payments.:position.national_number", "The payments.:position.national number field is required."},
	} {
		res := client.PostBody("/api"+c.route, "application/json", []byte(c.body))
		assertRejected(t, res, 422, c.name, c.path, c.message)
	}

	// A label you set goes in with :index and :position replaced in it, under
	// a key that is a number, and a :attribute written in it as it is. The
	// label then fills :attribute, :Attribute and :ATTRIBUTE; with a key that
	// is a word the placeholders stay, and are cased with the label.
	for _, c := range []struct{ name, key, first, other string }{
		{"a label with the positions, under a key that is a number", "007",
			"Item 007, 8, Row 007/8 :attribute, ROW 007/8 :ATTRIBUTE, row 007/8 :attribute.", "The row 007/8 :attribute field must match payments.007.other."},
		{"a label with the positions, under a key that is a word", "guest",
			"Item :index, :position, Row :index/:position :attribute, ROW :INDEX/:POSITION :ATTRIBUTE, row :index/:position :attribute.", "The row :index/:position :attribute field must match payments.guest.other."},
	} {
		res := client.PostBody("/api/position-label-batch", "application/json", []byte(`{"payments":{"`+c.key+`":{"national_number":"bad"}}}`))
		assertRejection(t, res, 422, c.name, rejection{
			Message: c.first + " (and 1 more error)",
			Errors:  map[string][]string{"payments." + c.key + ".national_number": {c.first, c.other}},
		})
	}
	// So a message with :attribute alone carries the key when the label holds
	// the positions.
	assertRejected(t, client.PostBody("/api/fixed-position-label-batch", "application/json", []byte(`{"payments":{"007":{"national_number":"bad"}}}`)), 422,
		"a label with the positions and a message without them, under a key that is a number",
		"payments.007.national_number", "Check the fixed 007 at 8.")
	assertRejected(t, client.PostBody("/api/fixed-position-label-batch", "application/json", []byte(`{"payments":{"guest":{"national_number":"bad"}}}`)), 422,
		"the same label under a key that is a word", "payments.guest.national_number", "Check the fixed :index at :position.")

	// A :attribute written in a label goes in as it is.
	ctx := context.Background()
	form := anyForm{NationalNumber: "invalid"}
	errs, err := validation.Validate(ctx, &form, rule.Field(&form.NationalNumber, rrnrule.Any().Message("Check the :attribute.")).Label("literal :attribute"))
	if err != nil {
		t.Fatal("Validate itself failed, before it judged the field")
	}
	if !oneFieldError(errs, "national_number", "Check the literal :attribute.") {
		t.Error("a label with :attribute written in it did not keep it as it is")
	}

	// A label covers :attribute of its own field only: the position
	// placeholders still carry the key, and so does the other field in a rule
	// of the framework's, by the label made from its path when it has none,
	// or by the label set on it. The message at the top is the field's first
	// message, with a count of the others.
	for _, c := range []struct{ name, route, first, label, other string }{
		{"a fixed label, the other field without one", "/labeled-placeholders-batch",
			"Item 007, 8, FIXED LABEL, fixed label.", "fixed label", "payments.007.other"},
		{"a fixed label, the other field with one", "/other-labeled-batch",
			"At 007, 8, local label.", "local label", "the other field"},
	} {
		res := client.PostBody("/api"+c.route, "application/json", []byte(`{"payments":{"007":{"national_number":"bad"}}}`))
		assertRejection(t, res, 422, c.name, rejection{
			Message: c.first + " (and 1 more error)",
			Errors:  map[string][]string{"payments.007.national_number": {c.first, "The " + c.label + " field must match " + c.other + "."}},
		})
	}
}

// TestAFailedBrowserFormFlashesTheErrors: DontFlash keeps a field's value out
// of the old input, and only a field whose path it lists. The map above it
// stays, with its key. The errors are flashed whatever it lists, each under
// its field's path. So a submitted map key reaches the session in the old
// input and in the errors, and a message that names the field reaches it
// with them: the guide says to keep numbers out of map keys, and to write
// fixed messages. The old input is compared whole, and the failures name
// the case only: old input is what was submitted.
func TestAFailedBrowserFormFlashesTheErrors(t *testing.T) {
	const (
		leaf     = "payments." + digits + ".national_number"
		named    = "Check the payments." + digits + ".national_number."
		underAny = "payments.*.national_number"
	)
	form := url.Values{
		"payments[" + digits + "][national_number]": {"bad"},
		"payments[" + digits + "][label]":           {"ok"},
		"name":                                      {"Jane"},
		"password":                                  {"not-a-number"},
		"password_confirmation":                     {"not-a-number"},
		"current_password":                          {"not-a-number"},
		"account_password":                          {"not-a-number"},
	}
	post := func(route string, dontFlash ...string) *webtest.Response {
		return newTestAppFlashing(t, dontFlash...).From("/register").Post(route, form)
	}

	// The application lists the field of its own form only: the value under
	// the map is flashed too, with the map and its key. The errors are
	// flashed beside it.
	const own = "the top-level field listed only"
	s := flashed(t, post("/message-batch", "national_number"))
	assertOldInputIs(t, s, own, object{
		"name": "Jane", "account_password": "not-a-number",
		"payments": object{digits: object{"national_number": "bad", "label": "ok"}},
	})
	assertFlashedErrors(t, s, own, "", leaf, named)

	// With the leaf's path under any key listed, the value stays out of the
	// old input. The map stays, with the key in it, and the sibling under the
	// key. The errors do not stay out of the session.
	s = flashed(t, post("/message-batch", "national_number", underAny))
	const anyKey = "the leaf under any key"
	assertOldInputIs(t, s, anyKey, object{
		"name": "Jane", "account_password": "not-a-number",
		"payments": object{digits: object{"label": "ok"}},
	})
	assertFlashedErrors(t, s, anyKey, "", leaf, named)

	// With the whole map listed, nothing of it is flashed. The errors still
	// are, with the default message.
	s = flashed(t, post("/batch", "national_number", "payments"))
	const whole = "the whole map listed"
	assertOldInputIs(t, s, whole, object{"name": "Jane", "account_password": "not-a-number"})
	assertFlashedErrors(t, s, whole, "", leaf, anyMessage)

	// The framework keeps three field names out of the old input itself,
	// password, password_confirmation and current_password, at any depth, and
	// the top-level _form. The value of a top-level _form names the bag the
	// errors are flashed in, when the handler names none.
	form.Set("_form", "batch")
	s = flashed(t, post("/batch", "national_number"))
	const framework = "the framework's own exclusions"
	assertOldInputIs(t, s, framework, object{
		"name": "Jane", "account_password": "not-a-number",
		"payments": object{digits: object{"national_number": "bad", "label": "ok"}},
	})
	assertFlashedErrors(t, s, framework, "batch", leaf, anyMessage)

	// Under a map key it is the same: the three names are left out there too,
	// and _form is not, and it names no bag there.
	deep := url.Values{
		"payments[" + digits + "][national_number]":       {"bad"},
		"payments[" + digits + "][password]":              {"not-a-number"},
		"payments[" + digits + "][password_confirmation]": {"not-a-number"},
		"payments[" + digits + "][current_password]":      {"not-a-number"},
		"payments[" + digits + "][account_password]":      {"not-a-number"},
		"payments[" + digits + "][_form]":                 {"deep-bag"},
	}
	s = flashed(t, newTestAppFlashing(t, "national_number", underAny).From("/register").Post("/message-batch", deep))
	const nested = "the framework's exclusions under a map key"
	assertOldInputIs(t, s, nested, object{
		"payments": object{digits: object{"_form": "deep-bag", "account_password": "not-a-number"}},
	})
	assertFlashedErrors(t, s, nested, "", leaf, named)

	// A bag the validation that fails names with ValidateIn is used whatever
	// _form says, so the name a visitor submits reaches no bag, nor the old
	// input.
	form.Set("_form", "submitted-bag")
	s = flashed(t, post("/register-in", "national_number"))
	const chosen = "a bag the failing validation names"
	assertFlashedErrors(t, s, chosen, "fixed-bag", "national_number", "The national number field is required.")
	wantForm := object{
		"name": "Jane", "account_password": "not-a-number",
		"payments": object{digits: object{"national_number": "bad", "label": "ok"}},
	}
	assertOldInputIs(t, s, chosen, wantForm)

	// Each validation of the body sets the bag anew. A validation that names
	// none, after one that named one, hands the errors to _form's choice.
	s = flashed(t, post("/register-then", "national_number"))
	const anew = "a bag named on an earlier validation only"
	assertFlashedErrors(t, s, anew, "submitted-bag", "national_number", "The national number field is required.")
	assertOldInputIs(t, s, anew, wantForm)

	// _form names a bag only when it is a string at the top: empty, or a
	// list, it leaves the errors in the default bag. "default" is written
	// out: it is the name the guide documents, not one taken from the
	// framework.
	for _, c := range []struct{ name, key, value string }{
		{"an empty _form", "_form", ""},
		{"a _form that is not a string", "_form[0]", "list-bag"},
	} {
		plain := url.Values{"name": {"Jane"}, "national_number": {"nope"}}
		plain.Set(c.key, c.value)
		s = flashed(t, newTestAppFlashing(t, "national_number").From("/register").Post("/register", plain))
		assertFlashedErrors(t, s, c.name, "default", "national_number", digitsMessage)
		assertOldInputIs(t, s, c.name, object{"name": "Jane"})
	}

	// A failure that named no bag and found no _form takes the bag that is
	// current when the response is written: the default bag when the handler
	// returns it at once, as the handler in the walkthrough does, and the bag
	// of a later validation when the handler keeps it that long. A failure
	// that found a _form keeps the bag it named, whatever runs before it is
	// returned.
	for _, c := range []struct{ name, path, formBag, wantBag string }{
		{"a failure returned at once", "/register", "", "default"},
		{"a failure returned after another body validation", "/register-saved", "", "after"},
		{"a failure with _form returned after another body validation", "/register-saved", "original", "original"},
		{"a failure returned after QueryInto", "/register-saved-query?name=filter", "", "default"},
		{"a failure with _form returned after QueryInto", "/register-saved-query?name=filter", "original", "original"},
		{"a failure returned after a named body validation and QueryInto", "/register-saved-body-query?name=filter", "", "after"},
	} {
		body := url.Values{"name": {"Jane"}}
		if c.formBag != "" {
			body.Set("_form", c.formBag)
		}
		s = flashed(t, newTestAppFlashing(t, "national_number").From("/register").Post(c.path, body))
		assertFlashedErrors(t, s, c.name, c.wantBag, "national_number", "The national number field is required.")
		assertOldInputIs(t, s, c.name, object{"name": "Jane"})
	}

	// The same exclusions inside a list: the three names are left out of
	// every map of it, and nothing else is.
	inList := url.Values{
		"payments[" + digits + "][national_number]": {"bad"},
		"items[0][password]":                        {"not-a-number"},
		"items[0][password_confirmation]":           {"not-a-number"},
		"items[0][current_password]":                {"not-a-number"},
		"items[0][account_password]":                {"not-a-number"},
		"items[0][_form]":                           {"list-bag"},
		"items[1][password]":                        {"not-a-number"},
		"items[1][label]":                           {"ok"},
	}
	s = flashed(t, newTestAppFlashing(t, "national_number", underAny).From("/register").Post("/message-batch", inList))
	const inAList = "the framework's exclusions inside a list"
	assertOldInputIs(t, s, inAList, object{
		"payments": object{digits: object{}},
		"items": []any{
			object{"_form": "list-bag", "account_password": "not-a-number"},
			object{"label": "ok"},
		},
	})
	assertFlashedErrors(t, s, inAList, "", leaf, named)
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
