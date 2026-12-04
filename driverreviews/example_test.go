package driverreviews_test

import (
	"encoding/json"
	"fmt"

	"github.com/route4me/route4me-go-sdk/driverreviews"
)

func checkReviewExample(fixture *reviewFixture) {
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected synthetic request count or response closure")
	}
}

func ExampleService_Create() {
	// The helper configures NewService and a strict in-memory transport; no
	// real review is submitted. The three pointers preserve explicit values.
	service, fixture := newReviewFixture("", "POST", reviewPath,
		`{"tracking_number":"synthetic-tracking","review":"Synthetic review","rating":4.5}`,
		`{"rating_id":"synthetic-review","rating":4.5}`)
	tracking, text, rating := "synthetic-tracking", "Synthetic review", json.Number("4.5")
	result, err := service.Create(&driverreviews.ReviewParams{TrackingNumber: &tracking, Review: &text, Rating: &rating})
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println(result.Review.ID, result.Review.Rating)
	// Output: synthetic-review 4.5
}

func ExampleService_Get() {
	service, fixture := newReviewFixture("", "GET", reviewPath+"/synthetic-review", "", `{"rating_id":"synthetic-review","review":"Synthetic review"}`)
	result, err := service.Get("synthetic-review")
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println(*result.Review.Review)
	// Output: Synthetic review
}

func ExampleService_List() {
	service, fixture := newReviewFixture("", "GET", reviewPath, "", `{"data":[{"rating_id":"synthetic-review"}],"simple_pagination":{"current_page":1,"next":null}}`)
	page := int64(1)
	fixture.query.Set("page", "1")
	result, err := service.List(&driverreviews.ListOptions{Page: &page})
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println(len(result.Data), result.Data[0].ID, result.Pagination.Next == nil)
	// Output: 1 synthetic-review true
}

func ExampleService_Update() {
	// Update is PUT; Patch below selects PATCH explicitly. Neither retries the
	// write with another method or includes the path ID in the request body.
	service, fixture := newReviewFixture("", "PUT", reviewPath+"/synthetic-review", `{"review":"Updated synthetic review"}`, `{"data":{"rating_id":"synthetic-review","review":"Updated synthetic review"}}`)
	text := "Updated synthetic review"
	result, err := service.Update("synthetic-review", &driverreviews.ReviewParams{Review: &text})
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println(*result.Review.Review)
	// Output: Updated synthetic review
}

func ExampleService_Patch() {
	service, fixture := newReviewFixture("", "PATCH", reviewPath+"/synthetic-review", `{"review":""}`, `{"rating_id":"synthetic-review","review":""}`)
	empty := ""
	result, err := service.Patch("synthetic-review", &driverreviews.ReviewParams{Review: &empty})
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println("Empty review:", *result.Review.Review == "")
	// Output: Empty review: true
}

func ExampleService_GetSettings() {
	service, fixture := newReviewFixture("", "GET", reviewPath+"/settings/get", "", `{"data":{"question":"Synthetic question?"}}`)
	fixture.query.Set("tracking_number", "synthetic-tracking")
	result, err := service.GetSettings("synthetic-tracking")
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println(*result.Settings.Question)
	// Output: Synthetic question?
}

func ExampleService_GetSettingsByMember() {
	// This operation selects the authenticated member, with no member-ID query.
	service, fixture := newReviewFixture("", "GET", reviewPath+"/settings/get-by-member", "", `{"logo_path":"synthetic-logo","question":"Synthetic question?"}`)
	result, err := service.GetSettingsByMember()
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	fmt.Println(*result.Settings.LogoPath)
	// Output: synthetic-logo
}

func ExampleService_UploadSettings() {
	service, fixture := newReviewFixture("", "POST", reviewPath+"/settings/upload", `{"question":"Synthetic question?","logo_background_color":"#123456"}`, `{"status":false,"messages":{"question":["Synthetic validation message"]}}`)
	question, color := "Synthetic question?", "#123456"
	result, err := service.UploadSettings(&driverreviews.SettingsParams{Question: &question, LogoBackgroundColor: &color})
	if err != nil {
		fmt.Println(err)
		return
	}
	checkReviewExample(fixture)
	// Inspect the acknowledgment independently of the successful HTTP status.
	fmt.Println(*result.Status, result.Messages["question"][0])
	// Output: false Synthetic validation message
}
