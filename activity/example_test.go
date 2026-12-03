package activity_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/activity"
)

// activityExampleServer supplies synthetic responses so the examples run offline.
func activityExampleServer(method, path string, query url.Values, body map[string]string, response string) *httptest.Server {
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.Path != path || !reflect.DeepEqual(r.URL.Query(), query) {
			http.Error(w, "unexpected example request", http.StatusBadRequest)
			return
		}
		if body != nil {
			var got map[string]string
			if r.Header.Get("Content-Type") != "application/json" ||
				json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, body) {
				http.Error(w, "unexpected example body", http.StatusBadRequest)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, response)
	}))
}

func ExampleService_Get() {
	server := activityExampleServer(http.MethodGet, "/api/get_activities.php",
		url.Values{"activity_type": {"user_message"}, "limit": {"2"}}, nil,
		`{"results":[{"activity_id":"activity-1","activity_type":"user_message","activity_message":"Dispatch shift started."},{"activity_id":"activity-2","activity_type":"user_message","activity_message":"Warehouse loading completed."}],"total":2}`)
	defer server.Close()
	service := &activity.Service{
		Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL),
	}

	items, err := service.Get(&activity.Query{Type: activity.UserMessage, Limit: 2})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, item := range items {
		fmt.Printf("%s: %s\n", item.ID, item.Message)
	}
	// Output:
	// activity-1: Dispatch shift started.
	// activity-2: Warehouse loading completed.
}

func ExampleService_Log_customActivity() {
	server := activityExampleServer(http.MethodPost, "/api.v4/activity_feed.php", url.Values{},
		map[string]string{"activity_type": "user_message", "activity_message": "Warehouse loading completed."},
		`{"status":true}`)
	defer server.Close()
	service := &activity.Service{
		Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL),
	}

	// An empty route argument omits route association from this request.
	if err := service.Log("Warehouse loading completed.", ""); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Custom activity logged.")
	// Output: Custom activity logged.
}

func ExampleService_Log_specificMessage() {
	server := activityExampleServer(http.MethodPost, "/api.v4/activity_feed.php", url.Values{},
		map[string]string{"activity_type": "user_message", "activity_message": "Driver reached the delivery area."},
		`{"status":true}`)
	defer server.Close()
	service := &activity.Service{
		Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL),
	}

	// Log also accepts a specific message without a route association.
	message := "Driver reached the delivery area."
	if err := service.Log(message, ""); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("Message logged: %s\n", message)
	// Output: Message logged: Driver reached the delivery area.
}
