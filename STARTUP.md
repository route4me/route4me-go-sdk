# Startup comparison source

These two downstream-style programs support the pending investigation in [#131](https://github.com/route4me/route4me-go-sdk/issues/131). They are comparison inputs, not performance results.

| Program | Imports and work |
| --- | --- |
| `cmd/startup-baseline` | Imports only standard-library `fmt`, prints `ready`, exits. |
| `cmd/startup-sdk` | Adds a blank import of the SDK root package, then prints the same marker and exits. |

The baseline lives in this repository but has no SDK dependency in its import graph. Both programs have the same `main` body. The SDK variant includes initialization of the SDK and its retained transitive dependencies; neither constructs a client, makes a request, accepts credentials or starts a workload loop. Linker elimination still applies: this pair measures an import-only caller, not an application that retains every SDK method.

## Build separately

Use a separately authorized environment and a checkout under `GOPATH/src/github.com/route4me/route4me-go-sdk`, matching this repository's existing GOPATH setup. From that checkout, the following Linux commands prepare the inputs without executing them:

```sh
export GO111MODULE=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOTELEMETRY=off
startup_dir="$(mktemp -d)"
go version
go env GOOS GOARCH GOAMD64 CGO_ENABLED GOFLAGS
go list -deps -json ./cmd/startup-baseline > "$startup_dir/baseline-deps.json"
go list -deps -json ./cmd/startup-sdk > "$startup_dir/sdk-deps.json"
go build -trimpath -o "$startup_dir/baseline" ./cmd/startup-baseline
go build -trimpath -o "$startup_dir/sdk" ./cmd/startup-sdk
go test -c -trimpath -o "$startup_dir/startup-check.test" ./internal/startupcheck
```

Use the same compiler, build flags, target and environment for both programs. Record both SDK revisions, exact toolchain, dependency manifests, executable sizes and hashes, build flags, operating system and architecture with any later measurements. Keep build time and compiler-cache state in a separate record. Use `.exe` names when building on Windows.

## Semantic guard

The existing hosted Go job builds the programs first, then runs the prebuilt guard in a fresh network namespace with dropped privileges and a cleared environment. The guard checks both dependency manifests, starts each program once and checks its exit status, stdout and stderr. It records no latency, CPU, allocation, profile or retained-resource measurements. It does not run a benchmark.

After the separate build, the equivalent guard entry point is:

```sh
"$startup_dir/startup-check.test" -test.v -test.run '^TestStartup(DependencyGraphs|Programs)$' -startup-dir "$startup_dir"
```

Run it only in an authorized offline environment. The ordinary all-package test command skips these two guards when no artifact directory is supplied; the explicit hosted step supplies it and requires both tests to pass. A missing binary, missing manifest, SDK dependency in the baseline, absent SDK dependency in the SDK program, nonzero exit, or output mismatch fails that step. Neither the guard nor the programs perform builds during execution.

## Future measurement boundaries

Measurements require separate authorization. Launch the already-built executables directly; `go run`, `go test`, compilation and dependency discovery must remain outside the measured interval. Use repeated interleaved samples for baseline/candidate revisions and both programs on the same runner, with matching environment and stdout handling. Record sample order, elapsed and CPU time, variation, and the operating-system cache policy. Do not treat the first sample alone as a reliable baseline.

Each invocation is a fresh process with fresh Go runtime and package initialization. That does not imply a cold filesystem/page cache or unloaded executable pages. Do not evict operating-system caches or conflate warm cache launches with process reuse. Process launch, runtime initialization, linking/layout effects, transitive package initialization, output and exit all contribute to end-to-end duration. A difference between these two executables is an aggregate import/startup comparison; it is not an isolated timing of SDK initialization or proof of a speedup.

Keep the existing `BenchmarkClientConstruction` and `BenchmarkClientSyntheticCall` workloads separate. Those cover client construction, first synthetic requests and a reused client inside an already initialized process, using in-memory transports. They do not measure cold process startup or connection warming. Allocation/profiling and retained heap/goroutine work should use separate instrumented runs so instrumentation does not contaminate latency samples. This source addition does not complete #131's measurements or justify a production optimization.
