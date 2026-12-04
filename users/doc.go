// Package users provides a service and models for Route4Me members, accounts,
// sessions, webinar registration, and member configuration settings.
//
// Initialize Service.Client with a route4me.Client to make requests.
// RecordAppLicensePurchase submits a completed mobile-app purchase receipt and
// returns the raw reply without initiating an app-store transaction.
// Use NewV5Service for v5 team lookup, single or bulk creation, updates and deletion.
// TeamUserParams distinguishes omitted write fields from explicit empty,
// false and zero values.
package users
