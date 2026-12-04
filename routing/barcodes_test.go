package routing_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func barcodeFixture(method string, fields url.Values, payload, reply string, code int) (*routing.V5Service, *int, *routeStatusBody) {
	service := routing.NewV5ServiceWithOptions("sample +/", 0, "https://example.invalid/modules")
	fields.Set("api_key", "sample +/")
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(reply)}
	service.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != method || r.URL.Scheme+"://"+r.URL.Host+r.URL.Path != "https://example.invalid/modules/api/v5.0/address-barcodes" ||
			!reflect.DeepEqual(r.URL.Query(), fields) || r.Header.Get("Accept") != "application/json" {
			return nil, errors.New("unexpected barcode request")
		}
		if r.Body != nil {
			defer r.Body.Close()
			b, err := io.ReadAll(r.Body)
			if err != nil || method != http.MethodPost || string(b) != payload || r.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("unexpected barcode payload")
			}
		} else if method != http.MethodGet {
			return nil, errors.New("missing barcode payload")
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"/another-path"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestV5BarcodesList(t *testing.T) {
	route, cursor, id, limit := "route +/&", "next/+=", int64(9007199254740993), uint64(0)
	query := &routing.BarcodeQuery{RouteID: &route, RouteDestinationID: &id, Limit: &limit, Cursor: &cursor}
	row := `{"route_destination_id":9007199254740993,"extra":true,"lng":0}`
	service, calls, body := barcodeFixture("GET", url.Values{"route_id": {route}, "route_destination_id": {"9007199254740993"}, "limit": {"0"}, "cursor": {cursor}},
		"", `{"status":"ok","data":[`+row+`,`+row+`],"next_page_cursor":"more"}`, 200)
	page, err := service.GetAddressBarcodes(query)
	if err != nil || page == nil || page.NextPageCursor == nil || *page.NextPageCursor != "more" || len(page.Data) != 2 ||
		string(page.Data[0]) != row || string(page.Data[1]) != row || string(page.Status) != `"ok"` || *calls != 1 || !body.closed {
		t.Fatalf("unexpected barcode page %+v, %v", page, err)
	}
}

func TestV5BarcodesSave(t *testing.T) {
	scan := json.RawMessage(`{"barcode":"001","lng":0,"timestamp_utc":9007199254740993}`)
	payload := `{"route_id":"route","route_destination_id":9007199254740993,"barcodes":[` + string(scan) + "," + string(scan) + "]}"
	const reply = `{"status":false,"extra":9}`
	service, calls, body := barcodeFixture("POST", url.Values{}, payload, reply, 200)
	ack, err := service.SaveAddressBarcodes("route", 9007199254740993, []json.RawMessage{scan, scan})
	if err != nil || string(ack) != reply || *calls != 1 || !body.closed {
		t.Fatalf("unexpected save acknowledgment %s, %v", ack, err)
	}
}

func TestV5BarcodesErrors(t *testing.T) {
	const payload = `{"route_id":"route","route_destination_id":0,"barcodes":[]}`
	for _, tc := range []struct {
		status int
		body   string
	}{{307, "redirect"}, {422, "rejected"}, {200, "null"}, {200, "invalid"}} {
		service, calls, body := barcodeFixture("POST", url.Values{}, payload, tc.body, tc.status)
		if _, err := service.SaveAddressBarcodes("route", 0, []json.RawMessage{}); err == nil ||
			errors.Is(err, route4me.InvalidStatusCode) != (tc.status != 200) || *calls != 1 || !body.closed {
			t.Fatalf("status %d returned %v (calls %d)", tc.status, err, *calls)
		}
	}
	service, calls, _ := barcodeFixture("GET", url.Values{}, "", "[]", 200)
	if _, err := service.GetAddressBarcodes(nil); err == nil {
		t.Fatal("accepted a non-page response")
	}
	for _, scans := range [][]json.RawMessage{nil, {json.RawMessage("null")}, {json.RawMessage("{")}} {
		if _, err := service.SaveAddressBarcodes("route", 1, scans); err == nil || *calls != 1 {
			t.Fatal("invalid barcode array sent a request")
		}
	}
}

func ExampleV5Service_GetAddressBarcodes() {
	service, _, _ := barcodeFixture("GET", url.Values{"route_id": {"demo"}}, "", `{"data":[{"barcode":"001"}]}`, 200)
	route := "demo"
	page, err := service.GetAddressBarcodes(&routing.BarcodeQuery{RouteID: &route})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, row := range page.Data {
		fmt.Println(string(row))
	}
	// Output: {"barcode":"001"}
}

func ExampleV5Service_SaveAddressBarcodes() {
	const payload = `{"route_id":"demo","route_destination_id":7,"barcodes":[{"barcode":"001","lat":0,"lng":0}]}`
	service, _, _ := barcodeFixture("POST", url.Values{}, payload, `{"status":true}`, 200)
	reply, err := service.SaveAddressBarcodes("demo", 7, []json.RawMessage{json.RawMessage(`{"barcode":"001","lat":0,"lng":0}`)})
	fmt.Println(string(reply), err)
	// Output: {"status":true} <nil>
}
