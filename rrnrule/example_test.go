package rrnrule_test

import (
	"context"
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

// rejected reports whether validating the form returned no error and one
// field error, for the number, with the rule's default message. The example
// shows a line only then: Go prints what an example got when it differs
// from its output, and a message can hold what was submitted.
func rejected(err error, errs validation.Errors) bool {
	const message = "This field must be an 11-digit national register number."
	return err == nil && oneFieldError(errs, "national_number", message)
}

func ExampleDigits() {
	form := RegistrationForm{Name: "Jane", NationalNumber: "93.09.17-003.77"}
	errs, err := validation.Validate(context.Background(), &form)
	if !rejected(err, errs) {
		fmt.Println("(not the line the example shows)")
		return
	}
	fmt.Println("valid: false")

	form = RegistrationForm{Name: "Jane", NationalNumber: "93091700378"}
	errs, err = validation.Validate(context.Background(), &form)
	if !rejected(err, errs) {
		fmt.Println("(not the line the example shows)")
		return
	}
	fmt.Println("This field must be an 11-digit national register number.")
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

	// A line reaches the output only when the response is the one the example
	// shows: a 200 with the year, or a 422 whose JSON is the message and the
	// field's one message, with no other decoded member and none named twice.
	const message = "This field must be an 11-digit national register number."
	for _, body := range []string{`{"national_number":"93091700377"}`, `{"national_number":"93091700378"}`} {
		request := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		line := "(not the line the example shows)"
		if response.Code == http.StatusOK && response.Body.String() == "2093" {
			line = "200 2093"
		}
		if response.Code == http.StatusUnprocessableEntity &&
			isRejection(response.Body.Bytes(), rejection{Message: message, Errors: map[string][]string{"national_number": {message}}}) {
			line = "422 " + message
		}
		fmt.Println(line)
	}
	// Output:
	// 200 2093
	// 422 This field must be an 11-digit national register number.
}
