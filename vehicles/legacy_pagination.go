package vehicles

import (
	"encoding/json"
	"errors"
	"net/http"
)

// VehicleOffsetQuery selects a window from the legacy view_vehicles.php list.
// Nil pointers omit the parameters; non-nil pointers send their exact values.
type VehicleOffsetQuery struct {
	Offset *int64 `http:"offset"`
	Limit  *int64 `http:"limit"`
}

// GetVehiclesPage reads the offset/limit variant of GetVehicles. The published
// C client uses https://www.route4me.com with /api/vehicles/view_vehicles.php.
// This method keeps the caller's configured Client and makes only one request.
func (s *Service) GetVehiclesPage(query *VehicleOffsetQuery) ([]Vehicle, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	result := []Vehicle{}
	if err := s.Client.Do(http.MethodGet, viewVehiclesEndpoint, input, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// LegacyVehiclePageQuery selects a page from the legacy modules vehicle list.
// Nil pointers leave page sizing to the server. PerPage is sent as perPage,
// matching the published legacy query spelling, rather than the v5 per_page.
type LegacyVehiclePageQuery struct {
	Page    *int64
	PerPage *int64
}

// LegacyVehiclePage retains one legacy modules response. Data contains ordered
// raw vehicle objects so mixed legacy field types and unknown fields are kept.
// Numeric metadata retains exact values; missing or null values are nil.
// Raw preserves the JSON object, including unfamiliar top-level fields.
type LegacyVehiclePage struct {
	CurrentPage  *json.Number      `json:"current_page"`
	Data         []json.RawMessage `json:"data"`
	FirstPageURL *string           `json:"first_page_url"`
	From         *json.Number      `json:"from"`
	LastPage     *json.Number      `json:"last_page"`
	LastPageURL  *string           `json:"last_page_url"`
	NextPageURL  *string           `json:"next_page_url"`
	Path         *string           `json:"path"`
	PerPage      *json.Number      `json:"per_page"`
	PrevPageURL  *string           `json:"prev_page_url"`
	To           *json.Number      `json:"to"`
	Total        *json.Number      `json:"total"`
	Raw          json.RawMessage   `json:"-"`
}

// ListPaginated reads /api/vehicles with with_pagination=true. Configure Client's
// base URL as https://wh.route4me.com/modules for the published legacy endpoint.
// Unlike V5Service.ListPaginated, this uses the non-v5 modules path and retains
// pagination metadata. It never probes another host or follows pagination links.
func (s *Service) ListPaginated(query *LegacyVehiclePageQuery) (*LegacyVehiclePage, error) {
	input := struct {
		WithPagination string `http:"with_pagination"`
		Page           *int64 `http:"page"`
		PerPage        *int64 `http:"perPage"`
	}{WithPagination: "true"}
	if query != nil {
		input.Page, input.PerPage = query.Page, query.PerPage
	}
	var raw json.RawMessage
	if err := s.Client.Do(http.MethodGet, "/api/vehicles", &input, &raw); err != nil {
		return nil, err
	}
	var result *LegacyVehiclePage
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("vehicles: expected a legacy vehicle page object")
	}
	result.Raw = raw
	return result, nil
}
