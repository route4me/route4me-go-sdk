package analysis_test

import (
	"fmt"

	"github.com/route4me/route4me-go-sdk/analysis"
)

// All examples use the exact-request in-memory transport in analysis_test.go.
// It never delegates to a network transport. The responses are synthetic.
func ExampleService_GetReport() {
	f := newFixture("https://example.invalid", operations()[0], 200, []byte(`{"metadata":{}}`))
	response, err := f.service.GetReport("report", nil)
	if err != nil {
		fmt.Println("report request failed")
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"metadata":{}}
}

func ExampleService_GetMemberSummary() {
	f := newFixture("https://example.invalid", operations()[1], 200, []byte(`{"savings_summary":{}}`))
	response, err := f.service.GetMemberSummary("0", nil)
	if err != nil {
		fmt.Println("member summary request failed")
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"savings_summary":{}}
}

func ExampleService_GetOriginalRouteSummary() {
	f := newFixture("https://example.invalid", operations()[2], 200, []byte(`{"statistics":{}}`))
	response, err := f.service.GetOriginalRouteSummary("route", nil)
	if err != nil {
		fmt.Println("original route summary request failed")
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"statistics":{}}
}

func ExampleService_GetAnalyzedRouteSummary() {
	f := newFixture("https://example.invalid", operations()[3], 200, []byte(`{"aggregate_analysis_summary":{}}`))
	response, err := f.service.GetAnalyzedRouteSummary("route", nil)
	if err != nil {
		fmt.Println("analyzed route summary request failed")
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"aggregate_analysis_summary":{}}
}

func ExampleService_GetMonitoring() {
	f := newFixture("https://example.invalid", operations()[4], 200, []byte(`{"data":[],"recordsTotal":0,"recordsFiltered":0}`))
	response, err := f.service.GetMonitoring(&analysis.MonitoringQuery{Start: "0", Length: "0", TSFrom: "0", TSTo: "0"})
	if err != nil {
		fmt.Println("monitoring request failed")
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"data":[],"recordsTotal":0,"recordsFiltered":0}
}

func ExampleService_DownloadReport() {
	// These four synthetic bytes are not a real report or spreadsheet.
	f := newFixture("https://example.invalid", operations()[5], 200, []byte{0x50, 0x4b, 0, 0xff})
	response, err := f.service.DownloadReport(&analysis.ReportDownloadQuery{MemberID: "0", FromTS: "0", TrimTS: "0", Format: ""})
	if err != nil {
		fmt.Println("report download failed")
		return
	}
	fmt.Println(response.StatusCode, len(response.Body))
	// Output: 200 4
}

func ExampleService_DownloadRoutesComparisonReport() {
	f := newFixture("https://example.invalid", operations()[6], 200, []byte{0x50, 0x4b, 0, 0xff})
	response, err := f.service.DownloadRoutesComparisonReport("route", "")
	if err != nil {
		fmt.Println("comparison report download failed")
		return
	}
	fmt.Println(response.StatusCode, len(response.Body))
	// Output: 200 4
}
