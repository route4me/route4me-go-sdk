// Package depots reads OA depots and the separate depot-job API.
//
// NewService uses the OA host and API-key query authentication from the public
// cURL examples. Get and List preserve response bytes, status and headers, with
// no automatic JSON conversion, redirects, authentication exchange or follow-up
// requests. These resources are separate from address-book and routing depots.
//
// NewJobService reads depot jobs, channel information, API documentation and
// depot routes from the apps host. Get, List and GetDepotRoutes use API-key
// query authentication. The other reads use queryless requests. Responses
// retain their original bytes, including binary job downloads.
package depots
