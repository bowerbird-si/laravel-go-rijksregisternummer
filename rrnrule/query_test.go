package rrnrule_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
	"github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule"
)

// The filters below are bound with QueryInto, whose pre-populated fields are
// the defaults for parameters that are missing, blank or rejected.

// typedFilter has a typed number the application set beforehand.
type typedFilter struct {
	NationalNumber rrn.Number `json:"national_number"`
	Page           int        `json:"page"`
}

func (f *typedFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

// stringFilter holds the number as text.
type stringFilter struct {
	NationalNumber *string `json:"national_number"`
	Page           int     `json:"page"`
}

func (f *stringFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

// sometimesTypedFilter is a typed number that the query may omit.
type sometimesTypedFilter struct {
	NationalNumber validation.Sometimes[rrn.Number] `json:"national_number"`
	Page           int                              `json:"page"`
}

func (f *sometimesTypedFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rule.Required, rrnrule.Any()))
}

func typedFilterResponse(r *web.Request) *web.Response {
	form := typedFilter{NationalNumber: rrn.MustParse(digits), Page: 1}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	return web.Text(fmt.Sprintf("%s %d", form.NationalNumber.Digits(), form.Page))
}

// stringFilterResponse binds a filter whose number starts at start, which may
// be nil.
func stringFilterResponse(r *web.Request, start *string) *web.Response {
	form := stringFilter{NationalNumber: start, Page: 1}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	number := "<nil>"
	if form.NationalNumber != nil {
		number = *form.NationalNumber
	}
	return web.Text(fmt.Sprintf("%s %d", number, form.Page))
}

func sometimesTypedFilterResponse(r *web.Request) *web.Response {
	form := sometimesTypedFilter{
		NationalNumber: validation.Sometimes[rrn.Number]{Value: rrn.MustParse(digits)},
		Page:           1,
	}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	return web.Text(fmt.Sprintf("present=%v %s %d", form.NationalNumber.Present, form.NationalNumber.Value.Digits(), form.Page))
}

// TestQueryInto: QueryInto drops the query parameter of a field whose value
// fails and validates again, so a rejected optional value falls back to its
// default.
//
// Any cannot see which field the request's input belongs to: it accepts a
// typed field only when the request carries no input at all. So with a typed
// field, Any fails the default as soon as the query has one parameter, Laravel
// then drops every parameter, and the handler sees the starting values with a
// 200. A field that holds text, and an omitted Sometimes field, keep the other
// parameters. The rules check a default that is not blank.
func TestQueryInto(t *testing.T) {
	client := newTestApp(t)
	get := func(path, query string) (int, string) {
		t.Helper()
		res := client.Get("/api" + path + query)
		return res.Status, res.Body
	}

	// A typed field: the starting values come back, whatever the query holds.
	// The submitted page and the submitted number are both lost.
	for _, query := range []string{
		"", "?page=2", "?national_number=not-a-number&page=3", "?national_number=" + digits + "&page=4",
		"?national_number=&page=5",
	} {
		if status, body := get("/typed-filter", query); status != 200 || body != digits+" 1" {
			t.Errorf("typed filter %q: got %d %q, want 200 with the starting values", query, status, body)
		}
	}

	// A field that holds text: a rejected number falls back to no number, and
	// the other parameters stay.
	for query, want := range map[string]string{
		"":                                      "<nil> 1",
		"?page=2":                               "<nil> 2",
		"?national_number=not-a-number&page=3":  "<nil> 3",
		"?national_number=" + human + "&page=4": human + " 4",
		"?national_number=&page=5":              "<nil> 5",
		"?national_number=" + digits:            digits + " 1",
	} {
		if status, body := get("/string-filter", query); status != 200 || body != want {
			t.Errorf("string filter %q: got %d %q, want 200 %q", query, status, body, want)
		}
	}

	// A default that is not blank is checked by the rule.
	for _, query := range []string{"", "?page=2"} {
		if status, body := get("/default-string-filter", query); status != 400 || !strings.Contains(body, anyMessage) {
			t.Errorf("a default that is not a number, query %q: got %d %q, want 400 with Any's message", query, status, body)
		}
	}
	if status, body := get("/default-string-filter", "?national_number="+digits+"&page=4"); status != 200 || body != digits+" 4" {
		t.Errorf("a submitted number replaces a bad default: got %d %q, want 200 %q", status, body, digits+" 4")
	}

	// A Sometimes field the query omits skips every rule, typed or not: the
	// other parameters stay. A submitted typed number is rejected and falls
	// back to the default.
	for query, want := range map[string]string{
		"":                                       "present=false " + digits + " 1",
		"?page=2":                                "present=false " + digits + " 2",
		"?national_number=" + digits + "&page=4": "present=false " + digits + " 4",
	} {
		if status, body := get("/sometimes-typed-filter", query); status != 200 || body != want {
			t.Errorf("Sometimes filter %q: got %d %q, want 200 %q", query, status, body, want)
		}
	}
}

// requiredTypedFilter is typedFilter with a required parameter.
type requiredTypedFilter struct {
	NationalNumber rrn.Number `json:"national_number"`
	Page           int        `json:"page"`
}

func (f *requiredTypedFilter) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NationalNumber, rrnrule.Any()),
		rule.Field(&f.Page, rule.Required),
	)
}

// outerTypedFilter and outerStringFilter nest a filter under the key "filter".
type outerTypedFilter struct {
	Filter typedFilter `json:"filter"`
	Page   int         `json:"page"`
}

type outerStringFilter struct {
	Filter stringFilter `json:"filter"`
	Page   int          `json:"page"`
}

// The present filters start at a Sometimes field that says Present.
type presentTypedFilter struct {
	NationalNumber validation.Sometimes[rrn.Number] `json:"national_number"`
	Page           int                              `json:"page"`
}

type presentStringFilter struct {
	NationalNumber validation.Sometimes[string] `json:"national_number"`
	Page           int                          `json:"page"`
}

func (f *presentTypedFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

func (f *presentStringFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

func outerTypedFilterResponse(r *web.Request) *web.Response {
	form := outerTypedFilter{}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	number := "<zero>"
	if !form.Filter.NationalNumber.IsZero() {
		number = form.Filter.NationalNumber.Digits()
	}
	return web.Text(fmt.Sprintf("%s %d | %d", number, form.Filter.Page, form.Page))
}

func outerStringFilterResponse(r *web.Request) *web.Response {
	form := outerStringFilter{}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	number := "<nil>"
	if form.Filter.NationalNumber != nil {
		number = *form.Filter.NationalNumber
	}
	return web.Text(fmt.Sprintf("%s %d | %d", number, form.Filter.Page, form.Page))
}

func presentTypedFilterResponse(r *web.Request) *web.Response {
	form := presentTypedFilter{
		NationalNumber: validation.Sometimes[rrn.Number]{Present: true, Value: rrn.MustParse(digits)},
		Page:           1,
	}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	return web.Text(fmt.Sprintf("present=%v %s %d", form.NationalNumber.Present, form.NationalNumber.Value.Digits(), form.Page))
}

func presentStringFilterResponse(r *web.Request) *web.Response {
	form := presentStringFilter{
		NationalNumber: validation.Sometimes[string]{Present: true, Value: "not-a-number"},
		Page:           1,
	}
	if err := r.QueryInto(&form); err != nil {
		return web.Fail(err)
	}
	return web.Text(fmt.Sprintf("present=%v %q %d", form.NationalNumber.Present, form.NationalNumber.Value, form.Page))
}

// TestQueryIntoWithARequiredParameter: the 200 of TestQueryInto is what
// happens to that filter, not a promise. Laravel cannot drop a parameter that
// is required, so the request fails with Any's message instead.
func TestQueryIntoWithARequiredParameter(t *testing.T) {
	client := newTestApp(t)
	for _, query := range []string{"?page=2", "?national_number=" + digits + "&page=4"} {
		res := client.Get("/api/required-typed-filter" + query)
		if res.Status != 400 || !strings.Contains(res.Body, anyMessage) {
			t.Errorf("typed filter with a required page, query %q: got %d %q, want 400 with Any's message", query, res.Status, res.Body)
		}
	}
}

// TestQueryIntoInANestedStruct: Laravel drops a failing top-level key. When
// the failing field is inside a nested struct, the whole struct's parameters
// go with it, and the other top-level parameters stay.
func TestQueryIntoInANestedStruct(t *testing.T) {
	client := newTestApp(t)

	// A typed number: the struct's valid page is lost with it.
	res := client.Get("/api/nested-typed-filter?filter[national_number]=" + digits + "&filter[page]=3&page=7")
	if res.Status != 200 || res.Body != "<zero> 0 | 7" {
		t.Errorf("nested typed filter: got %d %q, want 200 %q", res.Status, res.Body, "<zero> 0 | 7")
	}

	// A number that holds text: a rejected number still drops the struct's
	// other parameters.
	for query, want := range map[string]string{
		"?filter[national_number]=not-a-number&filter[page]=3&page=7":  "<nil> 0 | 7",
		"?filter[national_number]=" + human + "&filter[page]=3&page=7": human + " 3 | 7",
	} {
		if res := client.Get("/api/nested-string-filter" + query); res.Status != 200 || res.Body != want {
			t.Errorf("nested string filter, query %q: got %d %q, want 200 %q", query, res.Status, res.Body, want)
		}
	}
}

// TestQueryIntoWithAPresentSometimes: a Sometimes field that starts at
// Present: true is checked like a submitted value. Only one that starts
// without Present skips every rule.
func TestQueryIntoWithAPresentSometimes(t *testing.T) {
	client := newTestApp(t)
	for _, query := range []string{"", "?page=2"} {
		res := client.Get("/api/present-string-filter" + query)
		if res.Status != 400 || !strings.Contains(res.Body, anyMessage) {
			t.Errorf("a present default that is not a number, query %q: got %d %q, want 400 with Any's message", query, res.Status, res.Body)
		}
	}
	for _, tc := range []struct{ query, want string }{
		{"", "present=true " + digits + " 1"},
		// The rule runs on the present typed default, fails it, and Laravel
		// drops the page.
		{"?page=2", "present=true " + digits + " 1"},
	} {
		if res := client.Get("/api/present-typed-filter" + tc.query); res.Status != 200 || res.Body != tc.want {
			t.Errorf("a present typed default, query %q: got %d %q, want 200 %q", tc.query, res.Status, res.Body, tc.want)
		}
	}
}
