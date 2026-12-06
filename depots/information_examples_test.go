package depots_test

import "fmt"

func ExampleJobService_GetChannel() {
	service, _ := newJobReadFixture("", jobReadCases[4], "", []byte(`{"channel":"sample"}`))
	response, err := service.GetChannel()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: {"channel":"sample"}
}

func ExampleJobService_GetDocumentation() {
	service, _ := newJobReadFixture("", jobReadCases[5], "", []byte(`{"info":{"title":"Depot API"},"paths":{}}`))
	response, err := service.GetDocumentation()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: {"info":{"title":"Depot API"},"paths":{}}
}

func ExampleJobService_GetDepotRoutes() {
	service, _ := newJobReadFixture("", jobReadCases[6], "depot-a", []byte(`{"routes":[]}`))
	response, err := service.GetDepotRoutes("depot-a")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response.Body))
	// Output: {"routes":[]}
}
