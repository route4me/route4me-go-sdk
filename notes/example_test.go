package notes_test

import (
	"fmt"
	"strings"

	"github.com/route4me/route4me-go-sdk/notes"
)

// All examples install the strict in-memory fixture from notes_test.go.
// No provider, attachment URL or pagination link can be contacted.
func ExampleService_Get() {
	f := newFixture("https://example.invalid", operations()[0], 200, strings.NewReader(`{"note_id":9007199254740993,"contents":"synthetic note"}`))
	note, err := f.service.Get("note")
	if err != nil {
		fmt.Println("note lookup failed")
		return
	}
	fmt.Println(*note.ID, *note.Contents)
	// Output: 9007199254740993 synthetic note
}

func ExampleService_GetByRoute() {
	page, perPage := int64(1), int64(2)
	op := operations()[1]
	op.query = map[string][]string{"page": {"1"}, "per_page": {"2"}}
	f := newFixture("https://example.invalid", op, 200, strings.NewReader(`{"data":[{"note_id":1}],"total":3,"current_page":1,"last_page":2,"per_page":2}`))
	result, err := f.service.GetByRoute("route", &notes.PageOptions{Page: &page, PerPage: &perPage})
	if err != nil {
		fmt.Println("route notes lookup failed")
		return
	}
	fmt.Println(len(result.Data), *result.Total, *result.LastPage)
	// Output: 1 3 2
}

func ExampleService_GetByDestination() {
	f := newFixture("https://example.invalid", operations()[2], 200, strings.NewReader(`{"data":[],"total":0}`))
	result, err := f.service.GetByDestination("9007199254740993", nil)
	if err != nil {
		fmt.Println("destination notes lookup failed")
		return
	}
	fmt.Println(len(result.Data), *result.Total)
	// Output: 0 0
}

func ExampleService_GetCustomTypes() {
	f := newFixture("https://example.invalid", operations()[3], 200, strings.NewReader(`{"status":true,"data":[{"note_custom_type":"synthetic","note_custom_type_values":["open","closed"]}]}`))
	result, err := f.service.GetCustomTypes()
	if err != nil {
		fmt.Println("custom types lookup failed")
		return
	}
	fmt.Println(*result.Status, *result.Data[0].Name, result.Data[0].Values)
	// Output: true synthetic [open closed]
}
