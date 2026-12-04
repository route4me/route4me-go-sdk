package orders

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

const platformCustomFieldsEndpoint = "/api/v5.0/orders-platform/order-custom-user-fields"

// PlatformCustomField is a UUID-based Orders Platform field definition. It is
// separate from the numeric-ID CustomField model used by GetCustomFields.
// TypeInfo retains its JSON representation and exact numeric values.
type PlatformCustomField struct {
	UUID     string          `json:"order_custom_field_uuid"`
	Name     string          `json:"order_custom_field_name"`
	Label    string          `json:"order_custom_field_label"`
	Type     string          `json:"order_custom_field_type"`
	Value    string          `json:"order_custom_field_value"`
	TypeInfo json.RawMessage `json:"order_custom_field_type_info"`
}

// PlatformCustomFieldParams contains the writable properties of an existing
// UUID-based definition. Nil fields are omitted; non-nil strings retain empty
// values. TypeInfo retains explicit JSON null and empty metadata objects.
type PlatformCustomFieldParams struct {
	Label    *string         `json:"order_custom_field_label,omitempty"`
	Type     *string         `json:"order_custom_field_type,omitempty"`
	TypeInfo json.RawMessage `json:"order_custom_field_type_info,omitempty"`
}

// GetPlatformCustomFields retrieves the UUID-based Orders Platform definitions.
// It preserves response order and empty versus null data arrays. Missing data
// returns nil. Numeric-ID GetCustomFields continues to use its separate endpoint.
func (s *V5Service) GetPlatformCustomFields() ([]PlatformCustomField, error) {
	var response *struct {
		Data []PlatformCustomField `json:"data"`
	}
	if err := s.Client.Do(http.MethodGet, platformCustomFieldsEndpoint, nil, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("orders: expected a platform field response object")
	}
	return response.Data, nil
}

// UpdatePlatformCustomField updates the definition identified by uuid. The UUID
// is sent only in the path; name, value and numeric IDs are not update fields.
// Missing or null response data returns nil without an error.
func (s *V5Service) UpdatePlatformCustomField(uuid string, field *PlatformCustomFieldParams) (*PlatformCustomField, error) {
	if field == nil {
		return nil, errors.New("orders: platform custom field parameters are required")
	}
	return s.writePlatformCustomField(http.MethodPut, uuid, field)
}

// DeletePlatformCustomField deletes a UUID-based definition using a bodyless
// request. Missing or null response data returns nil without an error.
func (s *V5Service) DeletePlatformCustomField(uuid string) (*PlatformCustomField, error) {
	return s.writePlatformCustomField(http.MethodDelete, uuid, nil)
}

func (s *V5Service) writePlatformCustomField(method, uuid string, input interface{}) (*PlatformCustomField, error) {
	if uuid == "" || uuid == "." || uuid == ".." {
		return nil, errors.New("orders: platform custom field UUID must not be empty or a dot segment")
	}
	var response *struct {
		Data *PlatformCustomField `json:"data"`
	}
	if err := s.Client.Do(method, platformCustomFieldsEndpoint+"/"+url.PathEscape(uuid), input, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("orders: expected a platform field response object")
	}
	return response.Data, nil
}
