package route4me

import (
	"bufio"
	"bytes"
	"io/ioutil"
	"net/http"
	"strings"
	"testing"
)

type inspectBodyTransport func(*http.Request)

func (inspect inspectBodyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	inspect(r)
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func sendBodyRequest(t *testing.T, method string, input interface{}, inspect inspectBodyTransport) {
	t.Helper()
	client := NewClientWithOptions("", DefaultTimeout, "https://example.invalid")
	client.Client.Transport = inspect
	if _, err := client.DoNoDecode(method, "/body", input); err != nil {
		t.Fatal(err)
	}
}

func TestRequestBodyJSON(t *testing.T) {
	for _, value := range []string{"x", strings.Repeat("x", 1024)} {
		input := &struct {
			Label string `json:"label"`
		}{value}
		sendBodyRequest(t, http.MethodPost, input, func(r *http.Request) {
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q", got)
			}
			want := `{"label":"` + value + `"}` + "\n"
			body, err := ioutil.ReadAll(r.Body)
			if err != nil || string(body) != want || r.ContentLength != int64(len(want)) {
				t.Fatalf("body = %q, ContentLength = %d, err = %v", body, r.ContentLength, err)
			}
		})
	}
}

func TestRequestBodyMultipart(t *testing.T) {
	input := &struct {
		Name  string `form:"name"`
		Count int    `form:"count"`
	}{"North Route", 7}
	sendBodyRequest(t, http.MethodPost, input, func(r *http.Request) {
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Fatal(err)
		}
		defer r.MultipartForm.RemoveAll()
		fields := r.MultipartForm.Value
		if len(fields) != 2 || len(fields["name"]) != 1 || fields["name"][0] != "North Route" ||
			len(fields["count"]) != 1 || fields["count"][0] != "7" {
			t.Fatalf("unexpected form fields: %v", fields)
		}
	})
}

func TestRequestWithoutBody(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodOptions, http.MethodDelete} {
		sendBodyRequest(t, method, nil, func(r *http.Request) {
			if r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				t.Errorf("%s unexpectedly has a body or content type", method)
			}
			var wire bytes.Buffer
			if err := r.Write(&wire); err != nil {
				t.Fatal(err)
			}
			written, err := http.ReadRequest(bufio.NewReader(&wire))
			if err != nil {
				t.Fatal(err)
			}
			defer written.Body.Close()
			if _, present := written.Header["Content-Length"]; present {
				t.Errorf("%s unexpectedly sends Content-Length", method)
			}
			if len(written.TransferEncoding) != 0 {
				t.Errorf("%s unexpectedly sends Transfer-Encoding: %v", method, written.TransferEncoding)
			}
			body, err := ioutil.ReadAll(written.Body)
			if err != nil || len(body) != 0 {
				t.Errorf("%s wire body = %q, err = %v", method, body, err)
			}
		})
	}
}

func TestNilWritePayload(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch} {
		sendBodyRequest(t, method, nil, func(r *http.Request) {
			if r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				t.Fatalf("%s nil input produced a request body", method)
			}
		})
		sendBodyRequest(t, method, &struct{}{}, func(r *http.Request) {
			defer r.Body.Close()
			data, err := ioutil.ReadAll(r.Body)
			if err != nil || string(data) != "{}\n" || r.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("%s empty struct = %q, err = %v", method, data, err)
			}
		})
	}
}
