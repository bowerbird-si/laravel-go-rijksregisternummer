package rrn_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The unit tests take every number from the fixtures' inventory,
// testdata/conformance/synthetic.json (see synthetic_test.go): none is written
// in a test file. A number a test builds at run time is one the register never
// assigns (wrong check digits, an impossible date, a sequence of 000 or 999),
// or a number for a birth year in the 2090s, which nobody is born in yet.

// The inventory entries the unit tests use, by key.
const (
	keyMale       = "rrn-main"           // a rijksregisternummer for a man
	keyWoman      = "rrn-woman-november" // a rijksregisternummer for a woman
	keyBisUnknown = "bis-unknown-gender" // a bisnummer, gender unknown
	keyBisKnown   = "bis-known-gender"   // a bisnummer, gender known
	keySelf       = "self-assigned"      // a self-assigned number
	keyYearOnly   = "year-known-only"    // a year without a month
)

func loadInventory(t testing.TB) inventory {
	t.Helper()
	raw, err := os.ReadFile(inventoryFile)
	if err != nil {
		t.Fatalf("the inventory cannot be read (run scripts/kit parity sync): %s", errKind(err))
	}
	var inv inventory
	if err := json.Unmarshal(raw, &inv); err != nil {
		t.Fatal("the inventory cannot be decoded")
	}
	if len(inv.Numbers) == 0 {
		t.Fatal("the inventory has no numbers")
	}
	return inv
}

// inventoryKeys are the inventory's number keys, in order.
func inventoryKeys(t testing.TB, inv inventory) []string {
	t.Helper()
	keys := make([]string, 0, len(inv.Numbers))
	for key := range inv.Numbers {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// pick returns the inventory number with the given key. A failure does not
// print the key: the tests of the scan report none.
func pick(t testing.TB, key string) inventoryNumber {
	t.Helper()
	n, ok := loadInventory(t).Numbers[key]
	if !ok {
		t.Fatal("the inventory has no number under the key a test picks: it changed, so pick another")
	}
	if !elevenASCII(n.Value) {
		t.Fatal("the inventory lists a value that is not 11 ASCII digits")
	}
	return n
}

// parseNumber is ParseDigits of a number the inventory lists.
func parseNumber(t testing.TB, digits string) rrn.Number {
	t.Helper()
	n, err := rrn.ParseDigits(digits)
	if err != nil {
		t.Fatalf("the inventory lists a number ParseDigits rejects: %v", err)
	}
	return n
}

// aNumber is a valid rijksregisternummer for a man, from the inventory.
func aNumber(t testing.TB) rrn.Number {
	t.Helper()
	return parseNumber(t, pick(t, keyMale).Value)
}

// human is digits as PHP's format writes them.
func human(digits string) string {
	return digits[:2] + "." + digits[2:4] + "." + digits[4:6] + "-" + digits[6:9] + "." + digits[9:]
}

// spaced is digits with a space between the groups.
func spaced(digits string) string {
	return digits[:2] + " " + digits[2:4] + " " + digits[4:6] + " " + digits[6:9] + " " + digits[9:]
}

// wrongCheck gives d other check digits, which match neither formula. The
// result is never a number the register assigns.
func wrongCheck(d string) string {
	base := atoi(d[:9])
	for check := range 98 {
		if !laterFormula(base, check) && check != 97-base%97 {
			return d[:9] + two(check)
		}
	}
	panic("every check digit matches a formula")
}

// craft returns a number whose first nine digits are firstNine and whose
// check digits are right for its century, computed without the package.
func craft(firstNine string, born2000 bool) string {
	n, err := strconv.ParseUint(firstNine, 10, 64)
	if err != nil {
		panic(err)
	}
	if born2000 {
		n += 2000000000
	}
	return fmt.Sprintf("%s%02d", firstNine, 97-n%97)
}
