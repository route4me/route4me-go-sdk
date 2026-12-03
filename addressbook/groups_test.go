package addressbook_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk/addressbook"
)

func TestAddressBookGroupsErrors(t *testing.T) {
	operations := []struct {
		name, method, body string
		query              url.Values
		call               func(*addressbook.Service) error
	}{
		{name: "create", method: http.MethodPost, body: `{"group_name":"Example"}`,
			call: func(s *addressbook.Service) error {
				_, err := s.AddGroup(&addressbook.Group{Name: "Example"})
				return err
			}},
		{name: "get", method: http.MethodGet, query: url.Values{"group_id": []string{"group-1"}},
			call: func(s *addressbook.Service) error { _, err := s.GetGroup("group-1"); return err }},
		{name: "list", method: http.MethodGet,
			call: func(s *addressbook.Service) error { _, err := s.GetGroups(nil); return err }},
		{name: "update", method: http.MethodPut, body: `{"group_id":"group-1","group_name":"Example"}`,
			call: func(s *addressbook.Service) error {
				_, err := s.UpdateGroup(&addressbook.Group{ID: "group-1", Name: "Example"})
				return err
			}},
		{name: "delete", method: http.MethodDelete, body: `{"group_id":"group-1"}`,
			call: func(s *addressbook.Service) error { _, err := s.DeleteGroup("group-1"); return err }},
	}
	transportErr := errors.New("synthetic transport failure")
	for _, operation := range operations {
		for _, failure := range []string{"transport", "http", "invalid JSON"} {
			t.Run(operation.name+"/"+failure, func(t *testing.T) {
				service, fixture := newGroupFixture(operation.method, operation.query, operation.body, "{")
				switch failure {
				case "transport":
					fixture.transportErr = transportErr
				case "http":
					fixture.status = http.StatusBadRequest
					fixture.response = `{"errors":["group unavailable"]}`
				}
				err := operation.call(service)
				if err == nil || fixture.calls != 1 {
					t.Fatalf("calls = %d, error = %v", fixture.calls, err)
				}
				switch failure {
				case "transport":
					if !errors.Is(err, transportErr) {
						t.Fatalf("transport error was lost: %v", err)
					}
				case "http":
					if err.Error() != "group unavailable" {
						t.Fatalf("API error was lost: %v", err)
					}
				case "invalid JSON":
					var syntaxErr *json.SyntaxError
					if !errors.As(err, &syntaxErr) {
						t.Fatalf("expected JSON syntax error, got %v", err)
					}
				}
			})
		}
	}
}

func TestAddressBookGroupsRequiredInput(t *testing.T) {
	service, fixture := newGroupFixture("", nil, "", "")
	checks := []func() error{
		func() error { _, err := service.GetGroup(""); return err },
		func() error { _, err := service.AddGroup(nil); return err },
		func() error { _, err := service.UpdateGroup(nil); return err },
		func() error { _, err := service.UpdateGroup(&addressbook.Group{}); return err },
		func() error { _, err := service.DeleteGroup(""); return err },
	}
	for i, check := range checks {
		if err := check(); err == nil {
			t.Errorf("invalid input %d returned no error", i)
		}
	}
	if fixture.calls != 0 {
		t.Fatalf("invalid input sent %d requests", fixture.calls)
	}
}

func TestAddressBookGroupsResponseValues(t *testing.T) {
	service, fixture := newGroupFixture(http.MethodGet, nil, "",
		`[{"group_id":"first","member_id":1234567890123456789,"group_icon":null,"valid":false},{"group_id":"second","member_id":"1234567890123456789","valid":true}]`)
	groups, err := service.GetGroups(nil)
	if err != nil || len(groups) != 2 || fixture.calls != 1 {
		t.Fatalf("groups = %#v, calls = %d, error = %v", groups, fixture.calls, err)
	}
	for _, group := range groups {
		if group.MemberID.String() != "1234567890123456789" {
			t.Errorf("member ID changed: %s", group.MemberID)
		}
	}
	if groups[0].Valid == nil || *groups[0].Valid || groups[0].Icon != "" || groups[1].Valid == nil || !*groups[1].Valid {
		t.Fatalf("unexpected optional fields: %#v", groups)
	}
	service, _ = newGroupFixture(http.MethodGet, nil, "", `[]`)
	if groups, err := service.GetGroups(&addressbook.GroupQuery{}); err != nil || len(groups) != 0 {
		t.Fatalf("empty page = %#v, error = %v", groups, err)
	}
	service, _ = newGroupFixture(http.MethodDelete, nil, `{"group_id":"group-1"}`, `{"status":false}`)
	if deleted, err := service.DeleteGroup("group-1"); err != nil || deleted {
		t.Fatalf("delete status = %v, error = %v", deleted, err)
	}
}

func TestAddressBookGroupsFilterValues(t *testing.T) {
	valid := false
	group := &addressbook.Group{
		ID: "group-1", Valid: &valid,
		Filter: &addressbook.GroupFilter{Condition: "AND", Rules: []addressbook.GroupRule{
			{Field: "address_1", Operator: "equal", Value: ""},
			{Field: "custom", Operator: "equal", Value: false},
			{Field: "count", Operator: "equal", Value: 0},
			{ID: "range", Field: "count", Type: "integer", Input: "text", Operator: "between", Value: []int{0, 2}},
		}},
	}
	body := `{"group_id":"group-1","valid":false,"filter":{"condition":"AND","rules":[{"field":"address_1","operator":"equal","value":""},{"field":"custom","operator":"equal","value":false},{"field":"count","operator":"equal","value":0},{"id":"range","field":"count","type":"integer","input":"text","operator":"between","value":[0,2]}]}}`
	service, fixture := newGroupFixture(http.MethodPut, nil, body, body)
	updated, err := service.UpdateGroup(group)
	if err != nil || fixture.calls != 1 || updated.Filter == nil || len(updated.Filter.Rules) != 4 {
		t.Fatalf("updated = %#v, calls = %d, error = %v", updated, fixture.calls, err)
	}
	if group.Filter.Rules[0].Value != "" || group.Valid == nil || *group.Valid {
		t.Fatal("caller payload was changed")
	}
	group.Filter.Rules[0].Value = func() {}
	service, fixture = newGroupFixture("", nil, "", "")
	if _, err := service.AddGroup(group); err == nil || fixture.calls != 0 {
		t.Fatalf("invalid JSON value: calls = %d, error = %v", fixture.calls, err)
	}
}
