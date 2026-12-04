package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// DataTableConfig describes the capabilities and preferences of a route table.
// Raw retains the complete response, including unfamiliar top-level and nested
// settings, without converting JSON numbers to floating-point values.
type DataTableConfig struct {
	APICapabilities *DataTableCapabilities `json:"api_capabilities"`
	APIPreferences  *DataTablePreferences  `json:"api_preferences"`
	Raw             json.RawMessage        `json:"-"`
}

// DataTableCapabilities retains server order and combinations of field names.
// Nil booleans represent missing or null values separately from explicit false.
// Empty arrays remain non-nil; missing or null arrays are nil.
type DataTableCapabilities struct {
	SortableFields             []string   `json:"sortable_fields"`
	SortableFieldsCombinations [][]string `json:"sortable_fields_combinations"`
	MultiSortingEnabled        *bool      `json:"multi_sorting_enabled"`
	FilterableFields           []string   `json:"filterable_fields"`
	Search                     *bool      `json:"search"`
}

// DataTablePreferences contains optional server-side table preferences.
type DataTablePreferences struct {
	ForceServerSideSearch *bool `json:"force_server_side_search"`
	PartialLoad           *bool `json:"partial_load"`
	SimplePagination      *bool `json:"simple_pagination"`
}

// GetDataTableConfig reads /api/v5.0/routes/datatable/config without filters.
// It makes one request and does not retrieve route rows or change preferences.
func (s *V5Service) GetDataTableConfig() (*DataTableConfig, error) {
	return s.dataTableConfig("/api/v5.0/routes/datatable/config")
}

// GetDataTableFallbackConfig reads /api/v5.0/routes/fallback/datatable/config.
// It requests the fallback configuration directly, without first attempting
// the standard configuration endpoint or retrieving route rows.
func (s *V5Service) GetDataTableFallbackConfig() (*DataTableConfig, error) {
	return s.dataTableConfig("/api/v5.0/routes/fallback/datatable/config")
}

func (s *V5Service) dataTableConfig(path string) (*DataTableConfig, error) {
	var raw json.RawMessage
	if err := s.Client.Do(http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	var result *DataTableConfig
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a datatable configuration object")
	}
	result.Raw = raw
	return result, nil
}
