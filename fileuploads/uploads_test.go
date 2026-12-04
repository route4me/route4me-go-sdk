package fileuploads_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/fileuploads"
)

const mappingBody = ` {"arrValidCSVColumns ":["ADDRESS","CITY"],"arrIgnoreCSVColumns":[],"future":{"precise":9007199254740993,"enabled":false,"nullable":null}} `

type trackedBody struct {
	io.Reader
	closed int
}

func (body *trackedBody) Close() error { body.closed++; return nil }

type fixture struct {
	method, host, path, filename, payload, contentType string
	query                                              url.Values
	status                                             int
	header                                             http.Header
	body                                               *trackedBody
	calls                                              int
	err                                                error
	beforeRead                                         func()
}

func (f *fixture) RoundTrip(request *http.Request) (*http.Response, error) {
	f.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if f.calls != 1 || request.Method != f.method || request.URL.Scheme != "https" || request.URL.Host != f.host || request.URL.EscapedPath() != f.path || !reflect.DeepEqual(request.URL.Query(), f.query) || request.GetBody != nil || request.Header.Get("Accept") != "" {
		return nil, errors.New("unexpected synthetic upload request")
	}
	if f.beforeRead != nil {
		f.beforeRead()
	}
	if f.filename != "" {
		mediaType, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" || request.Body == nil {
			return nil, errors.New("invalid multipart content type")
		}
		reader := multipart.NewReader(request.Body, params["boundary"])
		part, err := reader.NextPart()
		if err != nil || part.FormName() != "strFilename" || part.FileName() != f.filename {
			return nil, errors.New("invalid multipart file field")
		}
		data, err := io.ReadAll(part)
		if err != nil || string(data) != f.payload {
			return nil, errors.New("file bytes changed")
		}
		if _, err := reader.NextPart(); err != io.EOF {
			return nil, errors.New("unexpected extra multipart field")
		}
	} else {
		if request.Header.Get("Content-Type") != f.contentType {
			return nil, errors.New("unexpected upload content type")
		}
		var data []byte
		if request.Body != nil {
			var err error
			data, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		if string(data) != f.payload || request.ContentLength != int64(len(f.payload)) || f.method == "GET" && request.Body != nil {
			return nil, errors.New("unexpected raw upload body")
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Header: f.header, Body: f.body, Request: request}, nil
}

func newFixture(base, method, path, response string) (*fileuploads.Service, *fixture) {
	service := fileuploads.NewService("synthetic & key")
	host := "api.route4me.com"
	if base != "" {
		service = fileuploads.NewServiceWithOptions("synthetic & key", 19*time.Second, base)
		host = "example.invalid"
	}
	f := &fixture{method: method, host: host, path: path, status: 200,
		query:  url.Values{"api_key": {"synthetic & key"}},
		header: http.Header{"Content-Type": {"application/octet-stream"}, "Location": {"https://example.invalid/never-follow"}},
		body:   &trackedBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = f
	return service, f
}

var operations = []struct {
	name, method, endpoint string
	file, mapping          bool
	call                   func(*fileuploads.Service, io.Reader, json.RawMessage) (*fileuploads.Response, error)
}{
	{"preview", "GET", "/actions/upload/csv-xls-preview.php", false, false, func(s *fileuploads.Service, _ io.Reader, _ json.RawMessage) (*fileuploads.Response, error) {
		return s.Preview("id & /?雪", "xml & raw")
	}},
	{"upload", "POST", "/actions/upload/upload.php", true, false, func(s *fileuploads.Service, r io.Reader, _ json.RawMessage) (*fileuploads.Response, error) {
		return s.Upload(`local\folder/file.csv`, r, "xml & raw")
	}},
	{"geocode file", "POST", "/actions/upload/csv-xls-geocode.php", true, false, func(s *fileuploads.Service, r io.Reader, _ json.RawMessage) (*fileuploads.Response, error) {
		return s.UploadForGeocoding("id & /?雪", `local\folder/file.csv`, r)
	}},
	{"geocode mapping", "POST", "/actions/upload/csv-xls-geocode.php", false, true, func(s *fileuploads.Service, _ io.Reader, mapping json.RawMessage) (*fileuploads.Response, error) {
		return s.GeocodeUploaded("id & /?雪", mapping)
	}},
}

func operationFixture(index int, base, response string) (*fileuploads.Service, *fixture) {
	operation := operations[index]
	path := operation.endpoint
	if base != "" {
		path = "/custom" + path
	}
	service, f := newFixture(base, operation.method, path, response)
	if index == 0 || index == 1 {
		f.query.Set("format", "xml & raw")
	}
	if index != 1 {
		f.query.Set("strUploadID", "id & /?雪")
	}
	if operation.file {
		f.filename, f.payload = "file.csv", "payload\x00\xff"
	}
	if operation.mapping {
		f.payload, f.contentType = mappingBody, "application/json"
	}
	return service, f
}

type inputReader struct {
	*strings.Reader
	closed, seeks int
}

func (r *inputReader) Close() error { r.closed++; return nil }
func (r *inputReader) Seek(offset int64, whence int) (int64, error) {
	r.seeks++
	return r.Reader.Seek(offset, whence)
}

func TestFileUploadsRequests(t *testing.T) {
	for index, operation := range operations {
		for _, base := range []string{"", "https://example.invalid/custom"} {
			service, f := operationFixture(index, base, "raw response\x00\xff")
			input := &inputReader{Reader: strings.NewReader("skip" + "payload\x00\xff")}
			_, _ = input.Reader.Read(make([]byte, 4))
			client, timeout := service.Client.Client, service.Client.Client.Timeout
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			mapping := json.RawMessage(mappingBody)
			result, err := operation.call(service, input, mapping)
			if err != nil || result == nil || string(result.Body) != "raw response\x00\xff" || result.StatusCode != 200 || f.calls != 1 || f.body.closed != 1 || input.closed != 0 || input.seeks != 0 || string(mapping) != mappingBody {
				t.Fatalf("%s request or ownership changed: %v", operation.name, err)
			}
			if client != service.Client.Client || client.Transport != f || client.Timeout != timeout || redirects != 0 {
				t.Fatal("configured client changed")
			}
			_ = client.CheckRedirect(nil, nil)
			if redirects != 1 {
				t.Fatal("caller redirect policy changed")
			}
			result.Header.Set("Content-Type", "changed")
			if f.header.Get("Content-Type") != "application/octet-stream" {
				t.Fatal("result shares response headers")
			}
		}
	}
	service, f := operationFixture(3, "", `{}`)
	mapping := json.RawMessage(mappingBody)
	f.beforeRead = func() {
		for i := range mapping {
			mapping[i] = 'X'
		}
	}
	if _, err := service.GeocodeUploaded("id & /?雪", mapping); err != nil {
		t.Fatal("mapping retained caller storage")
	}
}

func TestFileUploadsResponseFormats(t *testing.T) {
	for index, operation := range operations {
		for _, body := range []string{"", "not JSON\x00\xff", `<preview><row/></preview>`, `{"status":false,"upload_id":"synthetic","unknown":9007199254740993}`} {
			for _, status := range []int{200, 201, 202, 204} {
				service, f := operationFixture(index, "", body)
				f.status = status
				result, err := operation.call(service, strings.NewReader("payload\x00\xff"), json.RawMessage(mappingBody))
				if err != nil || result == nil || result.StatusCode != status || !bytes.Equal(result.Body, []byte(body)) || f.body.closed != 1 {
					t.Fatalf("%s raw response changed: %v", operation.name, err)
				}
			}
		}
	}
}

type readFailure struct{ err error }

func (r readFailure) Read([]byte) (int, error) { return 0, r.err }

func TestFileUploadsErrors(t *testing.T) {
	for index, operation := range operations {
		for _, status := range []int{302, 307, 308, 400, 404, 500} {
			service, f := operationFixture(index, "", "synthetic error\x00")
			f.status = status
			redirects := 0
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			result, err := operation.call(service, strings.NewReader("payload\x00\xff"), json.RawMessage(mappingBody))
			if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != status || string(result.Body) != "synthetic error\x00" || f.calls != 1 || f.body.closed != 1 || redirects != 0 {
				t.Fatal("HTTP error or redirect refusal changed")
			}
		}
		for _, status := range []int{200, 201, 500} {
			service, f := operationFixture(index, "", "partial\x00")
			f.status = status
			f.body.Reader = io.MultiReader(f.body.Reader, readFailure{io.ErrUnexpectedEOF})
			result, err := operation.call(service, strings.NewReader("payload\x00\xff"), json.RawMessage(mappingBody))
			if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || result == nil || string(result.Body) != "partial\x00" || result.StatusCode != status || f.body.closed != 1 {
				t.Fatal("partial response or read error precedence changed")
			}
		}
		service, f := operationFixture(index, "", "")
		f.err = context.DeadlineExceeded
		result, err := operation.call(service, strings.NewReader("payload\x00\xff"), json.RawMessage(mappingBody))
		var timeout interface{ Timeout() bool }
		if result != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") || f.calls != 1 {
			t.Fatal("safe transport error changed")
		}
		if operation.file {
			service, f := operationFixture(index, "", "")
			result, err := operation.call(service, readFailure{io.ErrUnexpectedEOF}, nil)
			if result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || f.calls != 0 {
				t.Fatal("input failure reached transport")
			}
		}
	}
}

func TestFileUploadsValidation(t *testing.T) {
	service, f := newFixture("", "POST", "", "")
	for _, filename := range []string{"", ".", "..", "/", "folder\\..", "name\n.csv", "name\r.csv", "name\x00.csv"} {
		if _, err := service.Upload(filename, strings.NewReader(""), "json"); err == nil {
			t.Fatal("invalid filename accepted")
		}
		if _, err := service.UploadForGeocoding("id", filename, strings.NewReader("")); err == nil {
			t.Fatal("invalid geocoding filename accepted")
		}
	}
	if _, err := service.Upload("file", nil, "json"); err == nil {
		t.Fatal("nil file accepted")
	}
	if _, err := service.UploadForGeocoding("id", "file", nil); err == nil {
		t.Fatal("nil geocoding file accepted")
	}
	for _, body := range []json.RawMessage{nil, json.RawMessage("null"), json.RawMessage("[]"), json.RawMessage("17"), json.RawMessage("{} {}"), json.RawMessage("\u00a0{}\u00a0")} {
		if _, err := service.GeocodeUploaded("id", body); err == nil {
			t.Fatal("invalid mapping object accepted")
		}
	}
	service.Client.BaseURL = ":private-invalid"
	if _, err := service.Preview("id", "json"); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if f.calls != 0 {
		t.Fatal("invalid request reached transport")
	}
	service, f = newFixture("", "GET", "/actions/upload/csv-xls-preview.php", "")
	f.query.Set("strUploadID", "")
	f.query.Set("format", "")
	if _, err := service.Preview("", ""); err != nil {
		t.Fatal("explicit empty preview values changed")
	}
	service, f = newFixture("", "POST", "/actions/upload/upload.php", "")
	f.filename = `quoted " 雪.csv`
	f.query.Set("format", "")
	if _, err := service.Upload(`local\quoted " 雪.csv`, strings.NewReader(""), ""); err != nil {
		t.Fatal("empty file, quoted basename or format changed")
	}
	service, f = newFixture("", "POST", "/actions/upload/csv-xls-geocode.php", "")
	f.query.Set("strUploadID", "")
	f.payload, f.contentType = `{}`, "application/json"
	if _, err := service.GeocodeUploaded("", json.RawMessage(`{}`)); err != nil {
		t.Fatal("empty mapping or upload ID changed")
	}
}

func ExampleService_Upload() {
	service, f := newFixture("", "POST", "/actions/upload/upload.php", `{"status":true,"upload_id":"synthetic-upload"}`)
	f.query.Set("format", "json")
	f.filename, f.payload = "addresses.csv", "ADDRESS\nExample street\n"
	result, err := service.Upload("addresses.csv", strings.NewReader(f.payload), "json")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(result.Body))
	// Output: {"status":true,"upload_id":"synthetic-upload"}
}

func ExampleService_Preview() {
	service, f := newFixture("", "GET", "/actions/upload/csv-xls-preview.php", `{"csv_header":["ADDRESS"],"address_count":1}`)
	f.query.Set("format", "json")
	f.query.Set("strUploadID", "synthetic-upload")
	result, err := service.Preview("synthetic-upload", "json")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(result.Body))
	// Output: {"csv_header":["ADDRESS"],"address_count":1}
}

func ExampleService_UploadForGeocoding() {
	service, f := newFixture("", "POST", "/actions/upload/csv-xls-geocode.php", `{"status":true}`)
	f.query.Set("strUploadID", "synthetic-upload")
	f.filename, f.payload = "addresses.csv", "ADDRESS\nExample street\n"
	result, err := service.UploadForGeocoding("synthetic-upload", "addresses.csv", strings.NewReader(f.payload))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("HTTP status:", result.StatusCode)
	// Output: HTTP status: 200
}

func ExampleService_GeocodeUploaded() {
	service, f := newFixture("", "POST", "/actions/upload/csv-xls-geocode.php", `{"status":true}`)
	f.query.Set("strUploadID", "synthetic-upload")
	f.payload, f.contentType = `{"arrIgnoreCSVColumns":[]}`, "application/json"
	result, err := service.GeocodeUploaded("synthetic-upload", json.RawMessage(f.payload))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("HTTP status:", result.StatusCode)
	// Output: HTTP status: 200
}
