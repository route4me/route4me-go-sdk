package orders

import (
	"encoding/json"
	"errors"
	"net/http"
)

const customFieldsEndpoint = "/api.v4/order_custom_user_fields.php"

// CustomField is a numeric-ID order custom field definition returned by the
// v4 API and the v5 /order-custom-user-fields endpoint.
type CustomField struct {
	ID                json.Number     `json:"order_custom_field_id"`
	Name              string          `json:"order_custom_field_name"`
	Label             string          `json:"order_custom_field_label"`
	Type              string          `json:"order_custom_field_type"`
	Value             string          `json:"order_custom_field_value"`
	RootOwnerMemberID json.Number     `json:"root_owner_member_id"`
	TypeInfo          json.RawMessage `json:"order_custom_field_type_info"`
}

// CustomFieldParams contains the fields to create or update. A nil pointer
// omits the field. TypeInfo can contain type-specific metadata such as a
// short_label and allowed_values.
type CustomFieldParams struct {
	ID                int64           `json:"order_custom_field_id,omitempty"`
	Name              *string         `json:"order_custom_field_name,omitempty"`
	Label             *string         `json:"order_custom_field_label,omitempty"`
	Type              *string         `json:"order_custom_field_type,omitempty"`
	RootOwnerMemberID *int64          `json:"root_owner_member_id,omitempty"`
	TypeInfo          json.RawMessage `json:"order_custom_field_type_info,omitempty"`
}

// CustomFieldResult contains the mutation status and any returned definition.
type CustomFieldResult struct {
	Result   string       `json:"result"`
	Affected int          `json:"affected"`
	Data     *CustomField `json:"data"`
}

// GetCustomFields lists order custom field definitions.
func (s *Service) GetCustomFields() ([]CustomField, error) {
	var fields []CustomField
	if err := s.Client.Do(http.MethodGet, customFieldsEndpoint, nil, &fields); err != nil {
		return nil, err
	}
	return fields, nil
}

// CreateCustomField creates an order custom field definition.
func (s *Service) CreateCustomField(field *CustomFieldParams) (*CustomFieldResult, error) {
	return s.writeCustomField(http.MethodPost, field)
}

// UpdateCustomField updates the definition identified by field.ID.
func (s *Service) UpdateCustomField(field *CustomFieldParams) (*CustomFieldResult, error) {
	return s.writeCustomField(http.MethodPut, field)
}

// DeleteCustomField deletes a field definition by ID.
func (s *Service) DeleteCustomField(id int64) (*CustomFieldResult, error) {
	return s.writeCustomField(http.MethodDelete, &CustomFieldParams{ID: id})
}

func (s *Service) writeCustomField(method string, field *CustomFieldParams) (*CustomFieldResult, error) {
	if field == nil {
		return nil, errors.New("orders: custom field is required")
	}
	if method != http.MethodPost && field.ID <= 0 {
		return nil, errors.New("orders: custom field ID must be positive")
	}
	result := &CustomFieldResult{}
	if err := s.Client.Do(method, customFieldsEndpoint, field, result); err != nil {
		return nil, err
	}
	return result, nil
}
