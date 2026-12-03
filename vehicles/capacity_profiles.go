package vehicles

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

const capacityProfilesEndpoint = "/api/v5.0/vehicle-capacity-profiles"

// CapacityProfileParams contains writable v5 capacity profile fields. Nil
// pointers omit fields; non-nil pointers preserve explicit zero and empty
// values. Unit keys use the singular spelling in the .NET and cURL contracts.
type CapacityProfileParams struct {
	RootMemberID   *int64   `json:"root_member_id,omitempty"`
	Name           *string  `json:"name,omitempty"`
	MaxVolume      *float64 `json:"max_volume,omitempty"`
	MaxWeight      *float64 `json:"max_weight,omitempty"`
	MaxItemsNumber *int64   `json:"max_items_number,omitempty"`
	MaxRevenue     *float64 `json:"max_revenue,omitempty"`
	MaxVolumeUnit  *string  `json:"max_volume_unit,omitempty"`
	MaxWeightUnit  *string  `json:"max_weight_unit,omitempty"`
}

// CapacityProfile is a v5 vehicle capacity profile. Its ID retains exact numeric
// text, including when the server quotes the number. Timestamps may be null.
type CapacityProfile struct {
	CapacityProfileParams
	ID        json.Number `json:"vehicle_capacity_profile_id"`
	CreatedAt *string     `json:"created_at,omitempty"`
	UpdatedAt *string     `json:"updated_at,omitempty"`
	DeletedAt *string     `json:"deleted_at,omitempty"`
}

type capacityProfileResponse struct {
	profile *CapacityProfile
}

// The standalone schema and .NET response wrap the resource in data. The
// OpenAPI schema also describes a bare resource and plural unit aliases.
func (response *capacityProfileResponse) UnmarshalJSON(body []byte) error {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	if envelope.Data != nil {
		body = envelope.Data
	}
	var decoded struct {
		CapacityProfile
		MaxVolumeUnits *string `json:"max_volume_units"`
		MaxWeightUnits *string `json:"max_weight_units"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}
	if decoded.ID == "" {
		return errors.New("vehicles: response contains no capacity profile ID")
	}
	if decoded.MaxVolumeUnit == nil {
		decoded.MaxVolumeUnit = decoded.MaxVolumeUnits
	}
	if decoded.MaxWeightUnit == nil {
		decoded.MaxWeightUnit = decoded.MaxWeightUnits
	}
	response.profile = &decoded.CapacityProfile
	return nil
}

// UpdateCapacityProfile patches one vehicle capacity profile and returns its
// updated resource. The ID is sent only in the path; the input is not mutated.
// Both documented bare and data-wrapped responses are accepted. Non-null
// singular unit fields take precedence over plural aliases in a response.
func (s *V5Service) UpdateCapacityProfile(id int64, profile *CapacityProfileParams) (*CapacityProfile, error) {
	if id <= 0 {
		return nil, errors.New("vehicles: capacity profile ID must be positive")
	}
	if profile == nil {
		return nil, errors.New("vehicles: capacity profile fields are required")
	}
	endpoint := capacityProfilesEndpoint + "/" + strconv.FormatInt(id, 10)
	response := &capacityProfileResponse{}
	if err := s.vehicleRequest(http.MethodPatch, endpoint, profile, response); err != nil {
		return nil, err
	}
	return response.profile, nil
}

// CreateCapacityProfile creates a profile from the supplied non-nil fields.
func (s *V5Service) CreateCapacityProfile(profile *CapacityProfileParams) (*CapacityProfile, error) {
	if profile == nil {
		return nil, errors.New("vehicles: capacity profile fields are required")
	}
	response := &capacityProfileResponse{}
	if err := s.vehicleRequest(http.MethodPost, capacityProfilesEndpoint, profile, response); err != nil {
		return nil, err
	}
	return response.profile, nil
}

// GetCapacityProfile retrieves one capacity profile by its numeric identifier.
func (s *V5Service) GetCapacityProfile(id int64) (*CapacityProfile, error) {
	return s.capacityProfileByID(http.MethodGet, id, nil)
}

// DeleteCapacityProfile removes a profile and returns the deleted resource.
func (s *V5Service) DeleteCapacityProfile(id int64) (*CapacityProfile, error) {
	return s.capacityProfileByID(http.MethodDelete, id, &struct{}{})
}

func (s *V5Service) capacityProfileByID(method string, id int64, input interface{}) (*CapacityProfile, error) {
	if id <= 0 {
		return nil, errors.New("vehicles: capacity profile ID must be positive")
	}
	response := &capacityProfileResponse{}
	if err := s.vehicleRequest(method, capacityProfilesEndpoint+"/"+strconv.FormatInt(id, 10), input, response); err != nil {
		return nil, err
	}
	return response.profile, nil
}

// CapacityProfileQuery selects pagination, text search and ordered sorting.
// Non-nil pointers send explicit zero/false/empty values. SearchQuery is sent
// as a JSON filters object; OrderBy uses indexed query parameters.
type CapacityProfileQuery struct {
	MergePages  *bool
	Page        *uint
	PerPage     *uint
	SearchQuery *string
	OrderBy     []V5VehicleSort
}

// CapacityProfileLinks retains nullable pagination URLs. Pref preserves the
// alternative previous-page key published in the OpenAPI schema.
type CapacityProfileLinks struct {
	First *string `json:"first"`
	Last  *string `json:"last"`
	Prev  *string `json:"prev"`
	Pref  *string `json:"pref"`
	Next  *string `json:"next"`
}

// CapacityProfileMeta retains the pagination metadata returned by the API.
type CapacityProfileMeta struct {
	CurrentPage *int64 `json:"current_page"`
	From        *int64 `json:"from"`
	LastPage    *int64 `json:"last_page"`
	Path        string `json:"path"`
	PerPage     *int64 `json:"per_page"`
	To          *int64 `json:"to"`
	Total       *int64 `json:"total"`
}

// CapacityProfileList contains one list response and its pagination metadata.
type CapacityProfileList struct {
	Data  []CapacityProfile      `json:"data"`
	Links *CapacityProfileLinks `json:"links"`
	Meta  *CapacityProfileMeta   `json:"meta"`
}

// UnmarshalJSON applies the same documented resource decoding to list entries
// as to get/create/update/delete responses, including unit spelling aliases.
func (result *CapacityProfileList) UnmarshalJSON(body []byte) error {
	var response struct {
		Data  *[]capacityProfileResponse `json:"data"`
		Links *CapacityProfileLinks      `json:"links"`
		Meta  *CapacityProfileMeta       `json:"meta"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return err
	}
	if response.Data == nil {
		return errors.New("vehicles: response contains no capacity profile list")
	}
	data := make([]CapacityProfile, len(*response.Data))
	for i, item := range *response.Data {
		data[i] = *item.profile
	}
	*result = CapacityProfileList{Data: data, Links: response.Links, Meta: response.Meta}
	return nil
}

// ListCapacityProfiles retrieves one response without following pagination
// links. MergePages asks the server to combine pages when explicitly enabled.
func (s *V5Service) ListCapacityProfiles(query *CapacityProfileQuery) (*CapacityProfileList, error) {
	endpoint := capacityProfilesEndpoint
	var input interface{}
	if query != nil {
		request := &struct {
			MergePages string `http:"merge_pages"`
			Page       *uint  `http:"page"`
			PerPage    *uint  `http:"per_page"`
			Filters    string `http:"filters"`
		}{Page: query.Page, PerPage: query.PerPage}
		if query.MergePages != nil {
			request.MergePages = strconv.FormatBool(*query.MergePages)
		}
		if query.SearchQuery != nil {
			filters, err := json.Marshal(struct {
				SearchQuery string `json:"search_query"`
			}{SearchQuery: *query.SearchQuery})
			if err != nil {
				return nil, err
			}
			request.Filters = string(filters)
		}
		if len(query.OrderBy) != 0 {
			orderBy := url.Values{}
			for i, order := range query.OrderBy {
				index := strconv.Itoa(i)
				orderBy.Set("order_by["+index+"][0]", order.Field)
				orderBy.Set("order_by["+index+"][1]", order.Direction)
			}
			endpoint += "?" + orderBy.Encode()
		}
		input = request
	}
	response := &CapacityProfileList{}
	if err := s.vehicleRequest(http.MethodGet, endpoint, input, response); err != nil {
		return nil, err
	}
	return response, nil
}
