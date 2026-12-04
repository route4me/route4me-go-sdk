package addressbook

import (
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk"
)

// ExportResult retains an export response without interpreting its body as a
// file or a completion flag. HTTP 202 acknowledges a queued job. Location and
// JobID preserve the Location and X-job-id headers; Body owns the response bytes.
type ExportResult struct {
	StatusCode int
	Location   string
	JobID      string
	Body       []byte
}

// ExportOptions supplies the optional query parameters documented for contact
// and selected-area exports. Nil fields are omitted; a non-nil Filename retains
// an empty name. Extension accepts csv (the API default), tsv, xls or xlsx.
type ExportOptions struct {
	Filename  *string
	Extension *string
}

// AreaExportFilter adds the filename-in-filter form used by the reference SDKs
// to the existing area selection. Filename is independent of ExportOptions'
// query filename; choose the form required by the API you use. The SDK does not
// infer precedence if both are supplied. Existing deletion filters are unchanged.
type AreaExportFilter struct {
	AreaFilter
	Filename *string `json:"filename,omitempty"`
}

// ExportByAreaIDs exports contacts in the selected string territory IDs. It
// sends territory_ids and filename in the JSON body, preserving their values
// and the order and duplicates of IDs. At least one territory ID is required.
// The response may be immediate (200) or queued (202); no job is polled or fetched.
func (s *V5Service) ExportByAreaIDs(territoryIDs []string, filename string) (*ExportResult, error) {
	if len(territoryIDs) == 0 {
		return nil, errors.New("addressbook: at least one territory ID is required")
	}
	request := &struct {
		TerritoryIDs []string `json:"territory_ids"`
		Filename     string   `json:"filename"`
	}{TerritoryIDs: territoryIDs, Filename: filename}
	return s.exportRequest(v5AddressesEndpoint+"/export-by-area-ids", request)
}

// ExportByAreas exports contacts selected by circles, polygons or rectangles.
// The filter is sent in JSON; options are query parameters. At least one area
// is required. It preserves 200/202 responses without polling or fetching the
// returned job Location, and uses the caller's configured client and timeout.
func (s *V5Service) ExportByAreas(filter *AreaExportFilter, options *ExportOptions) (*ExportResult, error) {
	if filter == nil || len(filter.SelectedAreas) == 0 {
		return nil, errors.New("addressbook: at least one selected area is required")
	}
	request := &struct {
		Filter    *AreaExportFilter `json:"filter"`
		Filename  *string           `http:"filename" json:"-"`
		Extension *string           `http:"extension" json:"-"`
	}{Filter: filter}
	if options != nil {
		request.Filename = options.Filename
		request.Extension = options.Extension
	}
	return s.exportRequest(v5AddressesEndpoint+"/export-by-areas", request)
}

func (s *V5Service) exportRequest(path string, input interface{}) (*ExportResult, error) {
	body, status, headers, err := s.Client.DoNoDecodeWithHeaders(http.MethodPost, path, input)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusAccepted {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	return &ExportResult{
		StatusCode: status, Location: headers.Get("Location"), JobID: headers.Get("X-job-id"), Body: body,
	}, nil
}
