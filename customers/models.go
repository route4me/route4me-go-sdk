package customers

import "encoding/json"

// Request contains the writable fields used to create or update a customer.
// Pointer fields distinguish omitted values from explicit zero or empty values.
type Request struct {
	Name                *string     `json:"name,omitempty"`
	ExternalID          *string     `json:"external_id,omitempty"`
	Contacts            *[]Contact  `json:"contacts,omitempty"`
	AccountablePersonID *int64      `json:"accountable_person_id,omitempty"`
	Addresses           *[]Address  `json:"addresses,omitempty"`
	Currency            *string     `json:"currency,omitempty"`
	TaxID               *string     `json:"tax_id,omitempty"`
	Status              *int        `json:"status,omitempty"`
	Contracts           *[]Contract `json:"contracts,omitempty"`
	FacilityIDs         *[]string   `json:"facility_ids,omitempty"`
}

// Contact describes a customer contact and its custom data.
type Contact struct {
	Type       string                     `json:"type,omitempty"`
	FirstName  string                     `json:"first_name,omitempty"`
	LastName   string                     `json:"last_name,omitempty"`
	Phone      string                     `json:"phone,omitempty"`
	Email      string                     `json:"email,omitempty"`
	CustomData map[string]json.RawMessage `json:"custom_data,omitempty"`
}

// Address contains a customer address and its purpose, such as billing.
type Address struct {
	Type    string `json:"type,omitempty"`
	Address string `json:"address,omitempty"`
}

// Contract contains the dates associated with a customer contract.
type Contract struct {
	StartDate  string `json:"start_date,omitempty"`
	Expiration string `json:"expiration,omitempty"`
}

// Facility describes a facility associated with a customer.
type Facility struct {
	ID   string `json:"facility_id"`
	Name string `json:"facility_name"`
}

// Customer is the response resource for create, retrieve, and update operations.
type Customer struct {
	RootMemberID               *int64     `json:"root_member_id"`
	ID                         string     `json:"customer_id"`
	Name                       string     `json:"name"`
	ExternalID                 string     `json:"external_id"`
	Contacts                   []Contact  `json:"contacts"`
	AccountablePersonID        *int64     `json:"accountable_person_id"`
	Addresses                  []Address  `json:"addresses"`
	Currency                   string     `json:"currency"`
	TaxID                      string     `json:"tax_id"`
	Status                     int        `json:"status"`
	Contracts                  []Contract `json:"contracts"`
	CreationDate               string     `json:"creation_date"`
	CreatedTimestamp           *int64     `json:"created_timestamp"`
	CreatedDayID               *int       `json:"created_day_id"`
	CreatedByMemberID          *int64     `json:"created_by_member_id"`
	UpdatedTimestamp           *int64     `json:"updated_timestamp"`
	FacilityIDs                []string   `json:"facility_ids"`
	Facilities                 []Facility `json:"facilities"`
	AccountablePersonFirstName string     `json:"accountable_person_first_name"`
	AccountablePersonLastName  string     `json:"accountable_person_last_name"`
	CustomerLocationCount      *int       `json:"customer_location_count"`
}

// ListContact is the contact summary returned by the customer list endpoint.
type ListContact struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

// ListItem is a customer summary returned by List.
// Its facilities field is a string, as distinct from Customer.Facilities.
type ListItem struct {
	RootMemberID               *int64        `json:"root_member_id"`
	ID                         string        `json:"customer_id"`
	Name                       string        `json:"name"`
	ExternalID                 string        `json:"external_id"`
	AccountablePersonFirstName string        `json:"accountable_person_first_name"`
	AccountablePersonLastName  string        `json:"accountable_person_last_name"`
	CustomerLocationCount      *int          `json:"customer_location_count"`
	Status                     *int          `json:"status"`
	Currency                   string        `json:"currency"`
	CreationDate               string        `json:"creation_date"`
	CreatedTimestamp           *int64        `json:"created_timestamp"`
	CreatedDayID               *int          `json:"created_day_id"`
	CreatedByMemberID          *int64        `json:"created_by_member_id"`
	UpdatedTimestamp           *int64        `json:"updated_timestamp"`
	FacilityIDs                []string      `json:"facility_ids"`
	Facilities                 string        `json:"facilities"`
	Contacts                   []ListContact `json:"contacts"`
}

// ListQuery controls the JSON request to the paginated customer list endpoint.
type ListQuery struct {
	Filters *Filters `json:"filters,omitempty"`
	OrderBy []string `json:"order_by,omitempty"`
	Page    *int     `json:"page,omitempty"`
	PerPage *int     `json:"per_page,omitempty"`
	Fields  []string `json:"fields,omitempty"`
}

// Filters selects customers by the documented v5 list fields.
type Filters struct {
	SearchQuery           string   `json:"search_query,omitempty"`
	ViewMode              string   `json:"view_mode,omitempty"`
	RootMemberIDs         []int64  `json:"root_member_id,omitempty"`
	CustomerIDs           []string `json:"customer_id,omitempty"`
	Names                 []string `json:"name,omitempty"`
	ExternalIDs           []string `json:"external_id,omitempty"`
	AccountablePersonIDs  []int64  `json:"accountable_person_id,omitempty"`
	Currencies            []string `json:"currency,omitempty"`
	TaxIDs                []string `json:"tax_id,omitempty"`
	CreatedByMemberIDs    []int64  `json:"created_by_member_id,omitempty"`
	Statuses              []int    `json:"status,omitempty"`
	CreationDates         []string `json:"creation_date,omitempty"`
	CustomerLocationCount []int    `json:"customer_location_count,omitempty"`
	FacilityIDs           []string `json:"facility_ids,omitempty"`
}
