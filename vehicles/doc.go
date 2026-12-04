// Package vehicles provides legacy vehicle listing and API v5 vehicle management.
//
// Initialize Service.Client with a route4me.Client to list vehicles.
// Use NewV5Service to list, get, create, update, and delete v5 vehicles or retrieve
// their latest known locations. GetTrack retrieves a vehicle's recorded track
// with optional start and end date filters. GetProfileByLicense retrieves a
// vehicle and its nested profile by license plate. ListPaginated retrieves a
// filtered and sorted page. V5Vehicle keeps the v5 field types separate from the
// legacy model.
// CreateCapacityProfile, GetCapacityProfile, UpdateCapacityProfile, and
// DeleteCapacityProfile manage profiles by numeric identifier. ListCapacityProfiles
// retains one response's pagination links and metadata without following links.
// GetJobStatus and GetJobResult read one vehicle job response, preserving its
// HTTP status and complete JSON body without polling or inferring completion.
// BulkActivate, BulkDeactivate, BulkDelete, and BulkRestore submit asynchronous
// ID-based operations and retain the accepted response without polling.
// Search sends vehicle IDs and a location and preserves the returned order.
// BulkUpdate submits only the supplied writable fields for each vehicle and
// retains the asynchronous acknowledgment without polling.
// Service.GetVehiclesPage adds offset/limit selection to the legacy view list.
// Service.ListPaginated uses the separate legacy modules host and retains page
// metadata. Both keep the caller's configured client; see their host examples.
// AssignTemporary assigns a vehicle to a member until an expiry; ExecuteOrder
// submits the vehicle and its position. These use /assign and /execute and do
// not follow redirects or perform additional actions.
package vehicles
