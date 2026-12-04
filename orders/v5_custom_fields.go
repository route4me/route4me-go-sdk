package orders

import "net/http"

// GetCustomFields lists numeric-ID definitions from the v5
// /api/v5.0/order-custom-user-fields endpoint. It unwraps the data array and
// retains response order, exact numeric IDs and raw type-specific metadata.
// An empty data array remains non-nil; missing or null data returns nil.
// This endpoint is separate from the UUID-based orders-platform field API.
func (s *V5Service) GetCustomFields() ([]CustomField, error) {
	var response struct {
		Data []CustomField `json:"data"`
	}
	if err := s.Client.Do(http.MethodGet, "/api/v5.0/order-custom-user-fields", nil, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}
