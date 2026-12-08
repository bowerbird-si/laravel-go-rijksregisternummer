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

// shown returns got when it is the line the example shows, and a fixed line
// otherwise. Go prints what an example got when it differs from its output,
// and a message can hold what was submitted.
func shown(got, want string) string {
	if got != want {
		return "(not the line the example shows)"
	}
	return got
}

func ExampleDigits() {
	form := RegistrationForm{Name: "Jane", NationalNumber: "93.09.17-003.77"}
	errs, _ := validation.Validate(context.Background(), &form)
	fmt.Println("valid:", len(errs) == 0)

	form = RegistrationForm{Name: "Jane", NationalNumber: "93091700378"}
	errs, _ = validation.Validate(context.Background(), &form)
	line := "no message for the field"
	if messages := errs.Messages("national_number"); len(messages) == 1 {
		line = messages[0]
	}
	fmt.Println(shown(line, "This field must be an 11-digit national register number."))
	// Output:
	// valid: false
	// This field must be an 11-digit national register number.
}

// ExampleRoute shows the option that keeps a number out of the session when a
// browser form fails, and checks a number sent to an API route. The browser
// form itself is exercised by TestCookbookRegistration and
// TestAFailedBrowserFormFlashesTheErrors.
func ExampleRoute() {
	app, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		// A number is personal data: keep it out of the old input of a browser form.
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
		panic("the application was not created")
	}
	defer app.Close()

	// A 422 response is read by field: the order of its keys is not fixed.
	type failure struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	for _, c := range []struct{ body, want string }{
		{`{"national_number":"93091700377"}`, "200 2093"},
		{`{"national_number":"93091700378"}`, "422 1 This field must be an 11-digit national register number. | This field must be an 11-digit national register number."},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(c.body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		// The line reaches the output only when it is the one the example
		// shows. The count of the field's messages is part of the line: two
		// messages can read as one.
		line := fmt.Sprint(response.Code, " ")
		if response.Code == http.StatusOK {
			line += response.Body.String()
		} else {
			var rejected failure
			if err := json.Unmarshal(response.Body.Bytes(), &rejected); err != nil {
				panic("the response is not JSON")
			}
			field := rejected.Errors["national_number"]
			line += fmt.Sprint(len(field), " ", rejected.Message)
			for _, message := range field {
				line += " | " + message
			}
		}
		fmt.Println(shown(line, c.want))
	}
	// Output:
	// 200 2093
	// 422 1 This field must be an 11-digit national register number. | This field must be an 11-digit national register number.
}
