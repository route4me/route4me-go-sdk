package routing_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/utils"
)

func TestMergeRoutesWithOptions(t *testing.T) {
	const ids = "route-a,route-b"
	removeOrigin, lat, lng := false, 0.0, -73.5
	options := routing.MergeOptions{
		RouteIDs: ids, DepotAddress: "A & B", RemoveOrigin: &removeOrigin,
		DepotLatitude: &lat, DepotLongitude: &lng,
	}
	service, fixture := newNoteFixture(http.MethodPost, "/actions/merge_routes.php", nil, url.Values{
		"route_ids": {ids}, "depot_address": {"A & B"},
		"remove_origin": {"0"}, "depot_lat": {"0.0000"}, "depot_lng": {"-73.5000"},
	}, `{"status":true}`)
	if err := service.MergeRoutesWithOptions(options); err != nil || fixture.calls != 1 {
		t.Fatalf("explicit merge: calls = %d, error = %v", fixture.calls, err)
	}

	for _, legacy := range []bool{false, true} {
		service, fixture := newNoteFixture(http.MethodPost, "/actions/merge_routes.php", nil,
			url.Values{"route_ids": {ids}}, `{"status":false}`)
		var err error
		if legacy {
			err = service.MergeRoutes(&routing.MergeRequest{RouteIDs: ids})
		} else {
			err = service.MergeRoutesWithOptions(routing.MergeOptions{RouteIDs: ids})
		}
		if err != utils.ErrOperationFailed || fixture.calls != 1 {
			t.Fatalf("omitted fields (legacy=%t): calls = %d, error = %v", legacy, fixture.calls, err)
		}
	}
}

func TestMergeRoutesWithOptionsRequiresRouteIDs(t *testing.T) {
	service, fixture := newNoteFixture(http.MethodPost, "/actions/merge_routes.php", nil, nil, "")
	if err := service.MergeRoutesWithOptions(routing.MergeOptions{}); err == nil || fixture.calls != 0 {
		t.Fatalf("missing route IDs: calls = %d, error = %v", fixture.calls, err)
	}
}
