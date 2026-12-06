package rrnrule_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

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

func ExampleDigits() {
	form := RegistrationForm{Name: "Jane", NationalNumber: "REDACTED-RRN"}
	errs, _ := validation.Validate(context.Background(), &form)
	fmt.Println("valid:", len(errs) == 0)

	form = RegistrationForm{Name: "Jane", NationalNumber: "REDACTED-RRN"}
	errs, _ = validation.Validate(context.Background(), &form)
	fmt.Println(errs.Messages("national_number")[0])
	// Output:
	// valid: false
	// The national number field must be an 11-digit Belgian national register number.
}

// ExampleRoute checks a number submitted to a handler, and keeps the number out
// of the session when a browser form fails.
func ExampleRoute() {
	app, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		// A number is personal data: don't flash it back into the form.
		Errors: web.Errors{DontFlash: []string{"national_number"}},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Post("/registrations", func(r *web.Request) *web.Response {
				var form struct {
					NationalNumber string `json:"national_number"`
				}
				if err := r.ValidateInto(&form,
					rule.Field(&form.NationalNumber, rule.Required, rrnrule.Digits())); err != nil {
					return web.Fail(err)
				}
				// The rule has passed, so ParseDigits cannot fail here.
				n, _ := rrn.ParseDigits(form.NationalNumber)
				year, _ := n.BirthYear()
				return web.Text(fmt.Sprint(year))
			})
		}},
	})
	if err != nil {
		panic(err)
	}
	defer app.Close()

	// The 422 response is read by field: the order of the two keys is not fixed.
	type failure struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	for _, body := range []string{`{"national_number":"REDACTED-RRN"}`, `{"national_number":"REDACTED-RRN"}`} {
		request := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		if response.Code == http.StatusOK {
			fmt.Println(response.Code, response.Body.String())
			continue
		}
		var rejected failure
		if err := json.Unmarshal(response.Body.Bytes(), &rejected); err != nil {
			panic(err)
		}
		fmt.Println(response.Code, rejected.Message, rejected.Errors["national_number"])
	}
	// Output:
	// 200 1983
	// 422 The national number field must be an 11-digit Belgian national register number. [The national number field must be an 11-digit Belgian national register number.]
}
