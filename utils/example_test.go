package utils_test

import (
	"fmt"

	"github.com/route4me/route4me-go-sdk/utils"
)

func ExampleStructToURLValues_optionalValues() {
	active, offset := false, 0
	query := &struct {
		Active *bool `http:"active"`
		Offset *int  `http:"offset"`
		Limit  *int  `http:"limit"`
		Legacy bool  `http:"legacy"`
	}{Active: &active, Offset: &offset}

	// Non-nil scalar pointers include their values. Nil pointers and plain
	// zero values keep the existing omission behavior.
	fmt.Println(utils.StructToURLValues("http", query).Encode())
	// Output: active=0&offset=0
}
