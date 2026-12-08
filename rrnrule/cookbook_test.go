package rrnrule_test

import (
	"fmt"
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
	"github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule"
)

// The code of the first two recipes of the cookbook (docs/cookbook.md) is
// this file. The tests below run it.

// registrationHandler is the first recipe's handler. The field is required
// and has a rule, so ParseDigits cannot fail once Validate returns.
func registrationHandler(r *web.Request) *web.Response {
	form, err := r.Validate[RegistrationForm]()
	if err != nil {
		return web.Fail(err)
	}
	n, _ := rrn.ParseDigits(form.NationalNumber)
	year, _ := n.BirthYear()
	return web.Text(fmt.Sprintf("registered %s, born in %d", form.Name, year))
}

// registrationRoutes returns the first recipe's routes.
func registrationRoutes() laravel.Routes {
	return laravel.Routes{
		Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/register", func(*web.Request) *web.Response { return web.Text("form") })
			route.Post("/register", registrationHandler)
		},
	}
}

// registrationOptions returns the first recipe's options. The number stays
// out of the session.
func registrationOptions() laravel.Options {
	return laravel.Options{
		Errors: web.Errors{DontFlash: []string{"national_number"}},
		Routes: registrationRoutes(),
	}
}

// PeopleFilter is the second recipe's filter: the number is optional, and
// the page has a default.
type PeopleFilter struct {
	NationalNumber *string `json:"national_number"`
	Page           int     `json:"page"`
}

func (f *PeopleFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

// peopleHandler lists with the filter, and refuses to list without it.
func peopleHandler(r *web.Request) *web.Response {
	filter := PeopleFilter{Page: 1}
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	// A missing or rejected number leaves the filter nil: don't list everybody.
	if filter.NationalNumber == nil {
		return web.Text("give national_number")
	}
	n, _ := rrn.Parse(*filter.NationalNumber)
	year, _ := n.BirthYear()
	return web.Text(fmt.Sprintf("people born in %d, page %d", year, filter.Page))
}

// peopleOptions returns the second recipe's options.
func peopleOptions() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Get("/people", peopleHandler)
		}},
	}
}

func TestCookbookRegistration(t *testing.T) {
	client := laraveltest.New(t, registrationOptions())
	year, _ := rrn.MustParse(digits).BirthYear()

	// A browser form: the number is validated, used, and not flashed back.
	assertAcceptedForm(t, client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {digits}}), year)
	res := client.From("/register").Post("/register", url.Values{"name": {"Jane"}, "national_number": {"not-a-number"}})
	assertRedirectsTo(t, res, "/register", "the cookbook's failed form")
	s := flashed(t, res)
	assertFlashedErrors(t, s, "the cookbook's failed form", "", "national_number", digitsMessage)
	assertOldInput(t, s, "the cookbook's failed form", "name", "Jane")
	assertOldInput(t, s, "the cookbook's failed form", "national_number", nil)
}

func TestCookbookFilter(t *testing.T) {
	client := laraveltest.New(t, peopleOptions())
	year, _ := rrn.MustParse(digits).BirthYear()

	// Without a number, or with one that is rejected, the handler does not
	// list everybody. A failure names the case only: the framework's own
	// assertions print the response, and a query holds what was submitted.
	for _, c := range []struct{ name, query string }{
		{"no number", "/api/people"},
		{"a rejected number", "/api/people?national_number=not-a-number&page=3"},
		{"an empty number", "/api/people?national_number=&page=3"},
	} {
		assertBodyIs(t, client.Get(c.query), 200, "the cookbook's filter, "+c.name, "give national_number")
	}
	// With a number, the other parameters stay.
	assertBodyIs(t, client.Get("/api/people?national_number="+digits+"&page=3"), 200, "the cookbook's filter with a number", fmt.Sprintf("people born in %d, page 3", year))
}

// assertAcceptedForm fails the test unless the cookbook's form was accepted
// and the page is the one the recipe writes: the name and the year of birth,
// and nothing else. The failure names the case only.
func assertAcceptedForm(t *testing.T, res *webtest.Response, year int) {
	t.Helper()
	if res.Status != 200 || res.Body != fmt.Sprintf("registered Jane, born in %d", year) {
		t.Error("the cookbook's form was not accepted with the page the guide describes")
	}
}
