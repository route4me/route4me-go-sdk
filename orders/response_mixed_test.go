package orders_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

var mixedOrderReadError = errors.New("synthetic order response read failure")

type mixedOrderResponse struct {
	name    string
	page    orderResponsePage
	status  int
	chunk   int
	readErr error
}

func mixedOrderResponses(tb testing.TB) []mixedOrderResponse {
	small, large := makeOrderResponsePage(tb, 1), makeOrderResponsePage(tb, 1024)
	response := func(name, payload string, status int, readErr error) mixedOrderResponse {
		return mixedOrderResponse{name, orderResponsePage{payload: []byte(payload)}, status, 7, readErr}
	}
	return []mixedOrderResponse{
		{"large", large, 200, 257, nil},
		{"fragmented", small, 200, 3, nil},
		response("malformed", `{"results":[`, 200, nil),
		response("type", `{"results":[{"order_id":9007199254740993,"address_1":"partial"}],"total":"bad"}`, 200, nil),
		response("partial200", `{"results":[`, 200, mixedOrderReadError),
		response("partial503", `{"errors":["synthetic","failure"]}`, 503, mixedOrderReadError),
		response("nonJSON503", "synthetic unavailable", 503, nil),
		response("trailing", `{"results":[],"total":0} {}`, 200, nil),
		response("emptyBody", "", 200, nil),
		response("null", `{"results":null,"total":0}`, 200, nil),
		response("empty", `{"results":[],"total":0}`, 200, nil),
		{"recovery", small, 200, 0, nil},
	}
}

// mixedOrderBody fragments reads and can return bytes and an error together.
type mixedOrderBody struct {
	response mixedOrderResponse
	offset   int
	reads    int
	closes   int
}

func (body *mixedOrderBody) Read(p []byte) (int, error) {
	body.reads++
	if body.closes != 0 {
		return 0, errors.New("read after close")
	}
	if body.offset == len(body.response.page.payload) {
		return 0, io.EOF
	}
	if body.response.chunk > 0 && len(p) > body.response.chunk {
		p = p[:body.response.chunk]
	}
	n := copy(p, body.response.page.payload[body.offset:])
	body.offset += n
	if body.offset == len(body.response.page.payload) {
		return n, body.response.readErr
	}
	return n, nil
}

func (body *mixedOrderBody) Close() error {
	body.closes++
	return nil
}

// The script repeats on one client and never delegates to a network transport.
type mixedOrderTransport struct {
	responses []mixedOrderResponse
	calls     int
	body      *mixedOrderBody
}

func (transport *mixedOrderTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method != http.MethodGet || request.URL.Scheme != "https" ||
		request.URL.Host != "example.invalid" || request.URL.Path != "/api.v4/order.php" ||
		request.URL.RawQuery != "api_key=example-key&format=json" || request.ContentLength != 0 ||
		(request.Body != nil && request.Body != http.NoBody) || request.Header.Get("Content-Type") != "" {
		return nil, errors.New("unexpected mixed order request")
	}
	if transport.body != nil && transport.body.closes != 1 {
		return nil, errors.New("previous response body was not closed once")
	}
	item := transport.responses[transport.calls%len(transport.responses)]
	transport.calls++
	transport.body = &mixedOrderBody{response: item}
	return &http.Response{StatusCode: item.status, Body: transport.body, Request: request, ContentLength: -1}, nil
}

func mixedOrderService(responses []mixedOrderResponse) (*orders.Service, *mixedOrderTransport) {
	transport := &mixedOrderTransport{responses: responses}
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = transport
	return &orders.Service{Client: client}, transport
}

type mixedOrderResult struct {
	raw    []byte
	orders []orders.Order
	total  int
	status int
	err    error
}

func callMixedOrders(service *orders.Service, query *orders.Query, raw bool) mixedOrderResult {
	var result mixedOrderResult
	if raw {
		result.raw, result.status, result.err = service.Client.DoNoDecodeWithStatus(http.MethodGet, "/api.v4/order.php", query)
	} else {
		result.orders, result.total, result.err = service.GetAll(query)
	}
	return result
}

func (response mixedOrderResponse) expectsError(raw bool) bool {
	if raw {
		return response.readErr != nil || response.status != http.StatusOK
	}
	switch response.name {
	case "large", "fragmented", "null", "empty", "recovery":
		return false
	}
	return true
}

func checkMixedOrders(tb testing.TB, item mixedOrderResponse, result mixedOrderResult, raw bool) {
	tb.Helper()
	if raw {
		wantErr := item.readErr
		if wantErr == nil && item.status != http.StatusOK {
			wantErr = route4me.InvalidStatusCode
		}
		if result.err != wantErr || result.status != item.status || !bytes.Equal(result.raw, item.page.payload) {
			tb.Fatalf("%s: raw status, bytes or error changed: %v", item.name, result.err)
		}
		return
	}
	if (result.err != nil) != item.expectsError(false) {
		tb.Fatalf("%s: unexpected decode error: %v", item.name, result.err)
	}
	switch item.name {
	case "large", "fragmented", "recovery":
		checkOrderResponse(tb, item.page, result.orders, result.total)
	case "null", "empty":
		if len(result.orders) != 0 || result.total != 0 || (result.orders == nil) != (item.name == "null") {
			tb.Fatalf("%s: collection presence changed", item.name)
		}
	case "type":
		var typeErr *json.UnmarshalTypeError
		if !errors.As(result.err, &typeErr) || typeErr.Field != "total" || len(result.orders) != 1 ||
			result.orders[0].ID != 9007199254740993 || result.orders[0].Address1 != "partial" || result.total != 0 {
			tb.Fatal("type error lost its category or partially populated result")
		}
	default:
		if result.orders != nil || result.total != 0 {
			tb.Fatalf("%s: unexpected partial result", item.name)
		}
		switch item.name {
		case "malformed", "trailing", "emptyBody":
			var syntaxErr *json.SyntaxError
			if !errors.As(result.err, &syntaxErr) {
				tb.Fatalf("%s: lost syntax error: %v", item.name, result.err)
			}
		case "partial200":
			if result.err != mixedOrderReadError {
				tb.Fatal("200 partial read lost its error identity")
			}
		case "partial503":
			// Legacy Do masks the read failure, then parses the received errors.
			if result.err.Error() != "synthetic,failure" || errors.Is(result.err, mixedOrderReadError) {
				tb.Fatal("legacy non-200 partial-read behavior changed")
			}
		case "nonJSON503":
			if result.err != route4me.InvalidStatusCode {
				tb.Fatal("non-JSON HTTP failure lost its status sentinel")
			}
		}
	}
}

func TestOrderResponseMixedRecovery(t *testing.T) {
	for _, raw := range []bool{true, false} {
		name := "GetAll"
		if raw {
			name = "RawWithStatus"
		}
		t.Run(name, func(t *testing.T) {
			responses := mixedOrderResponses(t)
			service, transport := mixedOrderService(responses)
			client := service.Client.Client
			query := &orders.Query{}
			var retainedLarge, retainedSmall, result mixedOrderResult
			for cycle := 0; cycle < 4; cycle++ {
				for index, item := range responses {
					result = callMixedOrders(service, query, raw)
					checkMixedOrders(t, item, result, raw)
					if transport.body == nil || transport.body.closes != 1 || transport.body.offset != len(item.page.payload) {
						t.Fatalf("%s: body consumption or closure changed", item.name)
					}
					if item.chunk > 0 && len(item.page.payload) > item.chunk && transport.body.reads < 2 {
						t.Fatalf("%s: fixture did not fragment the response", item.name)
					}
					if cycle == 0 && index == 0 {
						retainedLarge = result
					}
					if cycle == 0 && index == 1 {
						retainedSmall = result
					}
				}
			}
			checkMixedOrders(t, responses[0], retainedLarge, raw)
			checkMixedOrders(t, responses[1], retainedSmall, raw)
			if transport.calls != 4*len(responses) || service.Client.Client != client || client.Transport != transport {
				t.Fatal("workload changed its client or request count")
			}
			if raw {
				retainedLarge.raw[0] = '!'
				retainedSmall.raw[0] = '!'
			} else {
				retainedLarge.orders[0].ID = 1
				(*retainedLarge.orders[0].CustomData)[0] = '!'
				retainedSmall.orders[0].ID = 2
				(*retainedSmall.orders[0].CustomData)[0] = '!'
			}
			checkMixedOrders(t, responses[len(responses)-1], result, raw)
			// Mutating retained results must not change future reads of either fixture.
			for _, item := range responses[:2] {
				checkMixedOrders(t, item, callMixedOrders(service, query, raw), raw)
			}
			if transport.calls != 4*len(responses)+2 || transport.body.closes != 1 {
				t.Fatal("ownership checks changed request count or final body closure")
			}
		})
	}
}
