package users_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

type skillsBody struct {
	io.Reader
	closed int
}

func (body *skillsBody) Close() error { body.closed++; return nil }

type driverSkillsFixture struct {
	host, path, skills string
	status             int
	body               *skillsBody
	calls              int
	err                error
}

func (f *driverSkillsFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	f.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if f.calls != 1 || request.Method != http.MethodPatch || request.URL.Scheme != "https" || request.URL.Host != f.host || request.URL.EscapedPath() != f.path ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic & key"}}) || request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Accept") != "application/json" || request.GetBody != nil || request.Body == nil {
		return nil, errors.New("unexpected synthetic driver-skills request")
	}
	data, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(data)) {
		return nil, errors.New("unexpected skill payload length")
	}
	var got map[string]map[string]string
	if err := json.Unmarshal(data, &got); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(got, map[string]map[string]string{"custom_data": {"driver_skills": f.skills}}) {
		return nil, errors.New("unexpected driver skills fields")
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Header: http.Header{"Location": {"https://example.invalid/never-follow"}}, Body: f.body, Request: request}, nil
}

func newDriverSkillsFixture(base string, id int64, skills, response string) (*users.V5Service, *driverSkillsFixture) {
	service := users.NewV5Service("synthetic & key")
	host, prefix := "wh.route4me.com", "/modules"
	if base != "" {
		service = users.NewV5ServiceWithOptions("synthetic & key", 13*time.Second, base)
		host, prefix = "example.invalid", "/custom"
	}
	f := &driverSkillsFixture{host: host, path: prefix + "/api/v5.0/team/users/" + strconv.FormatInt(id, 10), skills: skills,
		status: 200, body: &skillsBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = f
	return service, f
}

func TestDriverSkillsRequests(t *testing.T) {
	for _, base := range []string{"", "https://example.invalid/custom"} {
		for _, id := range []int64{1, 9007199254740993, math.MaxInt64} {
			for _, test := range []struct {
				input []string
				want  string
			}{
				{[]string{"cold"}, "cold"},
				{[]string{"cold", "lift", "cold"}, "cold,lift,cold"},
				{[]string{""}, ""},
				{[]string{" ", "a,b", "", "雪\"\\"}, " ,a,b,,雪\"\\"},
			} {
				service, f := newDriverSkillsFixture(base, id, test.want, `{"member_id":`+strconv.FormatInt(id, 10)+`,"READONLY_USER":false,"custom_data":{"driver_skills":"response-value","future":9007199254740993}}`)
				before := append([]string(nil), test.input...)
				client, timeout := service.Client.Client, service.Client.Client.Timeout
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				user, err := service.AddSkillsToDriver(id, test.input)
				if err != nil || user == nil || user.ID.String() != strconv.FormatInt(id, 10) || user.ReadOnly == nil || *user.ReadOnly || string(user.CustomData) != `{"driver_skills":"response-value","future":9007199254740993}` || !reflect.DeepEqual(test.input, before) || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("skills or response changed: %v", err)
				}
				if service.Client.Client != client || client.Transport != f || client.Timeout != timeout || redirects != 0 {
					t.Fatal("client ownership changed")
				}
				_ = client.CheckRedirect(nil, nil)
				if redirects != 1 {
					t.Fatal("redirect policy changed")
				}
			}
		}
	}
}

func TestDriverSkillsResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202} {
		for _, body := range []string{`{"member_id":7,"custom_data":null}`, `[{"member_id":"7","custom_data":{}}]`} {
			service, f := newDriverSkillsFixture("", 7, "", body)
			f.status = status
			user, err := service.AddSkillsToDriver(7, []string{""})
			if err != nil || user == nil || user.ID != "7" || f.body.closed != 1 {
				t.Fatal("team resource response changed")
			}
		}
	}
	for _, body := range []string{"", "null", "[]", "{}", "17", `{"member_id":7} {}`, `[{"member_id":7},{"member_id":8}]`, `{"member_id":7,"READONLY_USER":"false"}`} {
		service, f := newDriverSkillsFixture("", 7, "a", body)
		if user, err := service.AddSkillsToDriver(7, []string{"a"}); user != nil || err == nil || f.body.closed != 1 {
			t.Fatal("invalid team response accepted")
		}
	}
}

type driverSkillsReadFailure struct{}

func (driverSkillsReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestDriverSkillsErrors(t *testing.T) {
	for _, status := range []int{302, 307, 308, 400, 404, 500} {
		service, f := newDriverSkillsFixture("", 7, "a", "synthetic failure")
		f.status = status
		redirects := 0
		service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
		user, err := service.AddSkillsToDriver(7, []string{"a"})
		if user != nil || !errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 || redirects != 0 {
			t.Fatal("status error or redirect refusal changed")
		}
	}
	for _, status := range []int{200, 201, 500} {
		service, f := newDriverSkillsFixture("", 7, "a", "partial")
		f.status = status
		f.body.Reader = io.MultiReader(f.body.Reader, driverSkillsReadFailure{})
		user, err := service.AddSkillsToDriver(7, []string{"a"})
		if user != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
			t.Fatal("read failure precedence changed")
		}
	}
	service, f := newDriverSkillsFixture("", 7, "a", "")
	f.err = context.DeadlineExceeded
	user, err := service.AddSkillsToDriver(7, []string{"a"})
	var timeout interface{ Timeout() bool }
	if user != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") || f.calls != 1 {
		t.Fatal("safe transport error changed")
	}
}

func TestDriverSkillsValidation(t *testing.T) {
	service, f := newDriverSkillsFixture("", 7, "a", "")
	for _, id := range []int64{0, -1, math.MinInt64} {
		if _, err := service.AddSkillsToDriver(id, []string{"a"}); err == nil {
			t.Fatal("invalid member ID accepted")
		}
	}
	for _, skills := range [][]string{nil, {}} {
		if _, err := service.AddSkillsToDriver(7, skills); err == nil {
			t.Fatal("empty skill list accepted")
		}
	}
	service.Client.BaseURL = ":private-invalid"
	if _, err := service.AddSkillsToDriver(7, []string{"a"}); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if f.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}

func ExampleV5Service_AddSkillsToDriver() {
	service, _ := newDriverSkillsFixture("", 7, "cold,lift", `{"member_id":7,"custom_data":{"driver_skills":"cold,lift"}}`)
	user, err := service.AddSkillsToDriver(7, []string{"cold", "lift"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Member:", user.ID)
	fmt.Println(string(user.CustomData))
	// Output:
	// Member: 7
	// {"driver_skills":"cold,lift"}
}
