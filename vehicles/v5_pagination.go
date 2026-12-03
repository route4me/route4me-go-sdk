package vehicles

import (
	"net/http"
	"net/url"
	"strconv"
)

// V5VehicleSort selects a vehicle field and its asc or desc sort direction.
// Multiple entries are sent in order using indexed order_by query parameters.
type V5VehicleSort struct {
	Field     string
	Direction string
}

// V5VehiclePageQuery selects one page of vehicles. Nil Page and PerPage use
// server defaults; non-nil pointers send their values, including zero. Show
// accepts active, all, pending, or deleted. SearchQuery searches vehicle aliases.
type V5VehiclePageQuery struct {
	Page        *uint           `http:"page"`
	PerPage     *uint           `http:"per_page"`
	Show        string          `http:"show"`
	SearchQuery string          `http:"search_query"`
	OrderBy     []V5VehicleSort
}

// ListPaginated retrieves the results from one page of the v5 vehicle API.
// It does not fetch subsequent pages and is separate from the legacy list.
func (s *V5Service) ListPaginated(query *V5VehiclePageQuery) ([]V5Vehicle, error) {
	endpoint := v5VehiclesEndpoint + "/paginate"
	var input interface{}
	if query != nil {
		input = query
		if len(query.OrderBy) != 0 {
			orderBy := url.Values{}
			for i, order := range query.OrderBy {
				index := strconv.Itoa(i)
				orderBy.Set("order_by["+index+"][0]", order.Field)
				orderBy.Set("order_by["+index+"][1]", order.Direction)
			}
			endpoint += "?" + orderBy.Encode()
		}
	}
	var response struct {
		Results []V5Vehicle `json:"results"`
	}
	if err := s.vehicleRequest(http.MethodGet, endpoint, input, &response); err != nil {
		return nil, err
	}
	return response.Results, nil
}
