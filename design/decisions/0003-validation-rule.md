# 3. One validation rule with two modes, and what it does with a typed field

Date: 2026-12-05

Amended: 2026-12-08, before the first release: the default messages.

## Context

PHP's package has no validation rule. A Laravel app checks a number with `isValid()` on the cleaned
text, or by constructing a `Rijksregisternummer` and catching the exception. Laravel for Go needs a
`validation.Rule` for both.

A Laravel for Go rule receives the bound Go value of a field, not the text the request carried. For a
field typed `rrn.Number`, the binder has already run `UnmarshalText`, which reads both the human
format and the digits. Checked against `go.laravel.com` v0.2.0:

- a rule cannot tell which form was submitted, so it cannot enforce `Digits` on a typed field;
- the binder passes the digits of a JSON number to `UnmarshalText` as text, so
  `{"national_number": 93091700377}` binds to a valid number;
- `Field.Path` joins keys with dots, and a key may contain a dot, so a rule cannot look up the exact
  submitted value in `field.Input()`.

When a struct is validated without a request, `rule.Required` passes a zero `rrn.Number`: the
framework does not treat the zero value of a struct type as empty
([laravel/go-framework#461](https://github.com/laravel/go-framework/issues/461)).

A number is personal data, and Laravel flashes submitted fields to the session when a browser form
fails.

Laravel for Go puts a field's label where `:attribute` stands, and makes one from the field's path
when it has none: the path in lowercase words. A path with a segment that is digits only, up to what
fits in 64 bits, keeps every segment as it is written (`defaultLabel` in `validation/messages.go`,
v0.2.0). The path of a field inside a map holds the key that was submitted. So a message with
`:attribute` carried that key: as it is written whenever any segment of the path is such a segment, a
list's index included, and in lowercase words only when none is. `:index` and `:position` took the
first of the path's keys and indices that reads as an integer, so a fixed label was no remedy: it
covers `:attribute` of its own field only, with `:index` and `:position` written in it replaced
(`validation/field.go`, v0.2.0), and a label on another field is what a rule that compares the two
names. In v0.3.0, `Field.Label` also fills `:index` and `:position` in a label generated from the path.
For example, the path `groups.:position.0.national_number` gives the label `groups.1.0.national_number`
and keeps the original path as the error key. A batch form keyed by a number answered "The payments.<number>.national_number field
must be …". The Rust port of the same PHP package, `laravel-rust-rijksregisternummer`, made the
message of its rule fixed text for that reason.

## Decision

- `rrnrule.Rule` is one comparable type with two constructors: `Any` (what `rrn.Parse` accepts, as
  PHP's constructor) and `Digits` (exactly 11 digits, as PHP's `isValid()`). The zero `Rule` is `Any`.
  `Message` replaces the text. A failure's rule name is `rrn`.
- The rule is not implicit: a missing, null or blank field is left to `rule.Required`, as for most of
  the framework's own rules. With `QueryInto`, a default that is not blank is
  checked like a submitted value, when validation falls back to it.
- A string, or a named string type without `UnmarshalText`, is checked with the mode's parser, and
  with nothing else. Numbers, booleans, lists and maps fail.
- A named string type with `UnmarshalText` fails every rule: the binder gives it the digits of a JSON
  number. A `json.Number` field fails every rule too. The binder fills it from a string only, so a JSON
  number fails in the binder first, and the type itself stands for a number.
- A field typed `rrn.Number` that was bound from request input fails every rule. The guard is not a
  check of where one value came from: `Any` accepts a typed value only when the request carries no
  input at all (`len(field.Input()) == 0`). With `QueryInto` that fails a typed default as soon as
  the query has one parameter, and Laravel then drops every parameter and returns the starting values
  with a 200, or answers 400 when a dropped parameter would be required. So the guide says to bind
  the number as a string in a form and in a filter, or as an omitted
  `validation.Sometimes[rrn.Number]` that starts without `Present`, which skips every rule. Without
  request input, where the value was set in code, `Any` accepts a typed value that holds a number
  and rejects the zero value. `Digits` rejects a typed value whenever the rule runs.
- The default messages are fixed text, the same for every field: "This field must be a valid national
  register number." and "This field must be an 11-digit national register number." They name no field
  and no value. A message given with `Message` is the caller's, and an empty text keeps the default:
  the package doc and the validation guide say to write it as fixed text, because its `:attribute`
  is the field's label, or, for a field without one, a label the framework makes from its path, and
  the framework fills `:index` and `:position` in both generated and explicit labels. An explicit
  label covers `:attribute` of its own field only. A rule that compares two fields names the other
  by its label. Under `errors` a
  field is named by its path, with a label or without. The
  example shows a default message and sets `web.Errors{DontFlash: …}` for the field.

## Consequences

- A JSON number never becomes a register number through a form field that has one of these rules,
  except through a type whose `UnmarshalText` reads it into empty text: the rule is then skipped, as
  every non-implicit rule is, and `rule.Required` rejects the field.
- `rrnrule.Digits()` on a typed field fails every time the rule runs, and so does `Any` for a typed
  field bound from request input. That is loud on purpose: a rule that silently did less than its
  name says is worse. The guide says to bind the number as a `string`.
- `rule.Required` alone still passes a zero `rrn.Number` without a request; `rrnrule.Any()` catches it.
- The two default messages are part of the contract: changing one is a breaking change.
- A submitted map key still comes back in a 422, as the key of the entry under `errors`, and, for a
  browser form, in the session's errors under the same path and in the old input as long as the map
  around the field is flashed: that is the framework's shape. `DontFlash` keeps a field's value out
  of the old input and nothing else; the framework leaves out, itself, the fields named `password`,
  `password_confirmation` and `current_password`, at any depth, and the top-level `_form`. The errors
  of a failed validation go in the bag that validation names with `ValidateIn` and, when it names none,
  in the one a top-level `_form` names, which a visitor chooses, or else in the bag that is current
  when the response is written: the guide says to name the bag on the validation that can fail, and to
  return its failure before another validation runs. The guide also says to keep numbers out of field
  names, map keys and labels.
