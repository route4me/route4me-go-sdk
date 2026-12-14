# Go SDK performance workloads

Use this map to select a benchmark that exercises the public call you are changing. The reference revision is [`9c75e8d8`](https://github.com/route4me/route4me-go-sdk/tree/9c75e8d8cdc51c5e6f84bcb74f36d9aa81f30c3d). **Every row is unmeasured at this baseline.** The last column names existing benchmark source or identifies a package with only indirect coverage. A shared client benchmark measures part of a service call. Package-specific response decoding, validation and pagination can add other costs.

| Package | Representative entry point and work performed | Benchmark source at the reference revision |
| --- | --- | --- |
| `route4me` | `NewClient`, `Do`, `DoNoDecode` and status/header variants construct a client, serialize a query or body, read a reply and optionally decode JSON. | `BenchmarkClientConstruction`, `BenchmarkClientSyntheticCall`, `BenchmarkDefaultRequestQuery`, `BenchmarkSingleKeyRequestQuery`, `BenchmarkRequestSerialization`, `BenchmarkReusedClientTransport`. |
| `activity` | `Get` and `GetFeed` read activity records. The OA feed also exposes raw response data. | Shared request/response coverage only. |
| `addressbook` | `V5Service.ListPage` reads a caller-selected page and decodes contact records. Page sequences include fragmented bodies. | `BenchmarkContactPagination`. |
| `algos` | `GetAll` uses the shared GET and JSON decoder for the algorithm directory. | Shared GET coverage only. |
| `analysis` | `GetReport` reads a summary. `DownloadReport` reads report bytes. | No dedicated summary or download benchmark. |
| `customers` | `Create` serializes a customer. `List` posts a query and decodes list items. | Shared body construction and response reading only. |
| `depots` | `Service.List` reads OA depot records. `JobService.Download` reads a separate job resource. | No dedicated depot or job benchmark. |
| `detectedroutes` | `List` encodes member and query options and reads OA audit records. | No dedicated audit-list benchmark. |
| `driverreviews` | `List` decodes a page. `Create` and `Update` serialize review parameters. | No dedicated review request or decode benchmark. |
| `facilities` | `List` builds a query from optional fields before decoding a page. | `BenchmarkFacilityQuery` covers query construction. |
| `fileuploads` | `Upload` reads a caller-supplied file into a multipart request. `Preview` reads the raw reply. | No file-specific benchmark. The shared form writer exercises a different payload. |
| `geocoding` | `GetGeocodes` decodes match fields. `BatchGeocode` posts a newline-delimited address form. | No dedicated geocoding benchmark. |
| `notes` | `GetByRoute` decodes a page of notes including timestamps with multiple wire representations. | `BenchmarkNoteNumericTimestamps` covers timestamp decoding. |
| `optimizationprofiles` | `List` reads a collection. `SaveEntities` writes caller-supplied JSON. | No dedicated profile benchmark. |
| `orders` | `GetAll` returns decoded orders and a count. The same payload can be read through the shared raw client. | `BenchmarkOrderListResponse`. |
| `podworkflows` | `List` reads a page. `Create` and `Update` accept workflow JSON. | No dedicated workflow benchmark. |
| `routing` | `V5Service.GetRoute` decodes route detail. List methods encode filters. Route models are also decoded in tracking workloads. | `BenchmarkV5RouteDetailRead`, `BenchmarkRouteListRequestBuild`. |
| `statistics` | `GetRoutesCreated` and related count methods encode filters and read grouped OA results. | No dedicated statistics benchmark. |
| `stops` | `Detect` sends caller-supplied trace JSON and reads the detector response. | No dedicated trace benchmark. |
| `telematics` | Token queries encode one credential field. Vendor comparison builds a request from a collection of IDs. | `BenchmarkAPITokenQuery`, `BenchmarkVendorComparison`. |
| `territories` | Avoidance-zone methods read lists. Automatic-territory result processing handles response bytes and headers. | `BenchmarkAutomaticTerritoriesResultHeaders` covers the result path. |
| `tracking` | `GetDeviceLocationHistory` reads and decodes points. Keyed user locations and route-member/position filters exercise collection handling. | `BenchmarkTrackingHistoryResponse`, `BenchmarkUserLocations`, `BenchmarkRouteMemberFilter`, `BenchmarkRoutePositionFilter`. |
| `users` | Account and team reads decode member fields. Member flags use the root package's boolean conversions. | `BenchmarkMemberListBooleanDecode` uses the member model. `BenchmarkBooleanToken` and `BenchmarkBooleanTokenExactSpellings` isolate conversions. |
| `utils` | `StructToURLValues` walks tagged fields for query and form encoding, including caller-defined types. | `BenchmarkParameterEncoding`, `BenchmarkParameterTypeDiversity` in the root package. |
| `vehicleprofiles` | `List` decodes the profile-list envelope. `Create` and `Update` serialize profile fields. | No dedicated profile-list or write benchmark. |
| `vehicles` | Legacy vehicle reads decode lists. V5 bulk operations validate the vehicle type before sending a request. | `BenchmarkBulkVehicleTypeValidation` covers validation. |
| `vendors` | `GetAll` uses the shared GET and JSON decoder to read the OA vendor directory. | Shared GET coverage only. |

### Additional workloads on `b885d69`

| Package or caller | Workload added since the reference revision |
| --- | --- |
| Downstream commands | The [startup comparison programs](../STARTUP.md) separate the build from a fresh process with or without the SDK import. |
| `route4me` | `BenchmarkTransportPolicy` exercises client deadlines, cancellation and redirect handling with an offline transport. |
| `orders` | `BenchmarkOrderMixedResponses` alternates successful reads and HTTP, read and decode failures on a reused client. |
| `tracking` | `BenchmarkTrackingHistorySpeed` isolates one speed-bearing record, including malformed text and overflow. |

These workloads also await measurement. For failed requests, choose the error path you intend to measure. An HTTP rejection, a partial body read and invalid JSON take different paths. For pagination, a complete page sequence and a single decoded page represent different amounts of work.

`BenchmarkLoopbackTransport` compares HTTP/1.1 keep-alive with a fresh TCP connection per request. One or four workers share a client and cycle through a small response, a 64 KiB response and an HTTP error. Each operation represents three requests. The elapsed time and allocations include the in-process server. Use `BenchmarkReusedClientTransport` for the synthetic transport comparison. Both await measurement.

`BenchmarkParameterFirstUse` compares first-use and primed parameter encoding across 256 caller-defined types. `TestRequestSerializationHeapObservation` samples the heap after the client serializes two small requests or one large request followed by a small one. Each source file gives the fresh-process invocation for its cases.

### HTTP failures

`BenchmarkHTTPErrorResponse` compares `Do`, `DoWithHTTPError` and `DoNoDecodeWithStatus` on the same in-memory responses. One operation is one GET on a reused client with its timeout disabled. The transport creates a fresh reader for each request. Fixture construction, one warm-up request and final validation are outside timing.

Compare short and 64 KiB HTML rejections with short and 64 KiB JSON errors. The large JSON case places an unrelated field before the same two API messages. Empty, binary and 201 responses cover other non-200 cases. `Do` attempts to parse API messages, while the two status-aware methods preserve response bytes. These are different caller contracts. The benchmark reports allocations and time per request. It does not measure how much memory a caller retains by storing errors.

`TestDoWithHTTPErrorResponse` checks each result and verifies that changing a later raw response cannot alter an earlier error body. All performance comparisons remain unmeasured.

### Order response retention

Build the orders test binary once on the measurement worker (`go test -c -o orders-heap.test ./orders`). Start a fresh process for each observation, for example `./orders-heap.test -test.run '^TestOrderResponseHeapObservation$' -test.v -order-heap-case decoded-large`. Alternate `raw-small`, `raw-large`, `decoded-small` and `decoded-large` across repeated runs. Each client reads a page of one or 1,024 orders, then a page of one order.

The fixture builds both wire payloads before the baseline and keeps them and the client live across all three samples. The output records both payload sizes and whole-process heap bytes before the requests, while the caller holds the first result, and after the caller releases it. Each sample follows two forced collections because a temporary JSON encoder buffer can survive one collection in a runtime pool. Measuring peak heap during decoding requires a separate observation. Record GOGC and GOMEMLIMIT with the runner settings.

### Comparing measurements

For a measurement run, record the baseline and candidate commits, Go version, build flags, GOOS/GOARCH, CPU, concurrency, fixture size and request count. Compare repeated samples on the same runner. Collect profiles separately from timing samples. Ordinary CI runs offline behavior checks and compiles benchmarks. Record results and any resulting implementation decision in the [baseline tracker](https://github.com/route4me/route4me-go-sdk/issues/123).
