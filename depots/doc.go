// Package depots reads OA depots and the separate depot-job API.
//
// NewService uses the OA host and API-key query authentication from the public
// cURL examples. Get and List preserve response bytes, status and headers, with
// no automatic JSON conversion, redirects, authentication exchange or follow-up
// requests. These resources are separate from address-book and routing depots.
//
// NewJobService uses the apps host for depot job Get/List/View/Download reads.
// It retains raw responses, including binary downloads, without polling or
// changing jobs. Get/List send api_key; View/Download use the published queryless
// requests. Service continues to use the OA host and its existing contracts.
package depots
