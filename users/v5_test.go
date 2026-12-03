package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

const memberSettingsPath = "/api/v5.0/member-configuration-settings"

func TestV5MemberConfigurationSettings(t *testing.T) {
	if service := users.NewV5Service("example-key"); service.Client.BaseURL != "https://wh.route4me.com/modules" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default base URL or timeout")
	}
	t.Run("list", func(t *testing.T) {
		client := userReadService(t, "/modules"+memberSettingsPath, url.Values{}, http.StatusOK,
			`{"result":"OK","data":[{"member_id":9007199254740993,"config_key":"distance_unit","config_value":"km","is_hidden_value":false,"can_unhide_value":true},{"member_id":"42","config_key":"week_start","config_value":"Monday"}]}`).Client
		service := users.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
		service.Client.Client.Transport = client.Client.Transport
		got, err := service.GetMemberConfigurationSettings(nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Result != "OK" || len(got.Data) != 2 {
			t.Fatal("unexpected result or number of settings")
		}
		first, second := got.Data[0], got.Data[1]
		if first.MemberID.String() != "9007199254740993" || first.ConfigKey != "distance_unit" || first.ConfigValue != "km" ||
			first.IsHiddenValue == nil || *first.IsHiddenValue || first.CanUnhideValue == nil || !*first.CanUnhideValue {
			t.Error("incorrect member ID, setting, or visibility flags")
		}
		if second.MemberID.String() != "42" || second.IsHiddenValue != nil || second.CanUnhideValue != nil {
			t.Error("incorrect quoted ID or missing visibility flags")
		}
	})
	t.Run("filters", func(t *testing.T) {
		key, selector := "units +/?&=", ""
		want := url.Values{"config_key": {key}, "mcs": {selector}}
		client := userReadService(t, memberSettingsPath, want, http.StatusOK, `{"status":"OK","data":[]}`).Client
		service := &users.V5Service{Client: client}
		got, err := service.GetMemberConfigurationSettings(&users.MemberConfigurationQuery{MCS: &selector, ConfigKey: &key})
		if err != nil || got.Status != "OK" || got.Data == nil || len(got.Data) != 0 {
			t.Fatalf("filtered settings = %v, error = %v", got, err)
		}
	})
	t.Run("invalid JSON", func(t *testing.T) {
		client := userReadService(t, memberSettingsPath, url.Values{}, http.StatusOK, "{").Client
		service := &users.V5Service{Client: client}
		if got, err := service.GetMemberConfigurationSettings(nil); err == nil || got != nil {
			t.Error("expected a decoding error")
		}
	})
	t.Run("HTTP error", func(t *testing.T) {
		client := userReadService(t, memberSettingsPath, url.Values{}, http.StatusForbidden, "").Client
		service := &users.V5Service{Client: client}
		if got, err := service.GetMemberConfigurationSettings(nil); !errors.Is(err, route4me.InvalidStatusCode) || got != nil {
			t.Error("expected the SDK status error")
		}
	})
	t.Run("transport error", func(t *testing.T) {
		want := errors.New("offline transport failure")
		service := users.NewV5Service("example-key")
		service.Client.Client.Transport = userReadTransport(func(*http.Request) (*http.Response, error) { return nil, want })
		if got, err := service.GetMemberConfigurationSettings(nil); !errors.Is(err, want) || got != nil {
			t.Error("expected the transport error")
		}
	})
}

func ExampleV5Service_GetMemberConfigurationSettings() {
	key := "distance_unit"
	fixture, closeServer := userReadExample(memberSettingsPath, url.Values{"config_key": {key}},
		`{"result":"OK","data":[{"member_id":42,"config_key":"distance_unit","config_value":"km"}]}`)
	defer closeServer()
	service := &users.V5Service{Client: fixture.Client}
	settings, err := service.GetMemberConfigurationSettings(&users.MemberConfigurationQuery{ConfigKey: &key})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, setting := range settings.Data {
		fmt.Println(setting.MemberID, setting.ConfigKey, setting.ConfigValue)
	}
	// Output: 42 distance_unit km
}
