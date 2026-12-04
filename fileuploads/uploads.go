// Package fileuploads provides the published legacy file-upload, preview and
// file-geocoding requests. These are distinct from team-file storage and do not
// create routes, import contacts or poll for processing to finish.
package fileuploads

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published host for the file-upload actions.
const BaseURL = "https://api.route4me.com"
const uploadEndpoint = "/actions/upload/upload.php"
const previewEndpoint = "/actions/upload/csv-xls-preview.php"
const geocodeEndpoint = "/actions/upload/csv-xls-geocode.php"

// Service accesses file-upload actions using the configured client.
type Service struct {
	Client *route4me.Client
}

// NewService selects the published host and default timeout without requests.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom base URL and timeout without requests.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Response retains the HTTP status, independent headers and unmodified bytes.
// The response format is caller-selected for Upload and Preview, so JSON is not
// assumed. An HTTP error returns this response with route4me.InvalidStatusCode;
// a body-read error retains partial bytes and its original cause.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Preview retrieves the published GET preview using strUploadID and format.
// Both strings are sent literally, including empty strings; the API validates
// their semantics. No upload or follow-up request is performed.
func (s *Service) Preview(uploadID, format string) (*Response, error) {
	query := url.Values{"strUploadID": {uploadID}, "format": {format}}
	return s.request(http.MethodGet, previewEndpoint, query, nil, "")
}

// Upload sends one strFilename multipart file and the caller's format query.
// Only the filename's basename is transmitted. Content is buffered from its
// current position, without seeking, opening a path or closing the reader.
// The response identifies the upload; this method performs no import.
func (s *Service) Upload(filename string, content io.Reader, format string) (*Response, error) {
	return s.upload(uploadEndpoint, url.Values{"format": {format}}, filename, content)
}

// UploadForGeocoding sends strUploadID in the query and one strFilename
// multipart file, as in the published Python/cURL file-geocoding variant.
// Reader and filename handling match Upload. No format is implicitly added.
func (s *Service) UploadForGeocoding(uploadID, filename string, content io.Reader) (*Response, error) {
	return s.upload(geocodeEndpoint, url.Values{"strUploadID": {uploadID}}, filename, content)
}

// GeocodeUploaded submits the separate cURL JSON column-mapping variant for an
// existing upload. Mapping is an object whose field names, types and bytes are
// retained exactly. The cURL fixture's "arrValidCSVColumns " key has a trailing
// space; no key spelling is corrected here. The API validates field semantics.
// This method does not infer column names or upload another file.
func (s *Service) GeocodeUploaded(uploadID string, mapping json.RawMessage) (*Response, error) {
	trimmed := bytes.TrimSpace(mapping)
	if !json.Valid(mapping) || len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("fileuploads: a column-mapping object is required")
	}
	body := append([]byte(nil), mapping...)
	return s.request(http.MethodPost, geocodeEndpoint, url.Values{"strUploadID": {uploadID}}, bytes.NewReader(body), "application/json")
}

func (s *Service) upload(endpoint string, query url.Values, filename string, content io.Reader) (*Response, error) {
	if content == nil || filename == "" || strings.ContainsAny(filename, "\r\n\x00") {
		return nil, errors.New("fileuploads: a filename and content reader are required")
	}
	filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if filename == "." || filename == ".." || filename == "/" {
		return nil, errors.New("fileuploads: filename must name a file")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("strFilename", filename)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	if _, err := io.Copy(part, content); err != nil {
		return nil, &requestError{cause: err}
	}
	if err := writer.Close(); err != nil {
		return nil, &requestError{cause: err}
	}
	return s.request(http.MethodPost, endpoint, query, &body, writer.FormDataContentType())
}

type requestError struct{ cause error }

func (err *requestError) Error() string { return "fileuploads: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *Service) request(method, endpoint string, query url.Values, body io.Reader, contentType string) (*Response, error) {
	request, err := http.NewRequest(method, s.Client.BaseURL+endpoint, body)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	if len(query) != 0 {
		request.URL.RawQuery += "&" + query.Encode()
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	defer response.Body.Close()
	result := &Response{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &requestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
