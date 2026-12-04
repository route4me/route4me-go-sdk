// Package notes reads Route4Me v5 note resources, route/destination note pages
// and /notes/custom-types definitions. It uses the published WH host and API-key
// query authentication with a configurable HTTP client. Responses retain exact
// numbers, optional values and complete raw JSON; referenced attachments and
// pagination links are never fetched. These methods implement the public .NET
// and cURL /notes contracts, separately from the /routeNotes schema family and
// the legacy routing note methods. Examples use only synthetic transports.
package notes
