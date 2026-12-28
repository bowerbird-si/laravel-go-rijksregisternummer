# Validation in Laravel for Go

The rrnrule package checks a submitted Belgian national register number with a Laravel for Go validation rule.

```go
import (
	"github.com/bowerbird-si/laravel-go-rijksregisternummer/rrnrule"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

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
```

Every number on this page is made up and cannot be anybody's today.

## A number is personal data

When a browser form fails validation, Laravel flashes the submitted fields to the session, so the form
can show them again. Leave the number out with `DontFlash` in the application's options. It takes the
field's path: `national_number` is the field of the form above, and `payments.*.national_number` is the
field under each key of a map:

```go
app, err := laravel.New(laravel.Options{
	// A number is personal data: don't flash it back into the form.
	Errors: web.Errors{DontFlash: []string{"national_number"}},
	// …
})
```

The name field of that form is still flashed, and every other field. The framework leaves out, itself,
the fields named `password`, `password_confirmation` and `current_password`, at any depth, and the
top-level `_form`; a field with another name is flashed like any other. The errors of a failed validation
are flashed in the bag that validation names, as `ValidateIn` does. A validation that names no bag, as
`Validate` does, takes the bag a top-level `_form` names, and a visitor chooses that value. With `_form`
missing, empty or not a string, the failure takes the bag that is current when the response is written:
the default bag, which is named `default`, when the handler returns the failure at once, as the
handler in the walkthrough below does. The body methods `Validate`, `ValidateInto`, `ValidateIn`
and `ValidateIntoBag` each select a bag. `QueryInto` leaves the bag unchanged. Name the bag on the
validation that can fail and return the failure before another body validation runs. `DontFlash` keeps a field's value out of the old input the session holds, and
nothing more:

- The errors are flashed too, each under its field's path. So a number used as a key of a map, as in
  a batch form, is in the session in that path, and comes back in the 422 of a form, or in the 400 of
  a filter bound with `QueryInto`, as the key of an entry under `errors`.
- A field listed under a map, as `payments.*.national_number` is, keeps its value out and leaves the
  map around it in the old input, the key with it. To keep the key out too, list the map: `payments`.

The rules' default messages are fixed text: they name no field and no value, because a field inside a
map is named by a key that was submitted. A message you write can name it: `:attribute` is the field's
label, and a field without one gets a label the framework makes from its path, which holds a submitted
map key. So keep the `Message` texts you write fixed too. Keep numbers out of field names, map keys and
labels as well: `:index` and `:position` written in a label are replaced in the label, and a rule of
the framework's can name the field by its label.

`DontFlash` does not keep the number out of a browser's history or out of an access log: a query string
can be stored in both. Send the number in a request body.

## Walkthrough

Validate the request in a handler as usual, then parse the field:

```go
route.Post("/registrations", func(r *web.Request) *web.Response {
	form, err := r.Validate[RegistrationForm]()
	if err != nil {
		return web.Fail(err)
	}
	// The field is required and the rule has passed, so ParseDigits cannot fail here.
	n, _ := rrn.ParseDigits(form.NationalNumber)
	year, _ := n.BirthYear()
	return web.Text(fmt.Sprint(year))
})
```

A JSON client that sends `{"name":"Jane","national_number":"93091700377"}` gets `2093`. One that sends
a wrong check digit, `"93091700378"`, gets a 422. Its JSON has the message and, under `errors`, each
field's messages (the order of the two keys is not fixed):

```json
{"message":"This field must be an 11-digit national register number.","errors":{"national_number":["This field must be an 11-digit national register number."]}}
```

`ExampleRoute` in `rrnrule/example_test.go` sends both numbers to a route like this one, and runs in
the package's tests.

The rules need `go.laravel.com` v0.7.0. The `rrn` package itself does not import the framework.

## The two rules

| Rule | Accepts | Default message |
| --- | --- | --- |
| `rrnrule.Any()` | What `rrn.Parse` accepts: the 11 digits after removing dots, dashes and spaces, so `93.09.17-003.77`, `93 09 17 003 77` and `93091700377` | This field must be a valid national register number. |
| `rrnrule.Digits()` | Exactly 11 ASCII digits, like `rrn.ParseDigits` and PHP's `isValid()` | This field must be an 11-digit national register number. |

Each constructor returns an `rrnrule.Rule`, which implements `validation.Rule`. The zero
`rrnrule.Rule` behaves like `Any`. Both rules check the check digits, the month, the date and the
sequence number. A failure's rule name is `rrn`.

Laravel's `TrimStrings` middleware trims the outer whitespace of a submitted string before the rules
run, so through a request `Digits` also accepts `" 93091700377 "`. When you validate a struct in code
with `validation.Validate`, nothing is trimmed first: `Any` still accepts outer spaces, because
`rrn.Parse` removes them, and `Digits` rejects them.

## Messages

`Message` replaces a rule's message with text of your own. An empty text keeps the default message.
The framework replaces the placeholders of a message, in one pass. `:attribute` is the field's label,
and a field without one gets a label the framework makes from its path:

```go
rule.Field(&f.NationalNumber, rrnrule.Any().Message("Enter a valid :attribute.")).Label("national register number")
// Enter a valid national register number.
```

The framework's `rule.Message` works too, and takes precedence over `Message`:

```go
rule.Field(&f.NationalNumber, rule.Message(rrnrule.Any(), "Check the :attribute."))
// Check the national number.
```

A label goes into messages only. Under `errors`, a field is named by its path, with a label or
without: the field above is `national_number` there.

The label the framework makes is the path in lowercase words: `national_number` reads "national number"
and `LastName` reads "last name". A path with a segment that is digits only, and not more than fits in
64 bits, initially keeps every segment as it is written: `items.0.national_number` reads "items.0.national_number",
and so does `groups.guest.0.national_number`, word in it or not. A digit inside a word is no such a
segment: `payments.room2.national_number` reads "payments.room2.national number".

The path of a field inside a map holds the key that was submitted, and so does the label the framework
makes from that path. If the path contains a segment that reads as an integer, the framework
fills in `:index` and `:position` in the generated label too. For example, a map key named
`:position` followed by list index `0` yields the label `groups.1.0.national_number` and the error
key `groups.:position.0.national_number`. A message of your own should be fixed text, as the defaults are. A label you set is not enough. It replaces the label the
framework would have made, for `:attribute`, `:Attribute` and `:ATTRIBUTE` alike, and it is for
`:attribute` of its own field only. But `:index` and `:position` written in a label are replaced in the
label first, with the submitted key: a label of `fixed :index at :position`, under the key `007`, goes
in as `fixed 007 at 8`. A `:attribute` written in a label stays as it is. The other placeholders of the
message still name a submitted key, a numeric one included, and a rule of the framework's can name
another field, by the label set on that field or made from its path: with the key `007`, a label of
`fixed label`, and the message "Item :index, :position, :ATTRIBUTE, :attribute.", the field gets two
messages, "Item 007, 8, FIXED LABEL, fixed label." from the rule and "The fixed label field must match
payments.007.other." from the framework's `Same` rule; with a label of `the other field` on the other
field, the second ends in that label. The message at the top of the 422 is the field's first message,
with a count of the others: "Item 007, 8, FIXED LABEL, fixed label. (and 1 more error)".

`:attribute` is replaced in the message with the label, after `:index` and `:position` in the label
are; a `:attribute` written in a label is not replaced again. The other placeholders are filled in as
well, each with its own meaning. `:Attribute` and `:ATTRIBUTE` are the label with a capital first
letter and in capitals. `:index` and `:position` come from the first of the field's keys and indices
that reads as an integer, a sign allowed: `:index` is that key as it was sent, and `:position` is
that number plus one, counted in the machine's signed arithmetic, where one more than the largest
int is the smallest. When none of them reads as an integer, both stay as written: under `guest`
they do. A list index is one of them: under `groups.guest.0`, `:index` is `0` and `:position` is
`1`. In a list inside a map, a key that is an integer comes before the index: under `groups.007.0`,
`:index` is `007` and `:position` is `8`.

## Optional fields

Like most of the framework's own rules, an `rrnrule.Rule` is not implicit: it skips a field that is
missing, null or bound blank. Add `rule.Required` when the field must be sent. In a request body
(JSON or form data), an omitted `validation.Sometimes` field skips every rule, `rule.Required`
included. For an optional field, bind a `*string` or a `validation.Sometimes[string]`:

```go
type ContactForm struct {
	NationalNumber *string `json:"national_number"`
}

func (f *ContactForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NationalNumber, rrnrule.Any()))
}
```

A filter bound with `QueryInto` is different in two ways:

- The rule checks a default that is not blank, when validation falls back to it: a `*string` that
  starts at a number passes `Any`; one that starts at other text gives a 400.
- When a submitted value fails, Laravel drops that query parameter and validates again with the
  default. The other top-level parameters stay: with `?national_number=not-a-number&page=3`,
  `NationalNumber` is `nil` and `Page` is 3. A field inside a nested struct is different: when it
  fails, Laravel drops the whole struct's parameters, so
  `?filter[national_number]=not-a-number&filter[page]=3&page=7` gives no number, `Filter.Page` 0 and
  `Page` 7.

An omitted `validation.Sometimes` field skips every rule there too, as long as it starts without
`Present`: one that starts at `Present: true` is checked like a submitted value.

A filter value that fails its rules is dropped, and validation runs again with the default. The
request gets a 200 when what remains passes. It gets a 400 when the parameter cannot be dropped,
because the field is `rule.Required`, or when the default it falls back to fails a rule: a
`*string` default that is not blank and is not a number. When the number must constrain a lookup,
check that the filter holds one before the lookup: a default, or no value, is not a number the
client sent.

## Field types

Bind the field as a `string`, a `*string`, a `validation.Sometimes[string]` or a named string type
without `UnmarshalText`.

Send the number as a JSON string. A JSON number is not a string: `93091700377` sent as a number fails
in the binder, before any rule runs, with "The national number field must be a string." A JSON number
cannot start with a zero: such text is not valid JSON, and the request gets a 400. A field
typed `any` holds whatever the JSON had, and the rules fail anything that is not a string.

The binder gives the digits of a JSON number, as text, to any type on the generic `UnmarshalText`
path. (It reads `time.Time` and dates itself.) So a rule cannot tell what the request sent for a
field typed `rrn.Number` or for a named string type with its own `UnmarshalText`: every rule fails
both when it runs. A `json.Number` field is filled from a string only, so a number fails in the
binder first, with "The national number field must be a string."; the rules fail the field too.

- In a form, bind the number as a `string`. After validation, `rrn.Parse` (after `Any`) or
  `rrn.ParseDigits` (after `Digits`) turns it into an `rrn.Number`.
- These rules are not implicit: Laravel skips them for a value that binds as blank. A type whose
  `UnmarshalText` reads a number into empty text leaves an empty field, never a number, and
  `rule.Required` rejects it. Don't use a type with `UnmarshalText` for a number in a form.
- A rule judges the value it is given, not where that value came from. `Any` accepts a typed field
  only when the request carries no input at all. So don't use a field typed `rrn.Number` in a filter
  bound with `QueryInto`: as soon as the query has a parameter, `Any` fails the typed default, and
  the request either loses data or fails. With `NationalNumber` typed `rrn.Number`, `Page` starting
  at 1 and `Any` on the number, `?national_number=93091700377&page=4` gives a 200 with the default
  number and page 1: Laravel dropped every parameter. Give `Page` `rule.Required`, and `?page=2`
  gives a 400 with `Any`'s message, because a required parameter cannot be dropped. Bind the number
  as a `*string`. An omitted `validation.Sometimes[rrn.Number]` field that starts without `Present`
  skips every rule, so the other parameters stay; a submitted number is then rejected, and the
  default stays. `Digits` rejects a typed field whenever the rule runs: it cannot know in which form
  the number was written.
- Without a request, `validation.Validate` on a struct you filled in yourself: `Any` accepts a typed
  field that holds a number, and rejects the zero `rrn.Number`, which `rule.Required` alone passes
  ([laravel/go-framework#461](https://github.com/laravel/go-framework/issues/461)).

For a field that holds text, a rule judges that text only. Other input, such as a key named
`item.national_number` next to a nested `item` object, does not change its answer, and map keys with a
dot in them work. A typed field is different: its rule looks at whether the request carries any input
at all, as the filter above shows.

## Coming from PHP

PHP's setbased/rijksregisternummer has no Laravel validation rule. In a Laravel app you wrap it in a
closure rule or a custom `Rule` class, for example:

```php
'national_number' => ['required', function ($attribute, $value, $fail) {
    if (!RijksregisternummerHelper::isValid($value)) {
        $fail("The {$attribute} must be a valid national register number.");
    }
}],
```

In Laravel for Go:

| PHP | Go |
| --- | --- |
| `isValid($value)` in a rule | `rrnrule.Digits()` |
| `new Rijksregisternummer($value)` in a rule, catching `UnexpectedValueException` | `rrnrule.Any()` |
| `isValid(RijksregisternummerHelper::clean($value, '/\D/'))` | No rule: clean the text yourself, then check it with `rrn.ValidDigits(rrn.Clean(s, rrn.NonDigits))` |
| `$exceptions->dontFlash(['national_number'])` in `bootstrap/app.php` | `web.Errors{DontFlash: []string{"national_number"}}` in `laravel.Options` |

A month outside the four kinds makes PHP's `isValid()` throw `FallenException`; both Go rules reject the
field with their message instead.
