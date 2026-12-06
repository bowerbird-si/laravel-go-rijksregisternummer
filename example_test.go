package rrn_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The numbers in the examples are made up: a complete birth date and sequence
// 997 or 998, which the register never reached for a single day.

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
