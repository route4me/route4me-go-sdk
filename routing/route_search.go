package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// GetRoutesByFilter reads one page from POST /api/v5.1/routes. Pass a JSON object
// containing the filters, order_by, timezone, page and per_page fields needed
// for the search. Use filters.schedule_date for a scheduled date range or
// filters.created_date for a creation date range. Search and pagination fields
// are sent in the body, including explicit zero, null and empty values.
// Rows and pagination metadata are preserved. The caller selects the next page.
func (s *V5Service) GetRoutesByFilter(request json.RawMessage) (*RouteListPage, error) {
	raw, err := s.postRouteSearch("/api/v5.1/routes", request)
	if err != nil {
		return nil, err
	}
	return decodeRouteListPage(raw)
}

// GetFallbackDataTable posts a JSON object to /api/v5.0/routes/fallback/datatable.
// The published body fields are query, filters, directions, notes, page,
// per_page, order_by and timezone. The complete JSON result is returned.
func (s *V5Service) GetFallbackDataTable(request json.RawMessage) (json.RawMessage, error) {
	raw, err := s.postRouteSearch("/api/v5.0/routes/fallback/datatable", request)
	if err != nil {
		return nil, err
	}
	if !json.Valid(raw) {
		return nil, errors.New("routing: invalid route datatable response JSON")
	}
	return raw, nil
}

func (s *V5Service) postRouteSearch(path string, request json.RawMessage) ([]byte, error) {
	if !isJSONObject(request) {
		return nil, errors.New("routing: expected a route search request object")
	}
	// A custom transport can retain the request after RoundTrip returns.
	return s.v5JSONRequest(http.MethodPost, path, nil, append([]byte(nil), request...))
}
