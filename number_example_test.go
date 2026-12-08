package rrn_test

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// shown returns got when it is the line the example shows, and a fixed line
// otherwise. Go prints what an example got when it differs from its output,
// and an error can name what was given to a call.
func shown(got, want string) string {
	if got != want {
		return "(not the line the example shows)"
	}
	return got
}

// errorText is the message of err, and a fixed line when there is no error:
// the line then differs from the one the example shows.
func errorText(err error) string {
	if err == nil {
		return "(no error)"
	}
	return err.Error()
}

func ExampleCreate() {
	// A number for a man born on 17 September 2093: nobody holds it.
	n, err := rrn.Create(rrn.BornOn(2093, 9, 17), 3, rrn.KindRijksregisternummer)
	if err != nil {
		log.Fatal("Create failed")
	}
	fmt.Println(n.HumanFormat(), n.Digits())

	// The register's checks, which PHP's create leaves to the caller. An error
	// reaches the output only when it is the one the example shows.
	_, err = rrn.Create(rrn.BornOn(2093, 2, 29), 997, rrn.KindRijksregisternummer)
	fmt.Println("29 February 2093:", shown(errorText(err), "rrn: impossible birth date"))
	_, err = rrn.Create(rrn.BornOn(2093, 9, 17), 999, rrn.KindRijksregisternummer)
	fmt.Println("sequence 999:", shown(errorText(err), "rrn: sequence number outside 1-998"))
	// Output:
	// 93.09.17-003.77 93091700377
	// 29 February 2093: rrn: impossible birth date
	// sequence 999: rrn: sequence number outside 1-998
}

func ExampleParseDigits() {
	// PHP's isValid: the text must be exactly 11 digits.
	n, err := rrn.ParseDigits("93091700377")
	if err != nil {
		log.Fatal("ParseDigits failed")
	}
	fmt.Println(n.Kind(), n.SequenceNumber(), n.CheckDigits())

	// A wrong check digit, and why.
	_, err = rrn.ParseDigits("93091700378")
	fmt.Println(shown(errorText(err), "rrn: check digits do not match"))
	// Output:
	// rijksregisternummer 3 77
	// rrn: check digits do not match
}

func ExampleNumber_String() {
	n, err := rrn.Parse("93.09.17-003.77")
	if err != nil {
		log.Fatal("Parse failed")
	}
	// A number is personal data: with these verbs, fmt shows its shape, never its digits.
	fmt.Println(n)
	fmt.Printf("%v %s %#v\n", n, n, n)
	// Ask for the number when the application means to use or send it.
	fmt.Println(n.HumanFormat())
	// Output:
	// xx.xx.xx-xxx.xx
	// xx.xx.xx-xxx.xx xx.xx.xx-xxx.xx xx.xx.xx-xxx.xx
	// 93.09.17-003.77
}

func ExampleNumber_Birthday() {
	known, _ := rrn.Parse("93.09.17-003.77")
	birthday, ok := known.Birthday()
	fmt.Println(birthday, ok)

	// A number with an unknown month has no birthday, but a year. The day
	// digits can be anything then.
	unknown, _ := rrn.Parse("96.00.99-002.43")
	year, _ := unknown.BirthYear()
	_, birthday2 := unknown.Birthday()
	fmt.Println(year, unknown.IsKnownBirthday(), birthday2)
	// Output:
	// 2093-09-17 true
	// 2096 false false
}

func ExampleNumber_MarshalText() {
	type person struct {
		Number rrn.Number `json:"number"`
	}
	n, _ := rrn.Parse("93.09.17-003.77")
	data, err := json.Marshal(person{Number: n})
	if err != nil {
		log.Fatal("json.Marshal failed")
	}
	fmt.Println(string(data))
	// Output:
	// {"number":"93.09.17-003.77"}
}
