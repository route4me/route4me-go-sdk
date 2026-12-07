package startupcheck

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

var startupDirectory = flag.String("startup-dir", "", "directory containing prebuilt startup comparators and dependency manifests")

const sdkImportPath = "github.com/route4me/route4me-go-sdk"

func startupArtifacts(t *testing.T) string {
	t.Helper()
	if *startupDirectory == "" {
		t.Skip("startup binaries must be built separately; supply -startup-dir as documented in STARTUP.md")
	}
	if !filepath.IsAbs(*startupDirectory) {
		t.Fatal("startup artifact directory must be absolute")
	}
	return *startupDirectory
}

func TestStartupDependencyGraphs(t *testing.T) {
	directory := startupArtifacts(t)
	for _, name := range []string{"baseline", "sdk"} {
		t.Run(name, func(t *testing.T) {
			file, err := os.Open(filepath.Join(directory, name+"-deps.json"))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			decoder := json.NewDecoder(file)
			packages := map[string]bool{}
			for {
				var dependency struct {
					ImportPath string
					Standard   bool
					Error      *struct{ Err string }
				}
				if err := decoder.Decode(&dependency); err == io.EOF {
					break
				} else if err != nil {
					t.Fatal(err)
				}
				if dependency.ImportPath == "" || dependency.Error != nil {
					t.Fatal("invalid dependency manifest entry")
				}
				packages[dependency.ImportPath] = true
				if name == "baseline" && !dependency.Standard && dependency.ImportPath != sdkImportPath+"/cmd/startup-baseline" {
					t.Fatalf("baseline imports a non-standard dependency: %s", dependency.ImportPath)
				}
			}
			if !packages["fmt"] || !packages[sdkImportPath+"/cmd/startup-"+name] {
				t.Fatal("manifest does not contain the comparator and its shared output dependency")
			}
			if packages[sdkImportPath] != (name == "sdk") {
				t.Fatal("SDK dependency must occur only in the SDK comparator")
			}
		})
	}
}

func TestStartupPrograms(t *testing.T) {
	directory := startupArtifacts(t)
	for _, name := range []string{"baseline", "sdk"} {
		t.Run(name, func(t *testing.T) {
			filename := name
			if runtime.GOOS == "windows" {
				filename += ".exe"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, filepath.Join(directory, filename))
			// The comparators require no credentials, runtime configuration or PATH.
			// Keep the same environment and output capture for both fresh processes.
			command.Env = []string{}
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			if err := command.Run(); err != nil {
				t.Fatalf("startup comparator did not exit successfully: %v", err)
			}
			if stdout.String() != "ready\n" || stderr.Len() != 0 {
				t.Fatal("startup comparator output differs from the shared contract")
			}
		})
	}
}
