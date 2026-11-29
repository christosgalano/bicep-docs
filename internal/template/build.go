package template

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// versionRegex extracts the version from the output of 'bicep --version' ("Bicep CLI version 0.49.2 (b34271ac51)").
var versionRegex = regexp.MustCompile(`\d+\.\d+\.\d+\S*`)

// unknownVersion is reported when the version of the Bicep CLI cannot be determined.
const unknownVersion = "unknown"

// buildEngine compiles every file with a separate 'bicep build --stdout' (or 'az bicep build --stdout') process.
type buildEngine struct {
	tc toolchain

	versionOnce sync.Once
	version     string
}

func newBuildEngine(tc toolchain) *buildEngine {
	return &buildEngine{tc: tc}
}

// Compile runs 'bicep build <path> --stdout', or, without a Bicep binary, 'az bicep build --file <path> --stdout'.
func (b *buildEngine) Compile(path string) ([]byte, error) {
	if err := checkBicepFile(path); err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	switch {
	case b.tc.bicep != "":
		cmd = exec.Command(b.tc.bicep, "build", path, "--stdout")
	case b.tc.az != "":
		cmd = exec.Command(b.tc.az, "bicep", "build", "--file", path, "--stdout")
	default:
		return nil, fmt.Errorf("error processing %s: %w: neither 'bicep' nor 'az' commands were found", path, ErrEngineUnavailable)
	}
	return runCommand(cmd)
}

// DeploymentGraph is not supported by the build engine.
func (*buildEngine) DeploymentGraph(string) (*types.DeploymentGraph, error) {
	return nil, ErrGraphUnsupported
}

// Name returns "build".
func (*buildEngine) Name() string { return engineNameBuild }

// Version runs 'bicep --version' (or 'az bicep version') once and returns the version it reports.
func (b *buildEngine) Version() string {
	b.versionOnce.Do(func() {
		b.version = unknownVersion
		var cmd *exec.Cmd
		switch {
		case b.tc.bicep != "":
			cmd = exec.Command(b.tc.bicep, "--version")
		case b.tc.az != "":
			cmd = exec.Command(b.tc.az, "bicep", "version")
		default:
			return
		}
		out, err := cmd.Output()
		if err != nil {
			return
		}
		if v := versionRegex.FindString(string(out)); v != "" {
			b.version = v
		}
	})
	return b.version
}

// Close does nothing: the build engine holds no resources.
func (*buildEngine) Close() error { return nil }

// runCommand executes the given command and returns its stdout, or an error if the command fails.
// The error contains every diagnostic error reported on stderr, or the full stderr if none are labeled as errors.
func runCommand(cmd *exec.Cmd) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if msg := extractErrors(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, fmt.Errorf("failed to run command: %w", err)
	}

	return stdout.Bytes(), nil
}

// extractErrors returns every line of stderr containing "Error" (excluding warning diagnostics whose message
// merely mentions "Error"), trimmed and joined by newlines in original order.
// If no line contains "Error", the full trimmed stderr is returned. Empty stderr yields an empty string.
func extractErrors(stderr string) string {
	lines := strings.Split(stderr, "\n")
	errorLines := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Error") && !strings.Contains(line, ": Warning ") {
			errorLines = append(errorLines, line)
		}
	}
	if len(errorLines) == 0 {
		return strings.TrimSpace(strings.ReplaceAll(stderr, "\r\n", "\n"))
	}
	return strings.Join(errorLines, "\n")
}
