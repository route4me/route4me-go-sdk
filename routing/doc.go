// Package routing provides services and models for Route4Me optimizations,
// routes, destinations, notes, and schedule calendar counts.
//
// Initialize Service.Client with a route4me.Client to make requests. Use
// OptimizationParameters to configure an optimization and RouteQuery to select
// routes and response details.
// GetCompressedRoutePath preserves opaque compressed strings from a v4 GET;
// RecomputeRouteDirections sends the separate PUT with explicit parameters.
// UpdateAddressCustomFields and UpdateAddressCustomData select the wrapped
// and raw v4 destination custom-data requests and retain the address JSON.
// RouteStatusService reads current route status and status history from v5.
// Update, Rollback and SetPlanned use the published v5 route-status mutations.
// V5Service reads standard and fallback route datatable configuration.
// GetRoute reads the v5 data envelope; UpdateRoute sends a JSON object with
// separate optional query fields and retains the bare route response.
// DeleteDestination and SetDestinationVisited use the distinct v5 item DELETE
// and single-object collection PUT; the legacy destination methods are unchanged.
// Destination readers provide item/label lookup, column configuration, field
// descriptors and order-associated items with complete response JSON.
// GetDestinationsList submits explicit filters and projections for one list;
// GetDestinationSequence calculates coordinate order without updating a route.
// It also retrieves bare route lists and pages with retained metadata.
// LookupRoutesForNewDestination predicts insertion positions and route changes;
// it returns candidates without inserting a destination or modifying a route.
// ExportRoute returns v5 route export files as unchanged bytes with headers.
// InsertRouteBreaks submits explicit v5 break triggers and retains the status
// acknowledgment without inferring parameters or following redirects.
// AddOrdersToRoute sends existing order addresses and optional route parameters,
// returning the updated v4 Route without following update redirects.
// DeleteRouteDestinations submits the separate bulk deletion action and retains
// its raw response; callers can explicitly select the published API host.
// DuplicateRoutes and MergeRoutesJSON expose the separate JSON duplication and
// merge requests, retaining acknowledgments and complete response metadata.
// DuplicateRoutePOST submits the bodyless POST variant and returns the
// optimization identifier without a follow-up route lookup.
// RenameRoute uses the separate URL-encoded rename action and retains its
// nullable acknowledgment fields without inferring application success.
// MoveAddressesToRouteJSON retains the complete caller object for the current
// Python v4 move-addresses request and returns the raw route response.
// RecurringRoutesService.GetScheduledRouteCopiesByUID exposes the PHP
// schedule_uid request separately and retains its unspecified response as bytes.
// OAService retrieves regular, actual and combined route-data proxy resources
// from the OA host, preserving their different response bodies and metadata.
// V5Service.UpdateRouteCustomData sends a route-level string dictionary to the
// published custom-data endpoint, preserving explicit empty values and the raw
// returned dictionary. It does not update destination custom fields.
// Single, bulk and key-list readers preserve the corresponding dictionary,
// object/array envelope and key-name array responses.
package routing
