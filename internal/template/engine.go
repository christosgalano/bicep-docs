package template

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/christosgalano/bicep-docs/internal/types"
)

var (
	// ErrGraphUnsupported is returned by Engine.DeploymentGraph when the engine cannot provide a deployment graph.
	ErrGraphUnsupported = errors.New("deployment graph is not supported by this engine")
	// ErrEngineUnavailable is returned when the requested engine cannot be used: no Bicep or Azure CLI was found,
	// or the Bicep jsonrpc server could not be started.
	ErrEngineUnavailable = errors.New("build engine unavailable")
	// ErrServerExited is returned for the calls that were pending when the Bicep jsonrpc server stopped or its stream broke.
	ErrServerExited = errors.New("bicep jsonrpc server stopped")
	// ErrEngineClosed is returned for calls made on (or pending when) an engine that has been closed.
	ErrEngineClosed = errors.New("engine is closed")
)

// Environment variable that names the Bicep binary to use, overriding the discovery.
const envBicep = "BICEP_DOCS_BICEP"

// Engine names, as reported by Engine.Name.
const (
	engineNameJSONRPC = "jsonrpc"
	engineNameBuild   = "build"
)

// Names of the binaries and of the operating system that needs a suffix.
const (
	bicepBinary = "bicep"
	goosWindows = "windows"
)

// bicepExtension is the extension of the files that can be compiled.
const bicepExtension = ".bicep"

// Engine compiles Bicep files into ARM templates. Implementations are safe for concurrent use.
type Engine interface {
	// Compile compiles the Bicep file and returns the ARM template (JSON), byte-identical to the output of 'bicep build --stdout'.
	// The error contains every error diagnostic of the compilation.
	Compile(path string) ([]byte, error)
	// DeploymentGraph returns the deployment graph of the Bicep file, or an error wrapping ErrGraphUnsupported.
	//
	// The Bicep compiler reports a partial graph, without any diagnostics, for a file with errors:
	// call it only after Compile succeeded for the same file.
	DeploymentGraph(path string) (*types.DeploymentGraph, error)
	// Name returns the name of the engine ("jsonrpc" or "build").
	Name() string
	// Version returns the version of the Bicep CLI behind the engine, or "unknown".
	Version() string
	// Close releases the resources of the engine. It is idempotent.
	Close() error
}

// NewEngine returns the Engine selected by kind; the zero kind behaves as types.EngineAuto.
//
//   - types.EngineAuto uses the jsonrpc engine with the first Bicep binary found, and falls back to the build engine
//     if the server cannot be started or does not answer the handshake. The reason of the fallback is written to verbose (if not nil).
//   - types.EngineJSONRPC uses the jsonrpc engine and returns an error wrapping ErrEngineUnavailable instead of falling back.
//   - types.EngineBuild never starts a jsonrpc server.
//
// The Bicep binary is, in order: $BICEP_DOCS_BICEP (which must exist), 'bicep' on the PATH, the Bicep binary managed by
// the Azure CLI. The build engine falls back to 'az bicep build' if there is no Bicep binary.
// The caller must Close the engine.
func NewEngine(kind types.EngineKind, verbose io.Writer) (Engine, error) {
	if kind == "" {
		kind = types.EngineAuto
	}
	tc, err := discover()
	if err != nil {
		return nil, err
	}

	switch kind {
	case types.EngineBuild:
		return newBuildEngine(tc), nil
	case types.EngineJSONRPC:
		return startRPCEngine(tc)
	case types.EngineAuto:
		e, err := startRPCEngine(tc)
		if err == nil {
			return e, nil
		}
		if verbose != nil {
			fmt.Fprintf(verbose, "Bicep jsonrpc engine unavailable (%v); using the build engine\n", err)
		}
		return newBuildEngine(tc), nil
	default:
		return nil, fmt.Errorf("%w %q", types.ErrInvalidEngine, kind)
	}
}

// startRPCEngine starts the jsonrpc engine with the Bicep binary of tc.
func startRPCEngine(tc toolchain) (Engine, error) {
	if tc.bicep == "" {
		return nil, fmt.Errorf("%w: no Bicep binary found for the jsonrpc engine (the Azure CLI cannot serve jsonrpc)", ErrEngineUnavailable)
	}
	e, err := newRPCEngine(tc.bicep)
	if err != nil {
		return nil, err
	}
	return e, nil
}

// toolchain holds the paths of the tools that can compile Bicep; an empty path means "not found".
type toolchain struct {
	bicep string
	az    string
}

// discover finds the Bicep binary and the Azure CLI (see NewEngine for the order).
// It returns an error wrapping ErrEngineUnavailable if $BICEP_DOCS_BICEP is invalid or neither tool is found.
func discover() (toolchain, error) {
	var tc toolchain
	if p := os.Getenv(envBicep); p != "" {
		info, err := os.Stat(p) //nolint:gosec // The path is chosen by the user.
		if err != nil || info.IsDir() {
			return tc, fmt.Errorf("%w: %s=%q is not an existing file", ErrEngineUnavailable, envBicep, p)
		}
		tc.bicep = p
	} else if p, err := exec.LookPath(bicepBinary); err == nil {
		tc.bicep = p
	} else {
		tc.bicep = azManagedBicep()
	}
	if p, err := exec.LookPath("az"); err == nil {
		tc.az = p
	}
	if tc.bicep == "" && tc.az == "" {
		return tc, fmt.Errorf("%w: neither 'bicep' nor 'az' commands were found", ErrEngineUnavailable)
	}
	return tc, nil
}

// azManagedBicep returns the path of the Bicep binary installed by the Azure CLI ('az bicep install'), or "" if there is none.
// It lives in $AZURE_CONFIG_DIR/bin (default ~/.azure/bin).
func azManagedBicep() string {
	dir := os.Getenv("AZURE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".azure")
	}
	name := bicepBinary
	if runtime.GOOS == goosWindows {
		name = "bicep.exe"
	}
	p := filepath.Join(dir, "bin", name)
	if info, err := os.Stat(p); err != nil || info.IsDir() { //nolint:gosec // The path is derived from the user's environment.
		return ""
	}
	return p
}

// checkBicepFile returns an error if path is not a '.bicep' file name.
func checkBicepFile(path string) error {
	if filepath.Ext(path) != bicepExtension {
		return errors.New("file extension must be '.bicep'")
	}
	return nil
}
