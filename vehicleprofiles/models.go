package vehicleprofiles

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Profile describes a vehicle profile. Non-nil fields are included in writes.
type Profile struct {
	ID                            json.Number     `json:"vehicle_profile_id,omitempty"`
	RootMemberID                  *int64          `json:"root_member_id,omitempty"`
	Name                          *string         `json:"name,omitempty"`
	Height                        *float64        `json:"height,omitempty"`
	Width                         *float64        `json:"width,omitempty"`
	Length                        *float64        `json:"length,omitempty"`
	Weight                        *float64        `json:"weight,omitempty"`
	MaxWeightPerAxle              *float64        `json:"max_weight_per_axle,omitempty"`
	CreatedAt                     *string         `json:"created_at,omitempty"`
	UpdatedAt                     *string         `json:"updated_at,omitempty"`
	DeletedAt                     json.RawMessage `json:"deleted_at,omitempty"`
	FuelType                      *string         `json:"fuel_type,omitempty"`
	FuelConsumptionCity           *float64        `json:"fuel_consumption_city,omitempty"`
	FuelConsumptionHighway        *float64        `json:"fuel_consumption_highway,omitempty"`
	HazmatType                    *string         `json:"hazmat_type,omitempty"`
	IsPredefined                  *bool           `json:"is_predefined,omitempty"`
	IsDefault                     *bool           `json:"is_default,omitempty"`
	HeightUnits                   *string         `json:"height_units,omitempty"`
	WidthUnits                    *string         `json:"width_units,omitempty"`
	LengthUnits                   *string         `json:"length_units,omitempty"`
	WeightUnits                   *string         `json:"weight_units,omitempty"`
	MaxWeightPerAxleUnits         *string         `json:"max_weight_per_axle_units,omitempty"`
	FuelConsumptionCityUnits      *string         `json:"fuel_consumption_city_units,omitempty"`
	FuelConsumptionHighwayUnits   *string         `json:"fuel_consumption_highway_units,omitempty"`
	HeightUFValue                 *string         `json:"height_uf_value,omitempty"`
	WidthUFValue                  *string         `json:"width_uf_value,omitempty"`
	LengthUFValue                 *string         `json:"length_uf_value,omitempty"`
	WeightUFValue                 *string         `json:"weight_uf_value,omitempty"`
	MaxWeightPerAxleUFValue       *string         `json:"max_weight_per_axle_uf_value,omitempty"`
	FuelConsumptionCityUFValue    *string         `json:"fuel_consumption_city_uf_value,omitempty"`
	FuelConsumptionHighwayUFValue *string         `json:"fuel_consumption_highway_uf_value,omitempty"`
}

// Query controls profile pagination. A non-nil false value sends with_pagination=0.
type Query struct {
	WithPagination *bool `http:"with_pagination"`
	Page           *uint `http:"page"`
	PerPage        *uint `http:"per_page"`
}

// ListResponse normalizes profile lists into Data and retains pagination metadata.
type ListResponse struct {
	Data         []Profile `json:"data"`
	CurrentPage  int       `json:"current_page,omitempty"`
	FirstPageURL string    `json:"first_page_url,omitempty"`
	From         int       `json:"from,omitempty"`
	LastPage     int       `json:"last_page,omitempty"`
	LastPageURL  string    `json:"last_page_url,omitempty"`
	NextPageURL  string    `json:"next_page_url,omitempty"`
	Path         string    `json:"path,omitempty"`
	PerPage      int       `json:"per_page,omitempty"`
	PrevPageURL  string    `json:"prev_page_url,omitempty"`
	To           int       `json:"to,omitempty"`
	Total        int       `json:"total,omitempty"`
}

// UnmarshalJSON accepts the documented unpaginated and paginated list forms.
func (response *ListResponse) UnmarshalJSON(body []byte) error {
	var decoded ListResponse
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &decoded.Data); err != nil {
			return err
		}
	} else {
		type responseFields ListResponse
		if err := json.Unmarshal(trimmed, (*responseFields)(&decoded)); err != nil {
			return err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &fields); err != nil {
			return err
		}
		if _, present := fields["data"]; !present {
			results, present := fields["results"]
			if !present {
				return errors.New("vehicleprofiles: response contains no profile list")
			}
			if err := json.Unmarshal(results, &decoded.Data); err != nil {
				return err
			}
		}
	}
	*response = decoded
	return nil
}
