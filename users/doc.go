// Package users provides a service and models for Route4Me members, accounts,
// sessions, webinar registration, and member configuration settings.
//
// Initialize Service.Client with a route4me.Client to make requests.
// Edit uses the canonical v4 user API. EditLegacyMember follows the separate
// legacy view_users PUT examples and returns the raw response.
// RecordAppLicensePurchase submits a completed mobile-app purchase receipt and
// returns the raw reply without initiating an app-store transaction.
// Use NewV5Service for v5 team lookup, single or bulk creation, updates and deletion.
// TeamUserParams distinguishes omitted write fields from explicit empty,
// false and zero values.
// NewOAService provides separate OA user creation, activity flags, participant
// connections and API key creation. OA responses retain raw bytes and may contain
// credentials; examples decode selected fields without logging the full reply.
package users
