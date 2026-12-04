package users

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/route4me/route4me-go-sdk"
)

// TeamFileUploadResponse retains the upload's HTTP status, headers and body.
// The OpenAPI schema describes a string; the published cURL response is an
// object with job and file fields. Body preserves either representation.
type TeamFileUploadResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

type teamFileError struct{ cause error }

func (err *teamFileError) Error() string { return "users: team file upload failed" }
func (err *teamFileError) Unwrap() error { return err.cause }

// UploadTeamFile posts a multipart file to the v5 team service. It sends
// the basename of filename and the remaining bytes of content. The reader
// is buffered for this request and stays open. Nil tags omit the field;
// a non-nil pointer sends one literal tags field, including an empty string.
// The documented success status is 200. Other statuses return the response
// with route4me.InvalidStatusCode. A read failure retains partial response bytes.
// The method returns the upload acknowledgment without following redirects,
// downloading the file, or polling for processing to finish.
func (s *V5Service) UploadTeamFile(filename string, content io.Reader, tags *string) (*TeamFileUploadResponse, error) {
	if s.Client.APIKey == "" || content == nil {
		return nil, errors.New("users: an API key and team file reader are required")
	}
	filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if filename == "." || filename == ".." || filename == "/" || strings.ContainsAny(filename, "\r\n\x00") {
		return nil, errors.New("users: a team filename is required")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("upload_file", filename)
	if err != nil {
		return nil, &teamFileError{cause: err}
	}
	if _, err := io.Copy(part, content); err != nil {
		return nil, &teamFileError{cause: err}
	}
	if tags != nil {
		if err := writer.WriteField("tags", *tags); err != nil {
			return nil, &teamFileError{cause: err}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, &teamFileError{cause: err}
	}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/api/v5.0/team/files", &body)
	if err != nil {
		return nil, &teamFileError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &teamFileError{cause: err}
	}
	defer response.Body.Close()
	result := &TeamFileUploadResponse{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &teamFileError{cause: err}
	}
	if response.StatusCode != http.StatusOK {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
