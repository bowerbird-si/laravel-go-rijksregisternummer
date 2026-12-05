package rrn_test

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The numbers in these examples are made up: a complete birth date and
// sequence 997 or 998, which the register never reached for a single day.

// The quick start: the README shows this example, and CI runs it.
func Example() {
	n, err := rrn.Parse("83.09.17-997.08")
	if err != nil {
		log.Fatal(err)
	}
	birthday, _ := n.Birthday()
	fmt.Println(n.HumanFormat(), birthday, n.Gender())
	// Output:
	// 83.09.17-997.08 1983-09-17 M
}

func ExampleCreate() {
	// A number for a man born on 8 March 2071: nobody holds it.
	n, err := rrn.Create(rrn.BornOn(2071, 3, 8), 997, rrn.KindRijksregisternummer)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(n.HumanFormat(), n.Digits())

	// The register's checks, which PHP's create leaves to the caller.
	_, err = rrn.Create(rrn.BornOn(2001, 2, 29), 997, rrn.KindRijksregisternummer)
	fmt.Println("29 February 2001:", err)
	_, err = rrn.Create(rrn.BornOn(2071, 3, 8), 999, rrn.KindRijksregisternummer)
	fmt.Println("sequence 999:", err)
	// Output:
	// 71.03.08-997.13 71030899713
	// 29 February 2001: rrn: impossible birth date
	// sequence 999: rrn: sequence number outside 1-998
}

func ExampleParseDigits() {
	// PHP's isValid: the text must be exactly 11 digits.
	n, err := rrn.ParseDigits("83091799708")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(n.Kind(), n.SequenceNumber(), n.CheckDigits())

	// A wrong check digit, and why.
	_, err = rrn.ParseDigits("83091799709")
	fmt.Println(err)
	// Output:
	// rijksregisternummer 997 8
	// rrn: check digits do not match
}

func ExampleNumber_String() {
	n, err := rrn.Parse("83.09.17-997.08")
	if err != nil {
		log.Fatal(err)
	}
	// A number is personal data: fmt shows its shape, never its digits.
	fmt.Println(n)
	fmt.Printf("%v %s %#v\n", n, n, n)
	// Ask for the number when the application means to use or send it.
	fmt.Println(n.HumanFormat())
	// Output:
	// xx.xx.xx-xxx.xx
	// xx.xx.xx-xxx.xx xx.xx.xx-xxx.xx xx.xx.xx-xxx.xx
	// 83.09.17-997.08
}

func ExampleNumber_Birthday() {
	known, _ := rrn.Parse("83.09.17-997.08")
	birthday, ok := known.Birthday()
	fmt.Println(birthday, ok)

	// A number with an unknown month has no birthday, but a year. The day
	// digits can be anything then.
	unknown, err := rrn.Create(rrn.BornInYear(2093, 37), 998, rrn.KindRijksregisternummer)
	if err != nil {
		log.Fatal(err)
	}
	year, _ := unknown.BirthYear()
	_, birthday2 := unknown.Birthday()
	fmt.Println(year, unknown.IsKnownBirthday(), birthday2)
	// Output:
	// 1983-09-17 true
	// 2093 false false
}

func ExampleNumber_MarshalText() {
	type person struct {
		Number rrn.Number `json:"number"`
	}
	n, _ := rrn.Parse("83.09.17-997.08")
	data, err := json.Marshal(person{Number: n})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
	// Output:
	// {"number":"83.09.17-997.08"}
}
