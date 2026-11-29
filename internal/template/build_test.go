package template

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// fakeToolchain returns a toolchain whose binaries are the fake Bicep CLI (see fake_test.go); mode is set for the test.
func fakeToolchain(t *testing.T, mode string, viaAz bool) toolchain {
	t.Helper()
	t.Setenv(fakeModeEnv, mode)
	if viaAz {
		return toolchain{az: os.Args[0]}
	}
	return toolchain{bicep: os.Args[0]}
}

func TestBuildEngine_Compile(t *testing.T) {
	tests := []struct {
		name          string
		mode          string
		viaAz         bool
		file          string
		expected      string
		expectedError bool
		expectedPart  string
	}{
		{name: "bicep_binary", mode: modeOK, file: "main.bicep", expected: `{"engine":"build"}`},
		{name: "az_binary", mode: modeOK, viaAz: true, file: "main.bicep", expected: `{"engine":"build"}`},
		{name: "build_failure_reports_stderr_errors", mode: modeError, file: "main.bicep", expectedError: true, expectedPart: "BCP001"},
		{name: "invalid_file_extension", mode: modeOK, file: "main.md", expectedError: true, expectedPart: ".bicep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBuildEngine(fakeToolchain(t, tt.mode, tt.viaAz))
			got, err := b.Compile(tt.file)
			if (err != nil) != tt.expectedError {
				t.Fatalf("Compile() error = %v, expected error: %v", err, tt.expectedError)
			}
			if err != nil && !strings.Contains(err.Error(), tt.expectedPart) {
				t.Errorf("error %q does not contain %q", err, tt.expectedPart)
			}
			if string(got) != tt.expected {
				t.Errorf("Compile() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestBuildEngine_Compile_noTool(t *testing.T) {
	if _, err := newBuildEngine(toolchain{}).Compile("main.bicep"); !errors.Is(err, ErrEngineUnavailable) {
		t.Errorf("Compile() error = %v, want ErrEngineUnavailable", err)
	}
}

func TestBuildEngine_metadata(t *testing.T) {
	tests := []struct {
		name  string
		tc    func(*testing.T) toolchain
		want  string
		wantN string
	}{
		{name: "bicep_version", tc: func(t *testing.T) toolchain { return fakeToolchain(t, modeOK, false) }, want: fakeVersion, wantN: "build"},
		{name: "az_version", tc: func(t *testing.T) toolchain { return fakeToolchain(t, modeOK, true) }, want: fakeVersion, wantN: "build"},
		{name: "no_tool_unknown_version", tc: func(*testing.T) toolchain { return toolchain{} }, want: unknownVersion, wantN: "build"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBuildEngine(tt.tc(t))
			if got := b.Version(); got != tt.want {
				t.Errorf("Version() = %q, want %q", got, tt.want)
			}
			if got := b.Name(); got != tt.wantN {
				t.Errorf("Name() = %q, want %q", got, tt.wantN)
			}
			if err := b.Close(); err != nil {
				t.Errorf("Close() = %v", err)
			}
		})
	}
}

func TestBuildEngine_DeploymentGraph(t *testing.T) {
	g, err := newBuildEngine(toolchain{}).DeploymentGraph("main.bicep")
	if !errors.Is(err, ErrGraphUnsupported) || g != nil {
		t.Errorf("DeploymentGraph() = %v, %v, want ErrGraphUnsupported", g, err)
	}
}

func Test_extractErrors(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   string
	}{
		{
			name:   "multiple_errors",
			stderr: "a.bicep(1,1) : Error BCP057: first\na.bicep(2,1) : Error BCP033: second\n",
			want:   "a.bicep(1,1) : Error BCP057: first\na.bicep(2,1) : Error BCP033: second",
		},
		{
			name:   "errors_mixed_with_warnings",
			stderr: "a.bicep(1,1) : Error BCP057: first\na.bicep(2,1) : Warning no-unused-params: unused\na.bicep(3,1) : Error BCP033: second\n",
			want:   "a.bicep(1,1) : Error BCP057: first\na.bicep(3,1) : Error BCP033: second",
		},
		{
			name:   "warning_mentioning_error_excluded",
			stderr: "a.bicep(1,1) : Warning retry-codes: ServerError is retried\na.bicep(2,1) : Error BCP057: real\n",
			want:   "a.bicep(2,1) : Error BCP057: real",
		},
		{
			name:   "no_error_lines_returns_full_stderr",
			stderr: "  something went wrong\nsecond line\n",
			want:   "something went wrong\nsecond line",
		},
		{
			name:   "empty_stderr",
			stderr: "",
			want:   "",
		},
		{
			name:   "crlf_line_endings",
			stderr: "a.bicep(1,1) : Error BCP057: first\r\na.bicep(2,1) : Warning x: w\r\na.bicep(3,1) : Error BCP033: second\r\n",
			want:   "a.bicep(1,1) : Error BCP057: first\na.bicep(3,1) : Error BCP033: second",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractErrors(tt.stderr); got != tt.want {
				t.Errorf("extractErrors() = %q, want %q", got, tt.want)
			}
		})
	}
}
