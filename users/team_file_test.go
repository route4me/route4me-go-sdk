package users_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func TestTeamFileUploadRequest(t *testing.T) {
	empty, tags := "", "first, second/雪"
	for _, tag := range []*string{nil, &empty, &tags} {
		binary := []byte{0, 13, 10, 255, 7}
		service := users.NewV5Service("example +&?")
		input := &appLicenseBody{Reader: bytes.NewReader(binary)}
		calls := 0
		service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			defer r.Body.Close()
			if r.Method != "POST" || r.URL.Host != "wh.route4me.com" || r.URL.Path != "/modules/api/v5.0/team/files" ||
				r.URL.RawQuery != (url.Values{"api_key": {"example +&?"}}).Encode() || r.GetBody != nil || r.ContentLength <= int64(len(binary)) || r.Header.Get("Accept") != "application/json" {
				t.Fatal("unexpected team file request")
			}
			if err := r.ParseMultipartForm(1024); err != nil {
				t.Fatal(err)
			}
			defer r.MultipartForm.RemoveAll()
			files := r.MultipartForm.File["upload_file"]
			if len(r.MultipartForm.File) != 1 || len(files) != 1 || files[0].Filename != "stops.xlsx" {
				t.Fatal("unexpected file part")
			}
			file, err := files[0].Open()
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			data, err := io.ReadAll(file)
			if err != nil || !bytes.Equal(data, binary) {
				t.Fatal("file bytes changed")
			}
			values := make(map[string][]string)
			if tag != nil {
				values["tags"] = []string{*tag}
			}
			if !reflect.DeepEqual(r.MultipartForm.Value, values) {
				t.Fatal("tag field or field presence changed")
			}
			return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(`{"id":9007199254740993,"is_finished":false}`))}, nil
		})
		result, err := service.UploadTeamFile(`local\folder/stops.xlsx`, input, tag)
		if err != nil || result == nil || string(result.Body) != `{"id":9007199254740993,"is_finished":false}` || input.closed || calls != 1 {
			t.Fatalf("upload acknowledgment or reader ownership changed: %v", err)
		}
	}
}

type teamFileFault struct{ err error }

func (f teamFileFault) Read([]byte) (int, error) { return 0, f.err }

func TestTeamFileUploadErrors(t *testing.T) {
	service := users.NewV5ServiceWithOptions("example", 0, "https://example.invalid/custom")
	calls := 0
	readErr := errors.New("sample read fault")
	service.Client.Client.Transport = userReadTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid upload reached transport")
		return nil, nil
	})
	for _, filename := range []string{"", ".", "..", "/", "bad\r\nname", "bad\x00name"} {
		if result, err := service.UploadTeamFile(filename, strings.NewReader(""), nil); result != nil || err == nil {
			t.Fatal("accepted invalid filename")
		}
	}
	if _, err := service.UploadTeamFile("sample", nil, nil); err == nil {
		t.Fatal("accepted missing reader")
	}
	if _, err := service.UploadTeamFile("sample", teamFileFault{readErr}, nil); !errors.Is(err, readErr) {
		t.Fatal("file read error lost")
	}
	service.Client.APIKey = ""
	if _, err := service.UploadTeamFile("sample", teamFileFault{readErr}, nil); err == nil || errors.Is(err, readErr) {
		t.Fatal("missing key did not fail before reading the file")
	}
	service.Client.APIKey = "example"
	for _, tc := range []struct {
		status int
		body   string
		fault  bool
	}{
		{200, `"opaque acknowledgment"`, false}, {200, "partial", true},
		{201, "unexpected status", false}, {307, "", false}, {422, "invalid file", false}, {500, "partial", true},
	} {
		body := &appLicenseBody{Reader: strings.NewReader(tc.body)}
		if tc.fault {
			body.Reader = io.MultiReader(body.Reader, teamFileFault{readErr})
		}
		header := http.Header{"Location": {"https://example.invalid/unneeded"}}
		calls = 0
		service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "example.invalid" || r.URL.Path != "/custom/api/v5.0/team/files" || calls != 1 {
				t.Fatal("unexpected host, path or extra request")
			}
			r.Body.Close()
			return &http.Response{StatusCode: tc.status, Request: r, Body: body, Header: header}, nil
		})
		result, err := service.UploadTeamFile("file", strings.NewReader(""), nil)
		if result == nil || result.StatusCode != tc.status || string(result.Body) != tc.body || !body.closed || calls != 1 {
			t.Fatal("missing response or partial bytes")
		}
		if (tc.fault && !errors.Is(err, readErr)) || (!tc.fault && tc.status != 200 && !errors.Is(err, route4me.InvalidStatusCode)) || (!tc.fault && tc.status == 200 && err != nil) {
			t.Fatal("unexpected upload error")
		}
		result.Header.Set("Location", "changed")
		if header.Get("Location") == "changed" {
			t.Fatal("result header aliases the supplied transport")
		}
	}
}

func ExampleV5Service_UploadTeamFile() {
	service := users.NewV5ServiceWithOptions("example", 0, "https://example.invalid")
	service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		r.Body.Close()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`"received"`)), Request: r}, nil
	})
	tags := "dispatch"
	result, err := service.UploadTeamFile("stops.csv", strings.NewReader("name\nDepot\n"), &tags)
	if err == nil {
		fmt.Println(string(result.Body))
	}
	// Output: "received"
}
