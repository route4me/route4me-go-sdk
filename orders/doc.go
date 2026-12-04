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
// SearchPlatformOrders preserves JSON search criteria and one result page.
// GetArchivedOrders reads archived orders without archiving or following cursors;
// GetOrderGroups retrieves raw grouped-order records without assigning profiles.
// The Batch*PlatformOrders methods use the canonical /orders-platform batch
// endpoints and JSON bodies, retaining acknowledgments or ordered raw records.
// Organization keys follow each operation's documented query/body placement.
// They do not poll, retry automatically or follow redirects. Batch acknowledgments
// do not imply completed work; the caller controls filter-update scope explicitly.
package orders
