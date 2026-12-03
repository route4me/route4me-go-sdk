package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

const teamUsersEndpoint = "/api/v5.0/team/users"

// TeamUser describes a v5 sub-user. Rates and custom data retain the JSON
// representation supplied by the API, including quoted amounts and objects.
type TeamUser struct {
	ID                         json.Number     `json:"member_id,omitempty"`
	OwnerID                    json.Number     `json:"OWNER_MEMBER_ID,omitempty"`
	FirstName                  string          `json:"member_first_name,omitempty"`
	LastName                   string          `json:"member_last_name,omitempty"`
	Email                      string          `json:"member_email,omitempty"`
	Phone                      *string         `json:"member_phone,omitempty"`
	Company                    *string         `json:"member_company,omitempty"`
	Picture                    *string         `json:"member_picture,omitempty"`
	Type                       MemberType      `json:"member_type,omitempty"`
	Timezone                   *string         `json:"timezone,omitempty"`
	DateOfBirth                *string         `json:"date_of_birth,omitempty"`
	RegionStateID              json.Number     `json:"user_reg_state_id,omitempty"`
	RegionCountryID            json.Number     `json:"user_reg_country_id,omitempty"`
	VendorID                   json.Number     `json:"vendor_id,omitempty"`
	DriverHourlyRate           json.RawMessage `json:"DriverHourlyRate,omitempty"`
	DrivingRate                json.RawMessage `json:"driving_rate,omitempty"`
	WorkingRate                json.RawMessage `json:"working_rate,omitempty"`
	MileRate                   json.RawMessage `json:"mile_rate,omitempty"`
	IdlingRate                 json.RawMessage `json:"idling_rate,omitempty"`
	DisplayMaxRoutesFutureDays json.RawMessage `json:"display_max_routes_future_days,omitempty"`
	HideRoutedAddresses        *bool           `json:"HIDE_ROUTED_ADDRESSES,omitempty"`
	HideVisitedAddresses       *bool           `json:"HIDE_VISITED_ADDRESSES,omitempty"`
	HideNonFutureRoutes        *bool           `json:"HIDE_NONFUTURE_ROUTES,omitempty"`
	ReadOnly                   *bool           `json:"READONLY_USER,omitempty"`
	ShowSubuserAddresses       *bool           `json:"SHOW_SUSR_ADDR,omitempty"`
	ShowSubuserOrders          *bool           `json:"SHOW_SUSR_ORDERS,omitempty"`
	ShowAllDrivers             *bool           `json:"SHOW_ALL_DRIVERS,omitempty"`
	ShowAllVehicles            *bool           `json:"SHOW_ALL_VEHICLES,omitempty"`
	AllowedSubmemberTypes      []MemberType    `json:"allowed_submember_types,omitempty"`
	CanEdit                    *bool           `json:"can_edit,omitempty"`
	CanDelete                  *bool           `json:"can_delete,omitempty"`
	CustomData                 json.RawMessage `json:"custom_data,omitempty"`
}

// ListTeamUsers retrieves the sub-users associated with the configured account.
func (s *V5Service) ListTeamUsers() ([]TeamUser, error) {
	var users []TeamUser
	if err := s.Client.Do(http.MethodGet, teamUsersEndpoint, nil, &users); err != nil {
		return nil, err
	}
	return users, nil
}

type teamUserLookup struct {
	user *TeamUser
}

func (result *teamUserLookup) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	// The public example returns an object. The v5 schema describes an array.
	if len(data) > 0 && data[0] == '[' {
		var members []TeamUser
		if err := json.Unmarshal(data, &members); err != nil {
			return err
		}
		if len(members) != 1 {
			return errors.New("users: expected one team user in lookup response")
		}
		result.user = &members[0]
	} else if err := json.Unmarshal(data, &result.user); err != nil {
		return err
	}
	if result.user == nil || result.user.ID == "" {
		return errors.New("users: missing member ID in team user lookup")
	}
	return nil
}

// GetTeamUser retrieves a single sub-user by member ID.
func (s *V5Service) GetTeamUser(id int64) (*TeamUser, error) {
	if id <= 0 {
		return nil, errors.New("users: a positive member ID is required")
	}
	var result teamUserLookup
	if err := s.Client.Do(http.MethodGet, teamUsersEndpoint+"/"+strconv.FormatInt(id, 10), nil, &result); err != nil {
		return nil, err
	}
	return result.user, nil
}
