// Package detectedroutes reads OA audit records for member routes.
//
// Service.Get and Service.List use the published OA endpoints and API-key query
// authentication. Exact integer member IDs and timestamps are sent without narrowing;
// internal route IDs remain opaque strings, escaped as one path segment.
// Raw responses preserve the data arrays and metadata. These reads do not run
// route detection, change routes, follow redirects or fetch additional pages.
package detectedroutes
