package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/utils"
)

type noteFileRequestError struct{ cause error }

func (err *noteFileRequestError) Error() string { return "routing: note attachment request failed" }
func (err *noteFileRequestError) Unwrap() error { return err.cause }

// NoteAttachment supplies a filename and a reader positioned at the start of
// the content to upload. The caller retains ownership of the reader.
type NoteAttachment struct {
	Filename string
	Reader   io.Reader
}

var errNoteFileRequired = errors.New("routing: note query, filename and attachment reader are required")

// AddAddressNoteWithFile adds an attachment using the strFilename multipart
// field. The reader is consumed from its current position and buffered for this
// request; it is never sought or closed. The caller retains ownership. Only the
// basename of filename is transmitted; no local file is opened by this method.
// Query fields, coordinate formatting/zero omission, the unclassified activity
// default and empty-text omission match AddAddressNote. Coordinates are the
// caller-supplied dev_lat/dev_lng device-position fields, not a separate spatial
// payload. Custom note types are not included.
// Use AddAddressNoteWithOptions with an attachment to send a zero coordinate.
// The configured host, timeout and transport are retained. Redirects are
// refused for this upload, without changing the caller's HTTP client or retrying.
func (s *Service) AddAddressNoteWithFile(query *NoteQuery, noteContents, filename string, attachment io.Reader) (*Note, error) {
	if query == nil {
		return nil, errNoteFileRequired
	}
	options := query.noteOptions()
	options.Attachment = &NoteAttachment{Filename: filename, Reader: attachment}
	return s.AddAddressNoteWithOptions(options, noteContents)
}

func (s *Service) addAddressNoteWithFile(note *addAddressNoteRequest, filename string, attachment io.Reader) (*Note, error) {
	if attachment == nil || filename == "" || strings.ContainsAny(filename, "\r\n") {
		return nil, errNoteFileRequired
	}
	filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if filename == "." || filename == ".." || filename == "/" {
		return nil, errors.New("routing: attachment filename must name a file")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("strUpdateType", note.UpdateType); err != nil {
		return nil, err
	}
	if note.NoteContents != "" {
		if err := writer.WriteField("strNoteContents", note.NoteContents); err != nil {
			return nil, err
		}
	}
	part, err := writer.CreateFormFile("strFilename", filename)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, attachment); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+notesEndpoint, &body)
	if err != nil {
		return nil, &noteFileRequestError{cause: err}
	}
	params := utils.StructToURLValues("http", note)
	params.Add("api_key", s.Client.APIKey)
	params.Add("format", "json")
	request.URL.RawQuery = params.Encode()
	request.Header.Set("Content-Type", writer.FormDataContentType())
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &noteFileRequestError{cause: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		var failure route4me.ErrorResponse
		if json.Unmarshal(data, &failure) == nil && len(failure.Errors) != 0 {
			return nil, errors.New(strings.Join(failure.Errors, ","))
		}
		return nil, route4me.InvalidStatusCode
	}
	var result addAddressNoteResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	// Preserve AddAddressNote's treatment of status and absent note fields.
	return result.Note, nil
}
