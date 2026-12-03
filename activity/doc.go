// Package activity provides a service for reading the Route4Me activity feed and
// logging messages associated with routes.
//
// Initialize Service.Client with a route4me.Client to make requests.
// GetFeed reads the v4 activity feed with route/type filters and pagination
// metadata. Get retains the legacy endpoint and Activity model.
package activity
