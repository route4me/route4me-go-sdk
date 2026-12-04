package addressbook_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestV5AddressBookJobStatus(t *testing.T) {
	for _, tc := range []struct {
		code     int
		body     string
		location string
		time     string
	}{
		{200, `{"status":"processing","code":200}`, "", "0"},
		{303, `{"status":"processed","code":303}`, "https://other.invalid/result", ""},
		{303, "", "/結果", ""},
	} {
		service, fixture := contactListService("job-tracker/status/a%2Fb%20%3F%23", tc.body)
		fixture.status = tc.code
		fixture.header = http.Header{"Location": {tc.location}, "X-R4m-Async-Job-Running-Time": {tc.time}}
		body := &customFieldsBody{Reader: strings.NewReader(tc.body)}
		fixture.body = body
		client := service.Client.Client
		redirects := 0
		client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
		result, err := service.GetJobStatus("a/b ?#")
		if err != nil || result == nil || result.StatusCode != tc.code || result.Location != tc.location ||
			result.RunningTime != tc.time || string(result.Body) != tc.body || fixture.calls != 1 || !body.closed || redirects != 0 {
			t.Fatalf("status %d: result %+v, err %v, calls %d, closed %v, redirects %d", tc.code, result, err, fixture.calls, body.closed, redirects)
		}
		if service.Client.Client != client || client.Transport != fixture || client.CheckRedirect(nil, nil) != nil || redirects != 1 {
			t.Fatal("configured client or redirect policy changed")
		}
	}
}

func TestV5AddressBookJobResult(t *testing.T) {
	const payload = " \n" + `{"status":false,"future":{"id":9007199254740993,"v":1.2300}}` + "\t"
	service, fixture := contactListService("job-tracker/result/a%2Fb", payload)
	body := &customFieldsBody{Reader: strings.NewReader(payload)}
	fixture.body = body
	result, err := service.GetJobResult("a/b")
	if err != nil || string(result) != payload || len(result) != cap(result) || fixture.calls != 1 || !body.closed {
		t.Fatalf("job result = %s, %v", result, err)
	}
	for _, invalid := range []string{"", "{", "{} {}"} {
		service, _ := contactListService("job-tracker/result/a", invalid)
		result, err := service.GetJobResult("a")
		var syntaxErr *json.SyntaxError
		if result != nil || !errors.As(err, &syntaxErr) {
			t.Fatalf("malformed result %q: %s, %v", invalid, result, err)
		}
	}
}

func TestV5AddressBookJobErrors(t *testing.T) {
	for _, name := range []string{"status", "result"} {
		service, fixture := contactListService("job-tracker/"+name+"/a", "synthetic failure")
		call := func(id string) error {
			if name == "status" {
				_, err := service.GetJobStatus(id)
				return err
			}
			_, err := service.GetJobResult(id)
			return err
		}
		for _, id := range []string{"", ".", ".."} {
			if err := call(id); err == nil || fixture.calls != 0 {
				t.Fatalf("invalid %s ID accepted: %q", name, id)
			}
		}
		fixture.status = http.StatusInternalServerError
		var httpErr *addressbook.HTTPError
		if err := call("a"); !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) ||
			httpErr.StatusCode != 500 || string(httpErr.Body) != "synthetic failure" {
			t.Fatalf("%s HTTP error = %v", name, err)
		}
		fixture.calls = 0
		body := &customFieldsBody{Reader: customFieldsReadError{}}
		fixture.body = body
		if err := call("a"); !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
			t.Fatalf("%s read error = %v, closed %v", name, err, body.closed)
		}
	}
}

func ExampleV5Service_GetJobStatus() {
	service, fixture := contactListService("job-tracker/status/job-1", "")
	fixture.status = http.StatusSeeOther
	fixture.header = http.Header{"Location": {"/result/job-1"}}
	status, err := service.GetJobStatus("job-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(status.StatusCode, status.Location)
	// Output: 303 /result/job-1
}

func ExampleV5Service_GetJobResult() {
	service, _ := contactListService("job-tracker/result/job-1", `{"status":true}`)
	result, err := service.GetJobResult("job-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(result))
	// Output: {"status":true}
}
