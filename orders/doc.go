// Package orders provides a service and models for managing Route4Me orders
// and their custom field definitions.
//
// NewService uses the published API host. NewServiceWithOptions or Service.Client
// allows a custom base URL and client. GetUpdates retrieves timestamp-selected
// order changes without automatic polling or cursor advancement.
// NewV5Service uses the separate v5 host for GetHistory, retaining response
// cursors and raw history diff/model values without following pagination.
// V5Service.GetCustomFields lists numeric-ID field definitions from the v5
// /order-custom-user-fields endpoint, separately from the UUID platform API.
// GetPlatformCustomFields, UpdatePlatformCustomField and DeletePlatformCustomField
// operate on the UUID-based /orders-platform/order-custom-user-fields definitions.
package orders
