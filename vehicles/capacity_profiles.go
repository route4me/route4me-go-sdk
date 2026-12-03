package vehicles

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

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
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	if data, ok := envelope["data"]; ok {
		body = data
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
	endpoint := "/api/v5.0/vehicle-capacity-profiles/" + strconv.FormatInt(id, 10)
	response := &capacityProfileResponse{}
	if err := s.vehicleRequest(http.MethodPatch, endpoint, profile, response); err != nil {
		return nil, err
	}
	return response.profile, nil
}
