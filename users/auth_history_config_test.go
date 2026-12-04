package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

const authHistoryConfigPath = "/api/v5.0/auth-history/apiconf"

func TestV5AuthHistoryConfig(t *testing.T) {
	const payload = `{"api_capabilities":{"sortable_fields":["time","member","time"],"filterable_fields":[],"search":false},"api_preferences":{"partial_load":false,"simple_pagination":true}}`
	service := &users.V5Service{Client: userReadService(t, "/modules"+authHistoryConfigPath, url.Values{}, http.StatusOK, payload).Client}
	service.Client.BaseURL += "/modules"
	config, err := service.GetAuthHistoryConfig()
	if err != nil || config == nil || config.Capabilities == nil || config.Preferences == nil {
		t.Fatalf("configuration = %v, %v", config, err)
	}
	c, p := config.Capabilities, config.Preferences
	if !reflect.DeepEqual(c.SortableFields, []string{"time", "member", "time"}) || c.FilterableFields == nil || len(c.FilterableFields) != 0 ||
		c.Search == nil || *c.Search || p.ForceServerSideSearch != nil || p.PartialLoad == nil || *p.PartialLoad || p.SimplePagination == nil || !*p.SimplePagination {
		t.Fatalf("capabilities or preferences changed: %+v %+v", c, p)
	}
	service.Client = userReadService(t, authHistoryConfigPath, url.Values{}, http.StatusOK, `{"api_capabilities":null,"api_preferences":{}}`).Client
	config, err = service.GetAuthHistoryConfig()
	if err != nil || config == nil || config.Capabilities != nil || config.Preferences == nil {
		t.Fatal("missing and empty configuration groups were lost")
	}
}

func TestV5AuthHistoryConfigErrors(t *testing.T) {
	for _, payload := range []string{"null", `[]`, `{"api_capabilities":{"search":12}}`, "{} trailing"} {
		service := &users.V5Service{Client: userReadService(t, authHistoryConfigPath, url.Values{}, http.StatusOK, payload).Client}
		if got, err := service.GetAuthHistoryConfig(); got != nil || err == nil {
			t.Fatalf("unexpected configuration: %v, %v", got, err)
		}
	}
	service := &users.V5Service{Client: userReadService(t, authHistoryConfigPath, url.Values{}, http.StatusForbidden, "").Client}
	if got, err := service.GetAuthHistoryConfig(); got != nil || !errors.Is(err, route4me.InvalidStatusCode) {
		t.Fatalf("unexpected HTTP failure: %v, %v", got, err)
	}
}

func ExampleV5Service_GetAuthHistoryConfig() {
	fixture, closeServer := userReadExample(authHistoryConfigPath, url.Values{}, `{"api_capabilities":{"sortable_fields":["timestamp","member_id"]}}`)
	defer closeServer()
	service := &users.V5Service{Client: fixture.Client}
	config, err := service.GetAuthHistoryConfig()
	if err != nil {
		fmt.Println(err)
		return
	}
	if config.Capabilities != nil {
		fmt.Println(config.Capabilities.SortableFields)
	}
	// Output: [timestamp member_id]
}
