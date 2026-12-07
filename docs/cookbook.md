# Cookbook

Three recipes for jobs an application ships with this package: a registration form that keeps the number out of the session, a filter that does not list everybody by accident, and a number read from the database and logged without it.

Every number on this page is made up and cannot be anybody's today. The code of the recipes is in
the package's tests, which compile and run it.

## Validate a registration form and keep the number out of the session

**Goal.** A browser form asks for a name and a national register number. The number is checked
before the handler stores anything, and when the form fails it is not written into the session.

**Setup.** Import the rule package next to the framework's packages. `RegistrationForm` and its
rules are the ones of [Validation in Laravel for Go](validation.md).

**Code.** The handler, the routes and the application's options:

```go
func registrationHandler(r *web.Request) *web.Response {
	form, err := r.Validate[RegistrationForm]()
	if err != nil {
		return web.Fail(err)
	}
	n, _ := rrn.ParseDigits(form.NationalNumber)
	year, _ := n.BirthYear()
	return web.Text(fmt.Sprintf("registered %s, born in %d", form.Name, year))
}

func registrationRoutes() laravel.Routes {
	return laravel.Routes{
		Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/register", func(*web.Request) *web.Response { return web.Text("form") })
			route.Post("/register", registrationHandler)
		},
	}
}

func registrationOptions() laravel.Options {
	return laravel.Options{
		Errors: web.Errors{DontFlash: []string{"national_number"}},
		Routes: registrationRoutes(),
	}
}
```

**How it works.** `Validate` returns an error when a rule fails, and `web.Fail` turns it into a
redirect back to the form with the errors in the session. So when the next line runs, the field was
sent and passed `rrnrule.Digits()`: it is exactly 11 digits that make a valid number, and
`ParseDigits` cannot fail.

**Pitfalls.**

- Without `rule.Required`, a form without the number passes: the rules are not implicit.
- Without `DontFlash`, the framework writes every submitted field into the session to show the form
  again. The number is personal data; the person types it again.
- A JSON client must send the number as a string. A JSON number fails in the binder with "The
  national number field must be a string.", and a number that starts with a zero is not valid JSON.

## Filter a list by number, and never list everybody by accident

**Goal.** An API lists people born in a year, filtered by a national register number the client
sends as a query parameter. A filter that is missing or wrong must not turn into a list of
everybody.

**Setup.** None beyond the rule package. Bind the number as a `*string`: a filter bound with
`QueryInto` and a field typed `rrn.Number` loses its parameters, as
[the guide](validation.md#field-types) shows.

**Code.** The filter, its rule and the handler:

```go
type PeopleFilter struct {
	NationalNumber *string `json:"national_number"`
	Page           int     `json:"page"`
}

func (f *PeopleFilter) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}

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
	year, knownYear := n.BirthYear()
	if !knownYear {
		// A number can be valid and have an unknown birth year: that would
		// make an unfiltered query.
		return web.Text("give a number with a known birth year")
	}
	return web.Text(fmt.Sprintf("people born in %d, page %d", year, filter.Page))
}
```

**How it works.** `QueryInto` fills `filter` from the query string. When a submitted value fails
its rule, the framework drops that query parameter and validates again with the default, which is
`nil` here: the request still gets a 200, and `NationalNumber` is `nil`. So the handler checks for
`nil` before it queries. With `?national_number=93091700377&page=3` it answers
`people born in 2093, page 3`; with a wrong number, or none, it answers `give national_number`.

**Pitfalls.**

- The number is in the URL, so it is in the browser's history and in the access log. A query filter
  is for numbers that are not sensitive to show; otherwise send the number in a request body.
- The other parameters stay: `Page` keeps a submitted `3` when the number is rejected. Check every
  parameter the lookup depends on.
- A field inside a nested struct is different: when it fails, the framework drops the whole struct's
  parameters.

## Read a number from the database and log without it

**Goal.** A number stored in a `CHAR(11)` column is read into a `rrn.Number`, and the application
logs what it did without writing the number into the log.

**Setup.** A `database/sql` connection. `rrn.Number` implements `sql.Scanner` on its pointer and
`driver.Valuer`, so no conversion is needed.

**Code.**

```go
func loadPersonNumber(ctx context.Context, db *sql.DB, id int64, logger *slog.Logger) (rrn.Number, error) {
	var n rrn.Number
	if err := db.QueryRowContext(ctx, `SELECT national_number FROM people WHERE id = ?`, id).Scan(&n); err != nil {
		return rrn.Number{}, err
	}
	logger.InfoContext(ctx, "loaded a person", "number", n)
	return n, nil
}
```

**How it works.** `Scan` reads the column as `Parse` does, and gives `rrn.ErrInvalidLength` for an
empty one, so an empty column never turns into `NULL` by a read and a write. The log line shows
`number=xx.xx.xx-xxx.xx`, with `slog`'s text handler and with its JSON handler, because the `Number`
is the attribute's value.

**Pitfalls.**

- Log a struct that holds a `Number` by its fields. `slog`'s JSON handler marshals a struct, and
  `MarshalText` writes the number.
- A `NULL` column scans as the zero value. `IsZero` tells it from a number.
- Keep the column as text: an integer column cannot hold a number that starts with a zero, and
  `Scan` reads only a string or bytes.

This function is compiled in the package's tests and not run there: it needs a database. Its two
calls are checked by `TestSQL` and `TestSlogNeverLogsANumber`. See
[Security and privacy](security.md) for the rest of the boundaries.
