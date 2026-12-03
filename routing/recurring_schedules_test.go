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
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

const definitionsPath = "/modules/api/v5.0/recurring-routes/schedules"
const definitionsJSON = `{"data":[{"schedule_uid":"daily","root_member_id":9007199254740993,"name":"Weekday","advance_interval":0,"advance_schedule_interval_days":0,"schedule_blacklist":[],"timezone":"UTC","schedule":"daily"},{"schedule_uid":"other","schedule":[{"enabled":true}]}]}`

func TestRecurringRoutesDefinitions(t *testing.T) {
	zero, empty := 0, ""
	dates := []string{}
	definition := &routing.RecurringSchedule{
		ScheduleUID: "inside", Name: &empty, AdvanceInterval: &zero,
		AdvanceScheduleIntervalDays: &zero, ScheduleBlacklist: &dates, Rule: json.RawMessage(`"daily"`),
	}
	const changes = `"name":"","advance_interval":0,"advance_schedule_interval_days":0,"schedule_blacklist":[],"schedule":"daily"}`
	for _, tc := range []struct {
		name, method, path, body string
		call                     func(*routing.RecurringRoutesService) ([]routing.RecurringSchedule, error)
	}{
		{"list", http.MethodGet, definitionsPath, "", (*routing.RecurringRoutesService).ListSchedules},
		{"get", http.MethodGet, definitionsPath + "/a%2Fb%3F", "", func(s *routing.RecurringRoutesService) ([]routing.RecurringSchedule, error) {
			return s.GetSchedule("a/b?")
		}},
		{"create", http.MethodPost, definitionsPath, `{"schedule_uid":"inside",` + changes, func(s *routing.RecurringRoutesService) ([]routing.RecurringSchedule, error) {
			return s.CreateSchedule(definition)
		}},
		{"update", http.MethodPut, definitionsPath + "/a%2Fb%3F", "{" + changes, func(s *routing.RecurringRoutesService) ([]routing.RecurringSchedule, error) {
			return s.UpdateSchedule("a/b?", definition)
		}},
		{"array rule", http.MethodPost, definitionsPath, `{"schedule":[{"enabled":true}]}`, func(s *routing.RecurringRoutesService) ([]routing.RecurringSchedule, error) {
			return s.CreateSchedule(&routing.RecurringSchedule{Rule: json.RawMessage(`[{"enabled":true}]`)})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := routing.NewRecurringRoutesServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
			calls := 0
			service.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != tc.method || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != tc.path || !reflect.DeepEqual(r.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) {
					t.Fatal("unexpected schedule definition request")
				}
				var body []byte
				if r.Body != nil {
					defer r.Body.Close()
					var err error
					body, err = io.ReadAll(r.Body)
					if err != nil {
						t.Fatal(err)
					}
				}
				if strings.TrimSpace(string(body)) != tc.body || (tc.body != "" && r.Header.Get("Content-Type") != "application/json") {
					t.Fatalf("unexpected body %q or content type %q", body, r.Header.Get("Content-Type"))
				}
				return calendarResponse(http.StatusOK, definitionsJSON), nil
			})
			got, err := tc.call(service)
			if err != nil || calls != 1 || len(got) != 2 {
				t.Fatalf("got %+v, calls %d, err %v", got, calls, err)
			}
			a, b := got[0], got[1]
			if a.ScheduleUID != "daily" || a.Name == nil || *a.Name != "Weekday" || a.RootMemberID == nil || *a.RootMemberID != 9007199254740993 || a.Timezone == nil || *a.Timezone != "UTC" ||
				a.ScheduleBlacklist == nil || *a.ScheduleBlacklist == nil || len(*a.ScheduleBlacklist) != 0 || a.AdvanceInterval == nil || *a.AdvanceInterval != 0 ||
				a.AdvanceScheduleIntervalDays == nil || *a.AdvanceScheduleIntervalDays != 0 || string(a.Rule) != `"daily"` || b.ScheduleBlacklist != nil || string(b.Rule) != `[{"enabled":true}]` {
				t.Fatalf("unexpected schedule definitions %+v", got)
			}
			if definition.ScheduleUID != "inside" {
				t.Fatal("update mutated the supplied definition")
			}
		})
	}
}

func TestRecurringRoutesDefinitionErrors(t *testing.T) {
	service := routing.NewRecurringRoutesService("sample")
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached the transport")
		return nil, nil
	})
	for _, id := range []string{"", ".", ".."} {
		if got, err := service.GetSchedule(id); got != nil || err == nil {
			t.Fatal("expected missing or invalid schedule UID")
		}
		if got, err := service.UpdateSchedule(id, &routing.RecurringSchedule{}); got != nil || err == nil {
			t.Fatal("expected invalid update UID")
		}
	}
	if got, err := service.CreateSchedule(nil); got != nil || err == nil {
		t.Fatal("expected missing schedule")
	}
	if got, err := service.UpdateSchedule("daily", nil); got != nil || err == nil {
		t.Fatal("expected missing changes")
	}
	for _, tc := range []struct {
		status int
		body   string
	}{
		{200, `{"data":[]}`}, {200, `{"data":null}`}, {200, "{"}, {400, `{"errors":["invalid definition"]}`}, {503, "unavailable"},
	} {
		service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
			return calendarResponse(tc.status, tc.body), nil
		})
		got, err := service.ListSchedules()
		switch tc.body {
		case `{"data":[]}`:
			if err != nil || got == nil || len(got) != 0 {
				t.Fatalf("empty response = %+v, %v", got, err)
			}
		case `{"data":null}`:
			if err != nil || got != nil {
				t.Fatalf("null response = %+v, %v", got, err)
			}
		default:
			if got != nil || err == nil || (tc.status == 400 && err.Error() != "invalid definition") || (tc.status == 503 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("error response = %+v, %v", got, err)
			}
		}
	}
}

func scheduleDefinitionExample() *routing.RecurringRoutesService {
	service := routing.NewRecurringRoutesService("sample")
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, `{"data":[{"schedule_uid":"daily","name":"Weekday"}]}`), nil
	})
	return service
}

func ExampleRecurringRoutesService_ListSchedules() {
	schedules, err := scheduleDefinitionExample().ListSchedules()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, schedule := range schedules {
		fmt.Println(schedule.ScheduleUID)
	}
	// Output: daily
}

func ExampleRecurringRoutesService_GetSchedule() {
	schedules, err := scheduleDefinitionExample().GetSchedule("daily")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*schedules[0].Name)
	// Output: Weekday
}

func ExampleRecurringRoutesService_CreateSchedule() {
	name, zone := "Weekday", "UTC"
	schedules, err := scheduleDefinitionExample().CreateSchedule(&routing.RecurringSchedule{
		Name: &name, Timezone: &zone, Rule: json.RawMessage(`[{"enabled":true,"mode":"daily","daily":{"every":1}}]`),
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(schedules[0].ScheduleUID)
	// Output: daily
}

func ExampleRecurringRoutesService_UpdateSchedule() {
	name := "Weekday"
	schedules, err := scheduleDefinitionExample().UpdateSchedule("daily", &routing.RecurringSchedule{Name: &name})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*schedules[0].Name)
	// Output: Weekday
}
