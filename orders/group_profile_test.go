package orders_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

const groupProfilePath = "/api/v5.0/orders/aggregation/assign-optimization-profile"

func TestAssignOptimizationProfile(t *testing.T) {
	const profile = "profile /車"
	const group = "9007199254740993"
	const payload = `{"group_id":"9007199254740993","optimization_profile_id":"profile /車"}`
	for _, reply := range [][]byte{[]byte(" \n{\"id\":9007199254740993}\t"), []byte("accepted"), {0, 255, 0}, {}} {
		s, body, calls := ordersPostFixture(groupProfilePath, payload, 200, bytes.NewReader(reply))
		result, err := s.AssignOptimizationProfile(profile, group)
		if err != nil || !bytes.Equal(result, reply) || *calls != 1 || !body.closed {
			t.Fatalf("assignment response = %v, %v", result, err)
		}
	}
	for _, status := range []int{307, 401, 503} {
		s, body, calls := ordersPostFixture(groupProfilePath, payload, status, strings.NewReader("problem"))
		result, err := s.AssignOptimizationProfile(profile, group)
		var failure *orders.PlatformHTTPError
		if result != nil || !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status ||
			string(failure.Body) != "problem" || *calls != 1 || !body.closed {
			t.Fatalf("HTTP %d = (%v, %v)", status, result, err)
		}
	}
	s, body, calls := ordersPostFixture(groupProfilePath, payload, 200, io.MultiReader(strings.NewReader("partial"), updatesReadError{}))
	if result, err := s.AssignOptimizationProfile(profile, group); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
		t.Fatal("partial assignment response accepted")
	}
	s, _, calls = ordersPostFixture(groupProfilePath, "", 200, strings.NewReader(""))
	for _, pair := range [][2]string{{"", group}, {profile, ""}} {
		if result, err := s.AssignOptimizationProfile(pair[0], pair[1]); result != nil || err == nil || *calls != 0 {
			t.Fatal("missing assignment ID reached transport")
		}
	}
}

func ExampleV5Service_AssignOptimizationProfile() {
	const payload = `{"group_id":"group-one","optimization_profile_id":"profile-one"}`
	s, _, _ := ordersPostFixture(groupProfilePath, payload, 200, strings.NewReader(`{"status":true}`))
	reply, err := s.AssignOptimizationProfile("profile-one", "group-one")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(reply))
	// Output: {"status":true}
}
