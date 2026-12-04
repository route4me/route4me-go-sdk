package addressbook

import (
	"errors"
	"net/http"
)

// ContactExportRequest supplies the JSON body for an address-book export.
// Nil IDs are omitted; a non-nil empty slice sends an empty array. The server
// determines the meaning of omitted or empty IDs; neither is assumed to export
// all contacts. Filename is optional, and a non-nil pointer retains an empty name.
type ContactExportRequest struct {
	IDs      []int64
	Filename *string
}

// Export submits an explicit export request to POST /addresses/export. The
// request must be non-nil. Options supply query parameters independently of the
// JSON filename; the SDK does not infer precedence when both names are supplied.
// An explicit extension must be csv, tsv, xls or xlsx.
//
// A 202 response acknowledges a queued job; a 200 response is retained as sent.
// No redirect, job status or file Location is followed. The configured client's
// transport, timeout and other settings are retained without changing the client.
func (s *V5Service) Export(data *ContactExportRequest, options *ExportOptions) (*ExportResult, error) {
	if data == nil {
		return nil, errors.New("addressbook: export request is required")
	}
	if options != nil && options.Extension != nil {
		switch *options.Extension {
		case "csv", "tsv", "xls", "xlsx":
		default:
			return nil, errors.New("addressbook: unsupported export extension")
		}
	}
	request := &struct {
		IDs           *[]int64 `json:"ids,omitempty"`
		Filename      *string  `json:"filename,omitempty"`
		QueryFilename *string  `http:"filename" json:"-"`
		Extension     *string  `http:"extension" json:"-"`
	}{Filename: data.Filename}
	if data.IDs != nil {
		request.IDs = &data.IDs
	}
	if options != nil {
		request.QueryFilename = options.Filename
		request.Extension = options.Extension
	}
	// Keep redirects observable instead of downloading a resource from Location.
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	client.Client = &httpClient
	service := *s
	service.Client = &client
	return service.exportRequest(v5AddressesEndpoint+"/export", request)
}

// ExportByIDs submits an export for explicitly selected numeric contact IDs.
// At least one ID is required; their order, duplicates and precision are retained.
// Filename is an optional JSON field, while options configure query parameters.
// The result has the same acknowledgement and no-follow behavior as Export.
func (s *V5Service) ExportByIDs(ids []int64, filename *string, options *ExportOptions) (*ExportResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("addressbook: at least one contact ID is required")
	}
	return s.Export(&ContactExportRequest{IDs: ids, Filename: filename}, options)
}
