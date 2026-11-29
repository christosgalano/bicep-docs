package template

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// isolateTools hides every Bicep tool from the discovery: an empty PATH, an empty Azure config directory
// and no BICEP_DOCS_BICEP. It returns the directory that serves as PATH and the Azure config directory.
func isolateTools(t *testing.T) (pathDir, azureDir string) {
	t.Helper()
	pathDir, azureDir = t.TempDir(), t.TempDir()
	t.Setenv("PATH", pathDir)
	t.Setenv("AZURE_CONFIG_DIR", azureDir)
	t.Setenv(envBicep, "")
	return pathDir, azureDir
}

// touchExecutable creates an empty executable file named name (plus .exe on Windows) in dir and returns its path.
func touchExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, nil, 0o755); err != nil { //nolint:gosec // The file must be executable.
		t.Fatal(err)
	}
	return p
}

func TestDiscover(t *testing.T) {
	mkAzureBin := func(t *testing.T, azureDir string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(azureDir, "bin"), 0o750); err != nil {
			t.Fatal(err)
		}
		return touchExecutable(t, filepath.Join(azureDir, "bin"), "bicep")
	}
	// Each setup prepares the isolated environment and returns the expected toolchain.
	tests := []struct {
		name          string
		setup         func(t *testing.T, pathDir, azureDir string) toolchain
		expectedError error
	}{
		{name: "nothing_found", setup: func(*testing.T, string, string) toolchain { return toolchain{} }, expectedError: ErrEngineUnavailable},
		{
			name: "env_must_exist",
			setup: func(t *testing.T, _, _ string) toolchain {
				t.Setenv(envBicep, filepath.Join(t.TempDir(), "missing"))
				return toolchain{}
			},
			expectedError: ErrEngineUnavailable,
		},
		{
			name: "env_wins_over_path_and_azure",
			setup: func(t *testing.T, pathDir, azureDir string) toolchain {
				touchExecutable(t, pathDir, "bicep")
				mkAzureBin(t, azureDir)
				explicit := touchExecutable(t, t.TempDir(), "my-bicep")
				t.Setenv(envBicep, explicit)
				return toolchain{bicep: explicit}
			},
		},
		{
			name: "path_wins_over_azure",
			setup: func(t *testing.T, pathDir, azureDir string) toolchain {
				mkAzureBin(t, azureDir)
				return toolchain{bicep: touchExecutable(t, pathDir, "bicep")}
			},
		},
		{
			name: "azure_managed_binary",
			setup: func(t *testing.T, _, azureDir string) toolchain {
				return toolchain{bicep: mkAzureBin(t, azureDir)}
			},
		},
		{
			name: "az_only",
			setup: func(t *testing.T, pathDir, _ string) toolchain {
				return toolchain{az: touchExecutable(t, pathDir, "az")}
			},
		},
		{
			name: "bicep_and_az",
			setup: func(t *testing.T, pathDir, _ string) toolchain {
				return toolchain{bicep: touchExecutable(t, pathDir, "bicep"), az: touchExecutable(t, pathDir, "az")}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pathDir, azureDir := isolateTools(t)
			want := tt.setup(t, pathDir, azureDir)
			got, err := discover()
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("discover() error = %v, want %v", err, tt.expectedError)
			}
			if err == nil && got != want {
				t.Errorf("discover() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestNewEngine(t *testing.T) {
	old := handshakeTimeout
	handshakeTimeout = 300 * time.Millisecond
	t.Cleanup(func() { handshakeTimeout = old })

	tests := []struct {
		name            string
		kind            types.EngineKind
		mode            string
		expectedName    string
		expectedError   error
		expectedVerbose string
	}{
		{name: "auto_uses_jsonrpc", kind: types.EngineAuto, mode: modeOK, expectedName: "jsonrpc"},
		{name: "zero_kind_is_auto", kind: "", mode: modeOK, expectedName: "jsonrpc"},
		{name: "auto_falls_back_when_server_exits", kind: types.EngineAuto, mode: modeExitEarly, expectedName: "build", expectedVerbose: "unknown command jsonrpc"},
		{name: "auto_falls_back_on_handshake_timeout", kind: types.EngineAuto, mode: modeHang, expectedName: "build", expectedVerbose: "no response to bicep/version"},
		{name: "jsonrpc_does_not_fall_back", kind: types.EngineJSONRPC, mode: modeExitEarly, expectedError: ErrEngineUnavailable},
		{name: "jsonrpc_handshake_timeout", kind: types.EngineJSONRPC, mode: modeHang, expectedError: ErrEngineUnavailable},
		{name: "jsonrpc_ok", kind: types.EngineJSONRPC, mode: modeOK, expectedName: "jsonrpc"},
		{name: "build_ok", kind: types.EngineBuild, mode: modeOK, expectedName: "build"},
		{name: "invalid_kind", kind: "docker", mode: modeOK, expectedError: types.ErrInvalidEngine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateTools(t)
			t.Setenv(envBicep, os.Args[0])
			t.Setenv(fakeModeEnv, tt.mode)
			var verbose bytes.Buffer
			withTimeout(t, func() {
				e, err := NewEngine(tt.kind, &verbose)
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("NewEngine() error = %v, want %v", err, tt.expectedError)
				}
				if err != nil {
					return
				}
				defer e.Close()
				if e.Name() != tt.expectedName {
					t.Errorf("Name() = %q, want %q", e.Name(), tt.expectedName)
				}
				if e.Version() != fakeVersion {
					t.Errorf("Version() = %q, want %q", e.Version(), fakeVersion)
				}
				if !strings.Contains(verbose.String(), tt.expectedVerbose) {
					t.Errorf("verbose output %q does not contain %q", verbose.String(), tt.expectedVerbose)
				}
				if tt.expectedVerbose == "" && verbose.Len() != 0 {
					t.Errorf("unexpected verbose output %q", verbose.String())
				}
			})
		})
	}
}

func TestNewEngine_buildKindNeverStartsJSONRPC(t *testing.T) {
	isolateTools(t)
	marker := filepath.Join(t.TempDir(), "started")
	t.Setenv(envBicep, os.Args[0])
	t.Setenv(fakeModeEnv, modeMarker)
	t.Setenv(fakeMarkerEnv, marker)

	e, err := NewEngine(types.EngineBuild, nil)
	if err != nil {
		t.Fatalf("NewEngine() error: %v", err)
	}
	defer e.Close()
	if _, err := e.Compile("main.bicep"); err != nil {
		t.Fatalf("Compile() error: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the build engine started 'bicep jsonrpc'")
	}

	// Control: the auto engine does start it (and falls back, as the fake exits).
	auto, err := NewEngine(types.EngineAuto, nil)
	if err != nil {
		t.Fatalf("NewEngine(auto) error: %v", err)
	}
	defer auto.Close()
	if _, err := os.Stat(marker); err != nil {
		t.Error("the auto engine did not try 'bicep jsonrpc'")
	}
}

func TestNewEngine_noTools(t *testing.T) {
	isolateTools(t)
	for _, kind := range []types.EngineKind{types.EngineAuto, types.EngineJSONRPC, types.EngineBuild} {
		t.Run(string(kind), func(t *testing.T) {
			if _, err := NewEngine(kind, nil); !errors.Is(err, ErrEngineUnavailable) {
				t.Errorf("NewEngine() error = %v, want ErrEngineUnavailable", err)
			}
		})
	}
}

func TestNewEngine_azOnly(t *testing.T) {
	pathDir, _ := isolateTools(t)
	touchExecutable(t, pathDir, "az")
	tests := []struct {
		name         string
		kind         types.EngineKind
		expectedName string
		expectedErr  error
	}{
		{name: "auto_uses_build", kind: types.EngineAuto, expectedName: "build"},
		{name: "build", kind: types.EngineBuild, expectedName: "build"},
		{name: "jsonrpc_needs_bicep", kind: types.EngineJSONRPC, expectedErr: ErrEngineUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := NewEngine(tt.kind, nil)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("NewEngine() error = %v, want %v", err, tt.expectedErr)
			}
			if err == nil {
				defer e.Close()
				if e.Name() != tt.expectedName {
					t.Errorf("Name() = %q, want %q", e.Name(), tt.expectedName)
				}
			}
		})
	}
}
