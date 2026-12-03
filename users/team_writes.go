package users

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

// TeamUserParams contains the writable fields for creating or updating a v5
// team user. Nil pointers omit fields; non-nil pointers send explicit empty,
// false and zero values. Response-only IDs and permission metadata are excluded.
// The same fields are used for each member in BulkCreateTeamUsers.
type TeamUserParams struct {
	NewPassword          *string     `json:"new_password,omitempty"`
	NewPicture           *string     `json:"new_member_picture,omitempty"`
	FirstName            *string     `json:"member_first_name,omitempty"`
	LastName             *string     `json:"member_last_name,omitempty"`
	Email                *string     `json:"member_email,omitempty"`
	Company              *string     `json:"member_company,omitempty"`
	Type                 *MemberType `json:"member_type,omitempty"`
	OwnerID              *int64      `json:"OWNER_MEMBER_ID,omitempty"`
	Phone                *string     `json:"member_phone,omitempty"`
	DateOfBirth          *string     `json:"date_of_birth,omitempty"`
	RegionStateID        *int64      `json:"user_reg_state_id,omitempty"`
	RegionCountryID      *int64      `json:"user_reg_country_id,omitempty"`
	DriverHourlyRate     *float64    `json:"DriverHourlyRate,omitempty"`
	HideRoutedAddresses  *bool       `json:"HIDE_ROUTED_ADDRESSES,omitempty"`
	HideVisitedAddresses *bool       `json:"HIDE_VISITED_ADDRESSES,omitempty"`
	HideNonFutureRoutes  *bool       `json:"HIDE_NONFUTURE_ROUTES,omitempty"`
	ReadOnly             *bool       `json:"READONLY_USER,omitempty"`
	ShowSubuserAddresses *bool       `json:"SHOW_SUSR_ADDR,omitempty"`
	ShowSubuserOrders    *bool       `json:"SHOW_SUSR_ORDERS,omitempty"`
	ShowAllDrivers       *bool       `json:"SHOW_ALL_DRIVERS,omitempty"`
	ShowAllVehicles      *bool       `json:"SHOW_ALL_VEHICLES,omitempty"`
	// The schema specifies a boolean while the cURL request uses a number.
	// Supply a JSON boolean or number; nil omits this field.
	DisplayMaxRoutesFutureDays json.RawMessage `json:"display_max_routes_future_days,omitempty"`
	VendorID                   *int64          `json:"vendor_id,omitempty"`
	DrivingRate                *float64        `json:"driving_rate,omitempty"`
	WorkingRate                *float64        `json:"working_rate,omitempty"`
	MileRate                   *float64        `json:"mile_rate,omitempty"`
	IdlingRate                 *float64        `json:"idling_rate,omitempty"`
	Timezone                   *string         `json:"timezone,omitempty"`
}

// CreateTeamUser creates one sub-user and returns its team resource. Both the
// documented object response and a single-entry array are accepted.
func (s *V5Service) CreateTeamUser(params *TeamUserParams) (*TeamUser, error) {
	return s.writeTeamUser(http.MethodPost, teamUsersEndpoint, params)
}

// UpdateTeamUser patches one sub-user. The member ID is sent only in the path;
// omitted fields are left for the API to preserve. The input is not mutated.
func (s *V5Service) UpdateTeamUser(id int64, params *TeamUserParams) (*TeamUser, error) {
	if id <= 0 {
		return nil, errors.New("users: a positive member ID is required")
	}
	return s.writeTeamUser(http.MethodPatch, teamUsersEndpoint+"/"+strconv.FormatInt(id, 10), params)
}

func (s *V5Service) writeTeamUser(method, path string, params *TeamUserParams) (*TeamUser, error) {
	if params == nil {
		return nil, errors.New("users: team user fields are required")
	}
	var result teamUserLookup
	if err := s.Client.Do(method, path, params, &result); err != nil {
		return nil, err
	}
	return result.user, nil
}
