package routing

// GetScheduledRouteCopiesByUID sends the PHP schedule_uid variant of
// POST /api/v5.0/recurring-routes/scheduled-routes/get-copies. All three string
// properties are sent, including empty strings; no date conversion is applied.
// It is separate from GetScheduledRouteCopies, whose request uses schedule_id.
//
// The published PHP client accepts HTTP 200, 201, 202 and 204. This method
// preserves the complete response without assuming a route-copy envelope or
// interpreting application error fields. An empty or non-JSON successful body
// is returned unchanged for the caller to inspect. Read failures retain partial
// bytes and take precedence over HTTP status errors.
//
// The configured recurring-routes host, transport and timeout are retained.
// Only api_key is added to the query. Redirects are refused, and no replayable
// body or automatic follow-up lookup is provided.
func (s *RecurringRoutesService) GetScheduledRouteCopiesByUID(routeID, scheduleUID, routeDate string) (*RouteJSONResponse, error) {
	request := struct {
		RouteID     string `json:"route_id"`
		ScheduleUID string `json:"schedule_uid"`
		RouteDate   string `json:"route_date"`
	}{routeID, scheduleUID, routeDate}
	service := Service{Client: s.Client}
	response, err := service.routeJSONOperation(scheduledRoutesEndpoint+"/get-copies", "", request)
	if err != nil {
		return response, err
	}
	switch response.StatusCode {
	case 200, 201, 202, 204:
		return response, nil
	default:
		return response, &RouteJSONHTTPError{StatusCode: response.StatusCode}
	}
}
