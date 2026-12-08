package rrn_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The numbers in the examples are made up: they are for birth dates in the
// 2090s, which nobody is born in yet.

// The quick start: the README shows this example, and CI runs it.
func Example() {
	n, err := rrn.Parse("93.09.17-003.77")
	if err != nil {
		log.Fatal("not a register number")
	}
	birthday, _ := n.Birthday()
	fmt.Println(n.HumanFormat(), birthday, n.Gender())
	// Output:
	// 93.09.17-003.77 2093-09-17 M
}
