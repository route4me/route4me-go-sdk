package driverreviews_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/driverreviews"
)

const reviewPath = "/api/v5.0/driver-reviews"

type reviewBody struct {
	io.Reader
	closed int
}

func (body *reviewBody) Close() error { body.closed++; return nil }

type reviewFixture struct {
	method, base, path, payload string
	query                       url.Values
	status, calls               int
	headers                     http.Header
	body                        *reviewBody
	err                         error
}

// Every request is checked and answered in memory. No transport delegates to
// the network, including examples configured with the published host.
func (fixture *reviewFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	base, _ := url.Parse(fixture.base)
	if request.Method != fixture.method || request.URL.Scheme != base.Scheme || request.URL.Host != base.Host || request.URL.EscapedPath() != base.EscapedPath()+fixture.path || request.URL.Fragment != "" || !reflect.DeepEqual(request.URL.Query(), fixture.query) {
		return nil, errors.New("synthetic request metadata mismatch")
	}
	if request.Header.Get("Accept") != "application/json" || request.GetBody != nil {
		return nil, errors.New("synthetic accept/replay mismatch")
	}
	if fixture.payload == "" {
		if request.Body != nil || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected synthetic read body")
		}
	} else {
		if request.Body == nil {
			return nil, errors.New("missing synthetic write body")
		}
		data, err := io.ReadAll(request.Body)
		request.Body.Close()
		if err != nil || request.ContentLength != int64(len(data)) || request.Header.Get("Content-Type") != "application/json" || !sameReviewJSON(string(data), fixture.payload) {
			return nil, errors.New("synthetic JSON body mismatch")
		}
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func sameReviewJSON(left, right string) bool {
	decode := func(input string) (interface{}, error) {
		decoder := json.NewDecoder(strings.NewReader(input))
		decoder.UseNumber()
		var result interface{}
		if err := decoder.Decode(&result); err != nil {
			return nil, err
		}
		var extra interface{}
		if err := decoder.Decode(&extra); err != io.EOF {
			return nil, errors.New("trailing synthetic JSON")
		}
		return result, nil
	}
	a, errA := decode(left)
	b, errB := decode(right)
	return errA == nil && errB == nil && reflect.DeepEqual(a, b)
}

func newReviewFixture(base, method, path, payload, response string) (*driverreviews.Service, *reviewFixture) {
	var service *driverreviews.Service
	if base == "" {
		service = driverreviews.NewService("synthetic +&?key")
		base = driverreviews.BaseURL
	} else {
		service = driverreviews.NewServiceWithOptions("synthetic +&?key", 7*time.Second, base)
	}
	fixture := &reviewFixture{
		method: method, base: base, path: path, payload: payload,
		query: url.Values{"api_key": {"synthetic +&?key"}}, status: http.StatusOK,
		headers: http.Header{"Content-Type": {"application/json"}, "X-Synthetic": {"original"}},
		body:    &reviewBody{Reader: strings.NewReader(response)},
	}
	service.Client.Client.Transport = fixture
	return service, fixture
}

var reviewOperations = []struct {
	name, method, path, body string
	call                     func(*driverreviews.Service) error
}{
	{"create", "POST", reviewPath, `{}`, func(s *driverreviews.Service) error { _, err := s.Create(&driverreviews.ReviewParams{}); return err }},
	{"get", "GET", reviewPath + "/synthetic%2Fid%3F%23%25", "", func(s *driverreviews.Service) error { _, err := s.Get("synthetic/id?#%"); return err }},
	{"list", "GET", reviewPath, "", func(s *driverreviews.Service) error { _, err := s.List(nil); return err }},
	{"put", "PUT", reviewPath + "/synthetic%2Fid%3F%23%25", `{}`, func(s *driverreviews.Service) error {
		_, err := s.Update("synthetic/id?#%", &driverreviews.ReviewParams{})
		return err
	}},
	{"patch", "PATCH", reviewPath + "/synthetic%2Fid%3F%23%25", `{}`, func(s *driverreviews.Service) error {
		_, err := s.Patch("synthetic/id?#%", &driverreviews.ReviewParams{})
		return err
	}},
	{"settings", "GET", reviewPath + "/settings/get", "", func(s *driverreviews.Service) error { _, err := s.GetSettings("synthetic &?track"); return err }},
	{"member settings", "GET", reviewPath + "/settings/get-by-member", "", func(s *driverreviews.Service) error { _, err := s.GetSettingsByMember(); return err }},
	{"upload settings", "POST", reviewPath + "/settings/upload", `{}`, func(s *driverreviews.Service) error {
		_, err := s.UploadSettings(&driverreviews.SettingsParams{})
		return err
	}},
}

func TestDriverReviewsRequests(t *testing.T) {
	for _, operation := range reviewOperations {
		for _, base := range []string{"", "https://reviews.invalid/custom"} {
			t.Run(operation.name+base, func(t *testing.T) {
				service, fixture := newReviewFixture(base, operation.method, operation.path, operation.body, `{}`)
				if operation.name == "settings" {
					fixture.query.Set("tracking_number", "synthetic &?track")
				}
				client := service.Client.Client
				jar, _ := cookiejar.New(nil)
				client.Jar = jar
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				if err := operation.call(service); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("request contract failed: %v", err)
				}
				timeout := 7 * time.Second
				if base == "" {
					timeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Transport != fixture || client.Jar != jar || client.Timeout != timeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("caller HTTP client changed")
				}
			})
		}
	}
	t.Run("query values", func(t *testing.T) {
		zero, large, empty, special := int64(0), int64(9223372036854775807), "", "synthetic &+?#"
		input := &driverreviews.ListOptions{Page: &zero, PerPage: &zero, MemberID: &large, Ratings: []int64{0, -1, 0}, MemberIDs: []int64{large, 0, large}, Start: &empty, End: &special, Comments: &empty, Text: &special, TrackingNumber: &empty}
		service, fixture := newReviewFixture("https://reviews.invalid", "GET", reviewPath, "", `{"data":[]}`)
		fixture.query = url.Values{"api_key": {"synthetic +&?key"}, "page": {"0"}, "per_page": {"0"}, "member_id": {"9223372036854775807"}, "rating": {"0", "-1", "0"}, "member_ids": {"9223372036854775807", "0", "9223372036854775807"}, "start": {""}, "end": {special}, "comments": {""}, "text": {special}, "tracking_number": {""}}
		if _, err := service.List(input); err != nil || fixture.calls != 1 || fixture.body.closed != 1 || len(input.MemberIDs) != 3 || input.MemberIDs[0] != large || input.Ratings[1] != -1 {
			t.Fatalf("query changed: %v", err)
		}
	})
	for _, method := range []string{"POST", "PUT", "PATCH"} {
		t.Run(method+" explicit fields", func(t *testing.T) {
			tracking, review, rating := "synthetic \"&+?", "", json.Number("0")
			input := &driverreviews.ReviewParams{TrackingNumber: &tracking, Review: &review, Rating: &rating}
			path := reviewPath
			if method != "POST" {
				path += "/synthetic"
			}
			service, fixture := newReviewFixture("https://reviews.invalid", method, path, `{"tracking_number":"synthetic \"&+?","review":"","rating":0}`, `{}`)
			var err error
			switch method {
			case "POST":
				_, err = service.Create(input)
			case "PUT":
				_, err = service.Update("synthetic", input)
			case "PATCH":
				_, err = service.Patch("synthetic", input)
			}
			if err != nil || fixture.calls != 1 || fixture.body.closed != 1 || *input.TrackingNumber != tracking || *input.Review != "" || input.Rating.String() != "0" {
				t.Fatalf("write fields changed: %v", err)
			}
		})
	}
	t.Run("settings empty values", func(t *testing.T) {
		empty := ""
		service, fixture := newReviewFixture("https://reviews.invalid", "POST", reviewPath+"/settings/upload", `{"question":"","logo_background_color":""}`, `{"status":false}`)
		if _, err := service.UploadSettings(&driverreviews.SettingsParams{Question: &empty, LogoBackgroundColor: &empty}); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("settings omitted explicit fields")
		}
		service, fixture = newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/settings/get", "", `{"data":{}}`)
		fixture.query.Set("tracking_number", "")
		if _, err := service.GetSettings(""); err != nil || fixture.calls != 1 {
			t.Fatal("empty tracking number omitted")
		}
	})
}

func TestDriverReviewsResponses(t *testing.T) {
	resource := `{"rating_id":"synthetic","tracking_number":"track","review":"","rating":3.125,"added_at":null,"future":184467440737095516160}`
	for _, body := range []string{resource, `{"data":` + resource + `,"metadata":true}`} {
		service, fixture := newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/synthetic", "", body)
		got, err := service.Get("synthetic")
		if err != nil || got == nil || got.Review == nil || got.Review.ID != "synthetic" || *got.Review.TrackingNumber != "track" || *got.Review.Review != "" || got.Review.Rating.String() != "3.125" || got.Review.AddedAt != nil || string(got.Body) != body || got.StatusCode != 200 || got.Header.Get("X-Synthetic") != "original" || fixture.body.closed != 1 {
			t.Fatalf("review response changed: %v", err)
		}
		fixture.headers.Set("X-Synthetic", "mutated")
		got.Body[0] = ' '
		if got.Header.Get("X-Synthetic") != "original" || got.Review.ID != "synthetic" {
			t.Fatal("response ownership changed")
		}
	}
	for _, body := range []string{`{"data":null}`, `{"data":{}}`} {
		service, _ := newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/synthetic", "", body)
		got, err := service.Get("synthetic")
		if err != nil || (got.Review == nil) != strings.Contains(body, "null") {
			t.Fatal("wrapped resource presence changed")
		}
	}
	pageBody := `{"data":[{"rating_id":"first","rating":"1.25"},{"rating_id":"second","rating":null}],"simple_pagination":{"per_page":9007199254740993,"page":0,"current_page":2,"path":"synthetic","first":"first","prev":null,"next":"next"},"total":[{"type":0,"quantity":184467440737095516160}],"future":true}`
	service, fixture := newReviewFixture("https://reviews.invalid", "GET", reviewPath, "", pageBody)
	page, err := service.List(nil)
	if err != nil || len(page.Data) != 2 || page.Data[0].ID != "first" || page.Data[1].ID != "second" || page.Data[0].Rating.String() != "1.25" || page.Data[1].Rating != nil || page.Pagination.PerPage.String() != "9007199254740993" || page.Pagination.Page.String() != "0" || page.Pagination.CurrentPage.String() != "2" || page.Pagination.Prev != nil || *page.Pagination.Next != "next" || page.Total[0].Quantity.String() != "184467440737095516160" || string(page.Body) != pageBody || fixture.calls != 1 {
		t.Fatalf("page fields changed: %v", err)
	}
	for _, body := range []string{`{"data":[],"total":[]}`, `{"data":null,"total":null}`, `{}`} {
		service, _ = newReviewFixture("https://reviews.invalid", "GET", reviewPath, "", body)
		page, err = service.List(nil)
		if err != nil || len(page.Data) != 0 || (page.Data != nil) != strings.Contains(body, "[]") || (page.Total != nil) != strings.Contains(body, "[]") {
			t.Fatal("empty/null list changed")
		}
	}
	for _, body := range []string{`{"question":"synthetic","logo_path":"synthetic-logo","logo_background_color":"","future":false}`, `{"data":{"question":"synthetic","logo_path":"synthetic-logo","logo_background_color":""}}`} {
		service, _ = newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/settings/get-by-member", "", body)
		settings, err := service.GetSettingsByMember()
		if err != nil || settings.Settings == nil || *settings.Settings.Question != "synthetic" || *settings.Settings.LogoPath != "synthetic-logo" || *settings.Settings.LogoBackgroundColor != "" || string(settings.Body) != body {
			t.Fatal("settings response changed")
		}
	}
	for _, body := range []string{`{}`, `{"status":null}`, `{"status":false,"code":9007199254740993,"exit_code":0,"messages":{"question":["synthetic validation"]}}`, `{"status":true}`} {
		service, _ = newReviewFixture("https://reviews.invalid", "POST", reviewPath+"/settings/upload", `{}`, body)
		result, err := service.UploadSettings(&driverreviews.SettingsParams{})
		if err != nil || string(result.Body) != body || (result.Status != nil) != (strings.Contains(body, "false") || strings.Contains(body, "true")) {
			t.Fatal("settings acknowledgment presence changed")
		}
		if strings.Contains(body, "false") && (*result.Status || result.Code.String() != "9007199254740993" || result.ExitCode.String() != "0" || result.Messages["question"][0] != "synthetic validation") {
			t.Fatal("validation response inferred as success")
		}
	}
}

type reviewReadError struct{ err error }

func (failure reviewReadError) Read([]byte) (int, error) { return 0, failure.err }

func TestDriverReviewsErrors(t *testing.T) {
	for _, operation := range reviewOperations {
		for _, status := range []int{200, 201, 299, 302, 307, 308, 400, 500} {
			t.Run(fmt.Sprintf("%s/%d", operation.name, status), func(t *testing.T) {
				service, fixture := newReviewFixture("https://reviews.invalid", operation.method, operation.path, operation.body, `{}`)
				if operation.name == "settings" {
					fixture.query.Set("tracking_number", "synthetic &?track")
				}
				fixture.status = status
				fixture.headers.Set("Location", "https://must-not-follow.invalid")
				err := operation.call(service)
				if status < 300 {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					var failure *driverreviews.HTTPError
					if !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status || string(failure.Body) != `{}` || failure.Header.Get("Location") == "" {
						t.Fatalf("HTTP error contract changed: %v", err)
					}
				}
				if fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("response closure or follow-up changed")
				}
			})
		}
		for _, body := range []string{"", "null", "[]", "true", "{", "{} trailing"} {
			t.Run(operation.name+body, func(t *testing.T) {
				service, fixture := newReviewFixture("https://reviews.invalid", operation.method, operation.path, operation.body, body)
				if operation.name == "settings" {
					fixture.query.Set("tracking_number", "synthetic &?track")
				}
				if err := operation.call(service); err == nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("invalid response accepted")
				}
			})
		}
		for _, status := range []int{200, 500} {
			t.Run(fmt.Sprintf("%s/read/%d", operation.name, status), func(t *testing.T) {
				service, fixture := newReviewFixture("https://reviews.invalid", operation.method, operation.path, operation.body, "")
				if operation.name == "settings" {
					fixture.query.Set("tracking_number", "synthetic &?track")
				}
				cause := errors.New("synthetic private read failure")
				fixture.status = status
				fixture.body.Reader = io.MultiReader(strings.NewReader(`{"partial":`), reviewReadError{cause})
				err := operation.call(service)
				if !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || strings.Contains(err.Error(), "private") || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatal("read error precedence changed")
				}
			})
		}
		t.Run(operation.name+" transport", func(t *testing.T) {
			service, fixture := newReviewFixture("https://reviews.invalid", operation.method, operation.path, operation.body, "")
			if operation.name == "settings" {
				fixture.query.Set("tracking_number", "synthetic &?track")
			}
			fixture.err = context.DeadlineExceeded
			err := operation.call(service)
			var timeout interface{ Timeout() bool }
			if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic +&?key") || fixture.calls != 1 || fixture.body.closed != 0 {
				t.Fatal("transport error chain/privacy changed")
			}
		})
	}
	service, fixture := newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/synthetic", "", `{"rating":"synthetic-private"}`)
	_, err := service.Get("synthetic")
	if err == nil || strings.Contains(err.Error(), "synthetic-private") || fixture.body.closed != 1 {
		t.Fatal("decode error exposed response value")
	}
	service, fixture = newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/synthetic", "", "synthetic-private-error-body")
	fixture.status = 500
	_, err = service.Get("synthetic")
	var failure *driverreviews.HTTPError
	if !errors.As(err, &failure) || string(failure.Body) != "synthetic-private-error-body" || strings.Contains(err.Error(), "private") || fixture.body.closed != 1 {
		t.Fatal("non-JSON error response lost or disclosed")
	}
	fixture.headers.Set("X-Synthetic", "mutated")
	if failure.Header.Get("X-Synthetic") != "original" {
		t.Fatal("HTTP error headers alias transport storage")
	}
	service, fixture = newReviewFixture("https://reviews.invalid", "GET", reviewPath+"/synthetic", "", `{"rating_id":`)
	_, err = service.Get("synthetic")
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) || fixture.body.closed != 1 {
		t.Fatal("JSON syntax error cause lost")
	}
}

func TestDriverReviewsValidation(t *testing.T) {
	for _, id := range []string{"", " ", ".", ".."} {
		service, fixture := newReviewFixture("https://reviews.invalid", "GET", reviewPath, "", `{}`)
		_, getErr := service.Get(id)
		_, putErr := service.Update(id, &driverreviews.ReviewParams{})
		_, patchErr := service.Patch(id, &driverreviews.ReviewParams{})
		if getErr == nil || putErr == nil || patchErr == nil || fixture.calls != 0 {
			t.Fatal("invalid path ID reached transport")
		}
	}
	service, fixture := newReviewFixture("https://reviews.invalid", "POST", reviewPath, `{}`, `{}`)
	_, createErr := service.Create(nil)
	_, putErr := service.Update("synthetic", nil)
	_, patchErr := service.Patch("synthetic", nil)
	_, settingsErr := service.UploadSettings(nil)
	if createErr == nil || putErr == nil || patchErr == nil || settingsErr == nil || fixture.calls != 0 {
		t.Fatal("nil fields reached transport")
	}
	invalid := json.Number("synthetic-private")
	_, err := service.Create(&driverreviews.ReviewParams{Rating: &invalid})
	if err == nil || strings.Contains(err.Error(), "synthetic-private") || fixture.calls != 0 {
		t.Fatal("invalid rating reached transport or escaped error wrapper")
	}
	service.Client.BaseURL = ":synthetic-private-base"
	_, err = service.Get("synthetic")
	var urlError *url.Error
	if !errors.As(err, &urlError) || strings.Contains(err.Error(), "private") || fixture.calls != 0 {
		t.Fatal("URL construction cause/privacy changed")
	}
}
