package vehicles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func TestV5VehiclesTemporaryAssignment(t *testing.T) {
	id, plate, force := "synthetic +&?=\"雪", "", false
	for _, quoted := range []bool{false, true} {
		member, expiry := `9007199254740993`, `1900000000`
		if quoted {
			member, expiry = `"9007199254740993"`, `"1900000000"`
		}
		params := &vehicles.TemporaryAssignmentParams{VehicleID: &id, LicensePlate: &plate, AssignedMemberID: json.RawMessage(member), ExpiresAt: json.RawMessage(expiry), ForceAssignment: &force}
		before, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		body := `{"vehicle_id":"synthetic +&?=\"雪","vehicle_license_plate":"","assigned_member_id":` + member + `,"expires_at":` + expiry + `,"force-assignment":false}`
		service, fixture := newV5VehicleFixture(http.MethodPost, "/assign", nil, body,
			`[{"vehicle_id":"first","expires_at":"2030-03-17 17:46:40","original_member_id":9007199254740995,"assigned_member_id":"9007199254740993"},{"vehicle_id":"second","expires_at":null,"original_member_id":"-1","assigned_member_id":0}]`)
		service.Client.Client.Timeout = 7 * time.Second
		client, httpClient := service.Client, service.Client.Client
		result, err := service.AssignTemporary(params)
		after, marshalErr := json.Marshal(params)
		if err != nil || len(result) != 2 || fixture.calls != 1 || marshalErr != nil || string(before) != string(after) {
			t.Fatal("assignment request, order or input ownership changed")
		}
		if result[0].VehicleID != "first" || result[0].ExpiresAt == nil || *result[0].ExpiresAt != "2030-03-17 17:46:40" || result[0].OriginalMemberID.String() != "9007199254740995" || result[0].AssignedMemberID.String() != "9007199254740993" || result[1].VehicleID != "second" || result[1].ExpiresAt != nil || result[1].OriginalMemberID.String() != "-1" || result[1].AssignedMemberID.String() != "0" {
			t.Fatal("assignment response types or precision changed")
		}
		if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 7*time.Second || client.BaseURL != "https://example.invalid/modules" || client.APIKey != "example-key" {
			t.Fatal("configured vehicle client changed")
		}
	}
	for _, response := range []string{`[]`, `null`} {
		service, fixture := newV5VehicleFixture(http.MethodPost, "/assign", nil, `{"assigned_member_id":0,"expires_at":0}`, response)
		result, err := service.AssignTemporary(&vehicles.TemporaryAssignmentParams{AssignedMemberID: json.RawMessage(`0`), ExpiresAt: json.RawMessage(`0`)})
		if err != nil || len(result) != 0 || (result == nil) != (response == `null`) || fixture.calls != 1 {
			t.Fatal("assignment omissions, explicit zero or empty-array semantics changed")
		}
	}
}

func TestV5VehiclesExecuteOrder(t *testing.T) {
	for _, orderID := range []string{`9007199254740993`, `"9007199254740993"`} {
		params := &vehicles.VehicleOrderParams{VehicleID: "synthetic +&?=\"雪", Latitude: 0, Longitude: -45.123456789}
		before := *params
		service, fixture := newV5VehicleFixture(http.MethodPost, "/execute", nil,
			`{"vehicle_id":"synthetic +&?=\"雪","lat":0,"lng":-45.123456789}`, `{"vehicle_id":"synthetic","order_id":`+orderID+`}`)
		result, err := service.ExecuteOrder(params)
		if err != nil || result == nil || result.VehicleID != "synthetic" || result.OrderID.String() != "9007199254740993" || fixture.calls != 1 || !reflect.DeepEqual(*params, before) {
			t.Fatal("execution request, zero coordinate, response precision or ownership changed")
		}
	}
}

func TestV5VehiclesActionsInvalidInput(t *testing.T) {
	service, fixture := newV5VehicleFixture("", "", nil, "", "")
	if _, err := service.AssignTemporary(nil); err == nil {
		t.Fatal("nil assignment accepted")
	}
	for _, invalid := range []json.RawMessage{nil, json.RawMessage(`null`), json.RawMessage(`true`), json.RawMessage(`{}`), json.RawMessage(`[]`), json.RawMessage(`1.5`), json.RawMessage(`1e3`), json.RawMessage(`""`), json.RawMessage(`"not-integer"`), json.RawMessage(`01`)} {
		for _, params := range []*vehicles.TemporaryAssignmentParams{
			{AssignedMemberID: invalid, ExpiresAt: json.RawMessage(`1`)},
			{AssignedMemberID: json.RawMessage(`1`), ExpiresAt: invalid},
		} {
			if _, err := service.AssignTemporary(params); err == nil {
				t.Fatal("invalid assignment number accepted")
			}
		}
	}
	for _, params := range []*vehicles.VehicleOrderParams{nil, {}, {VehicleID: "synthetic", Latitude: math.NaN()}, {VehicleID: "synthetic", Longitude: math.Inf(1)}} {
		if _, err := service.ExecuteOrder(params); err == nil {
			t.Fatal("invalid execution input accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid action reached the transport")
	}
}

func TestV5VehiclesActionsErrors(t *testing.T) {
	cause := errors.New("synthetic transport detail")
	for _, action := range []string{"assign", "execute"} {
		for _, failure := range []string{"transport", "http", "201", "json", "read", "http-read", "redirect"} {
			t.Run(action+"/"+failure, func(t *testing.T) {
				payload := `{"assigned_member_id":7,"expires_at":1900000000}`
				if action == "execute" {
					payload = `{"vehicle_id":"synthetic","lat":0,"lng":0}`
				}
				service, fixture := newV5VehicleFixture(http.MethodPost, "/"+action, nil, payload, `{`)
				body := &v5VehicleObservedBody{reader: strings.NewReader(fixture.response)}
				fixture.responseBody = body
				switch failure {
				case "transport":
					fixture.transportErr = cause
				case "http", "http-read":
					fixture.status = http.StatusBadGateway
				case "201":
					fixture.status = http.StatusCreated
				case "redirect":
					fixture.status = http.StatusTemporaryRedirect
					fixture.responseHeader = http.Header{"Location": {"https://elsewhere.invalid/replay"}}
				}
				if failure == "read" || failure == "http-read" {
					body.reader = v5VehicleReadFailure{}
				}
				redirects := 0
				policy := errors.New("caller redirect policy")
				service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error {
					redirects++
					return policy
				}
				var err error
				if action == "assign" {
					var result []vehicles.TemporaryAssignment
					result, err = service.AssignTemporary(&vehicles.TemporaryAssignmentParams{AssignedMemberID: json.RawMessage(`7`), ExpiresAt: json.RawMessage(`1900000000`)})
					if result != nil {
						t.Fatal("assignment returned data on failure")
					}
				} else {
					var result *vehicles.VehicleOrder
					result, err = service.ExecuteOrder(&vehicles.VehicleOrderParams{VehicleID: "synthetic"})
					if result != nil {
						t.Fatal("execution returned data on failure")
					}
				}
				if err == nil || fixture.calls != 1 || redirects != 0 || (failure != "transport" && !body.closed) || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 {
					t.Fatal("action failure replayed, lost closure or changed caller policy")
				}
				switch failure {
				case "transport":
					var urlErr *url.Error
					if !errors.Is(err, cause) || !errors.As(err, &urlErr) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
						t.Fatal("action transport error lost its cause or exposed details")
					}
				case "read", "http-read":
					if !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatal("action read error was lost")
					}
				case "json":
					var syntaxErr *json.SyntaxError
					if !errors.As(err, &syntaxErr) {
						t.Fatal("action JSON error was lost")
					}
				default:
					var httpErr *vehicles.HTTPError
					if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != fixture.status || string(httpErr.Body) != fixture.response {
						t.Fatal("action HTTP status or raw error body was lost")
					}
				}
			})
		}
	}
}

func ExampleV5Service_AssignTemporary() {
	// A synthetic transport validates the request without assigning a real vehicle.
	service, _ := newV5VehicleFixture(http.MethodPost, "/assign", nil,
		`{"vehicle_id":"synthetic-vehicle","assigned_member_id":7,"expires_at":1900000000,"force-assignment":false}`,
		`[{"vehicle_id":"synthetic-vehicle","expires_at":"2030-03-17 17:46:40","original_member_id":5,"assigned_member_id":7}]`)
	id, force := "synthetic-vehicle", false
	assignments, err := service.AssignTemporary(&vehicles.TemporaryAssignmentParams{
		VehicleID: &id, AssignedMemberID: json.RawMessage(`7`), ExpiresAt: json.RawMessage(`1900000000`), ForceAssignment: &force,
	})
	if err != nil {
		fmt.Println("Assignment failed:", err)
		return
	}
	for _, assignment := range assignments {
		fmt.Printf("%s assigned to %s\n", assignment.VehicleID, assignment.AssignedMemberID)
	}
	// Output: synthetic-vehicle assigned to 7
}

func ExampleV5Service_ExecuteOrder() {
	// This in-memory response never executes a real order or contacts a provider.
	service, _ := newV5VehicleFixture(http.MethodPost, "/execute", nil,
		`{"vehicle_id":"synthetic-vehicle","lat":0,"lng":-45.5}`, `{"vehicle_id":"synthetic-vehicle","order_id":9007199254740993}`)
	order, err := service.ExecuteOrder(&vehicles.VehicleOrderParams{VehicleID: "synthetic-vehicle", Latitude: 0, Longitude: -45.5})
	if err != nil {
		fmt.Println("Execution failed:", err)
		return
	}
	fmt.Printf("%s order %s\n", order.VehicleID, order.OrderID)
	// Output: synthetic-vehicle order 9007199254740993
}
