package template

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	json "github.com/json-iterator/go"
	"golang.org/x/sync/errgroup"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// testTimeout bounds every test that could hang if the engine were wrong.
const testTimeout = 20 * time.Second

// withTimeout runs fn and fails the test if it does not return within testTimeout.
func withTimeout(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(testTimeout):
		t.Fatal("timed out: the engine hung")
	}
}

// startFake starts an rpcEngine against the fake server in the given mode.
func startFake(t *testing.T, mode string) (*rpcEngine, error) {
	t.Helper()
	t.Setenv(fakeModeEnv, mode)
	e, err := newRPCEngine(os.Args[0])
	if err == nil {
		t.Cleanup(func() { _ = e.Close() })
	}
	return e, err
}

func mustStartFake(t *testing.T, mode string) *rpcEngine {
	t.Helper()
	e, err := startFake(t, mode)
	if err != nil {
		t.Fatalf("failed to start the fake server: %v", err)
	}
	return e
}

func TestReadFrame(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		wrap          func(io.Reader) io.Reader
		expectedBody  []string
		expectedError error
	}{
		{name: "single_frame", input: "Content-Length: 2\r\n\r\n{}", expectedBody: []string{"{}"}},
		{name: "case_insensitive_header", input: "CONTENT-length: 2\r\n\r\n{}", expectedBody: []string{"{}"}},
		{name: "lower_case_header", input: "content-length: 2\r\n\r\n{}", expectedBody: []string{"{}"}},
		{name: "extra_headers_ignored", input: "Content-Type: x\r\nContent-Length: 2\r\n\r\n{}", expectedBody: []string{"{}"}},
		{name: "one_byte_reads", input: "Content-Length: 7\r\n\r\n{\"a\":1}", wrap: iotest.OneByteReader, expectedBody: []string{`{"a":1}`}},
		{name: "half_reads", input: "Content-Length: 7\r\n\r\n{\"a\":1}", wrap: iotest.HalfReader, expectedBody: []string{`{"a":1}`}},
		{
			name:         "length_excludes_trailer_and_none_sent",
			input:        "Content-Length: 2\r\n\r\n{}Content-Length: 2\r\n\r\n[]",
			expectedBody: []string{"{}", "[]"},
		},
		{
			name:         "length_excludes_trailer_but_sent",
			input:        "Content-Length: 2\r\n\r\n{}\r\n\r\nContent-Length: 2\r\n\r\n[]",
			expectedBody: []string{"{}", "[]"},
		},
		{
			name:         "length_includes_trailer",
			input:        "Content-Length: 6\r\n\r\n{}\r\n\r\nContent-Length: 6\r\n\r\n[]\r\n\r\n",
			expectedBody: []string{"{}", "[]"},
		},
		{name: "empty_stream", input: "", expectedError: io.EOF},
		{name: "missing_content_length", input: "Content-Type: x\r\n\r\n{}", expectedError: errFrame},
		{name: "invalid_content_length", input: "Content-Length: abc\r\n\r\n{}", expectedError: errFrame},
		{name: "negative_content_length", input: "Content-Length: -1\r\n\r\n{}", expectedError: errFrame},
		{name: "malformed_header", input: "Content-Length 2\r\n\r\n{}", expectedError: errFrame},
		{name: "truncated_headers", input: "Content-Length: 2\r\n", expectedError: io.ErrUnexpectedEOF},
		{name: "truncated_body", input: "Content-Length: 10\r\n\r\n{}", expectedError: io.ErrUnexpectedEOF},
		{name: "missing_body", input: "Content-Length: 10\r\n\r\n", expectedError: io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r io.Reader = strings.NewReader(tt.input)
			if tt.wrap != nil {
				r = tt.wrap(r)
			}
			br := bufio.NewReader(r)
			var got []string
			var err error
			for {
				var body []byte
				if body, err = readFrame(br); err != nil {
					break
				}
				got = append(got, strings.TrimSpace(string(body)))
			}
			if !errors.Is(err, io.EOF) && tt.expectedError == nil {
				t.Fatalf("unexpected error: %v", err)
			}
			wantErr := tt.expectedError
			if wantErr == nil {
				wantErr = io.EOF
			}
			if !errors.Is(err, wantErr) {
				t.Errorf("error: got %v, want %v", err, wantErr)
			}
			if !reflect.DeepEqual(got, tt.expectedBody) {
				t.Errorf("bodies: got %q, want %q", got, tt.expectedBody)
			}
		})
	}
}

func TestFormatDiagnostics(t *testing.T) {
	d := func(source, level, code, message string, line, char int) diagnostic {
		return diagnostic{Source: source, Level: level, Code: code, Message: message, Range: rpcRange{Start: rpcPosition{Line: line, Char: char}}}
	}
	tests := []struct {
		name     string
		diags    []diagnostic
		expected string
	}{
		{name: "none", diags: nil, expected: ""},
		{name: "single_error", diags: []diagnostic{d("/a/main.bicep", "Error", "BCP057", "unknown", 0, 0)}, expected: "/a/main.bicep(1,1) : Error BCP057: unknown"},
		{
			name: "multiple_errors_newline_joined",
			diags: []diagnostic{
				d("/a/main.bicep", "Error", "BCP057", "first", 2, 4),
				d("/a/main.bicep", "Error", "BCP033", "second", 9, 0),
			},
			expected: "/a/main.bicep(3,5) : Error BCP057: first\n/a/main.bicep(10,1) : Error BCP033: second",
		},
		{
			name: "module_file_source",
			diags: []diagnostic{
				d("/a/main.bicep", "Error", "BCP192", "restore failed", 4, 7),
				d("/a/modules/m.bicep", "Error", "BCP033", "bad type", 1, 2),
			},
			expected: "/a/main.bicep(5,8) : Error BCP192: restore failed\n/a/modules/m.bicep(2,3) : Error BCP033: bad type",
		},
		{
			name: "warnings_and_info_dropped",
			diags: []diagnostic{
				d("/a/main.bicep", "Warning", "no-unused-params", "unused", 0, 0),
				d("/a/main.bicep", "Info", "x", "info", 0, 0),
				d("/a/main.bicep", "Error", "BCP057", "real", 1, 1),
			},
			expected: "/a/main.bicep(2,2) : Error BCP057: real",
		},
		{name: "only_warnings", diags: []diagnostic{d("/a/main.bicep", "Warning", "w", "warn", 0, 0)}, expected: ""},
		{name: "level_case_insensitive", diags: []diagnostic{d("/a", "error", "BCP1", "m", 0, 0)}, expected: "/a(1,1) : Error BCP1: m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatDiagnostics(tt.diags); got != tt.expected {
				t.Errorf("formatDiagnostics() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestCompileResult_err_withoutErrorDiagnostics(t *testing.T) {
	res := &compileResult{Success: false, Diagnostics: []diagnostic{{Level: "Warning", Code: "w", Message: "m"}}}
	err := res.err()
	if err == nil || strings.Contains(err.Error(), "Warning") {
		t.Errorf("err() = %v, want a generic error without the warning", err)
	}
}

func TestTailBuffer(t *testing.T) {
	tb := &tailBuffer{max: 8}
	for _, s := range []string{"abc", "defgh", "ijk\n"} {
		if n, err := tb.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if got := tb.String(); got != "efghijk" {
		t.Errorf("String() = %q, want %q", got, "efghijk")
	}
	if _, err := tb.Write([]byte(strings.Repeat("x", 100))); err != nil {
		t.Fatal(err)
	}
	if got := tb.String(); got != "xxxxxxxx" {
		t.Errorf("String() = %q, want 8 x", got)
	}
}

func TestRPCEngine_Compile(t *testing.T) {
	tests := []struct {
		name          string
		mode          string
		file          string
		expected      string
		expectedParts []string
		forbidden     []string
	}{
		{name: "success_ok_mode", mode: modeOK, file: "main.bicep", expected: `{"compiled":"main.bicep"}`},
		{name: "success_split_frames_and_trailer", mode: modeSplit, file: "main.bicep", expected: `{"compiled":"main.bicep"}`},
		{name: "success_lower_case_header_and_trailer", mode: modeTrailer, file: "main.bicep", expected: `{"compiled":"main.bicep"}`},
		{
			name: "errors_from_several_files_warnings_dropped", mode: modeOK, file: "fail.bicep",
			expectedParts: []string{"/mods/mod.bicep(2,4) : Error BCP033: bad value", "fail.bicep(2,4) : Error BCP057: unknown name"},
			forbidden:     []string{"Warning", "no-unused-params"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := mustStartFake(t, tt.mode)
			withTimeout(t, func() {
				got, err := e.Compile(filepath.Join(t.TempDir(), tt.file))
				if len(tt.expectedParts) == 0 {
					if err != nil || string(got) != tt.expected {
						t.Errorf("Compile() = %q, %v, want %q", got, err, tt.expected)
					}
					return
				}
				if err == nil {
					t.Fatalf("Compile() = %q, want an error", got)
				}
				for _, p := range tt.expectedParts {
					if !strings.Contains(err.Error(), p) {
						t.Errorf("error %q does not contain %q", err, p)
					}
				}
				for _, p := range tt.forbidden {
					if strings.Contains(err.Error(), p) {
						t.Errorf("error %q contains %q", err, p)
					}
				}
				if lines := strings.Split(err.Error(), "\n"); len(lines) != 2 {
					t.Errorf("error has %d lines, want 2: %q", len(lines), err)
				}
			})
		})
	}
}

func TestRPCEngine_Compile_invalidExtension(t *testing.T) {
	e := mustStartFake(t, modeOK)
	if _, err := e.Compile("main.md"); err == nil {
		t.Error("Compile() expected an error for a non-.bicep file")
	}
}

func TestRPCEngine_Version(t *testing.T) {
	e := mustStartFake(t, modeOK)
	if e.Version() != fakeVersion || e.Name() != "jsonrpc" {
		t.Errorf("Version(), Name() = %q, %q", e.Version(), e.Name())
	}
}

func TestRPCEngine_outOfOrderResponses(t *testing.T) {
	e := mustStartFake(t, modeReverse)
	withTimeout(t, func() {
		var g errgroup.Group
		results := make([]string, fakeBatchSize)
		for i := range results {
			g.Go(func() error {
				got, err := e.Compile(filepath.Join(t.TempDir(), fmt.Sprintf("f%d.bicep", i)))
				results[i] = string(got)
				return err
			})
		}
		if err := g.Wait(); err != nil {
			t.Fatalf("Compile() error: %v", err)
		}
		for i, r := range results {
			if want := fmt.Sprintf(`{"compiled":"f%d.bicep"}`, i); r != want {
				t.Errorf("result %d = %q, want %q", i, r, want)
			}
		}
	})
}

func TestRPCEngine_ignoresServerMessages(t *testing.T) {
	e := mustStartFake(t, modeNoise) // The handshake already goes through the noise.
	if e.Version() != fakeVersion {
		t.Errorf("Version() = %q, want %q", e.Version(), fakeVersion)
	}
	withTimeout(t, func() {
		var g errgroup.Group
		for i := range 10 {
			g.Go(func() error {
				name := fmt.Sprintf("f%d.bicep", i)
				got, err := e.Compile(filepath.Join(t.TempDir(), name))
				if err != nil {
					return err
				}
				if want := `{"compiled":"` + name + `"}`; string(got) != want {
					return fmt.Errorf("got %q, want %q", got, want)
				}
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			t.Error(err)
		}
	})
}

func TestRPCMessage_responseID(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		wantID int64
		wantOK bool
	}{
		{name: "response", body: `{"id": 7, "result": {}}`, wantID: 7, wantOK: true},
		{name: "error_response", body: `{"id": 8, "error": {"code": 1, "message": "x"}}`, wantID: 8, wantOK: true},
		{name: "request_of_the_server", body: `{"id": 7, "method": "workspace/configuration"}`},
		{name: "notification", body: `{"method": "window/logMessage"}`},
		{name: "null_method_is_no_method", body: `{"id": 7, "method": null, "result": {}}`, wantID: 7, wantOK: true},
		{name: "string_id", body: `{"id": "7", "result": {}}`},
		{name: "fractional_id", body: `{"id": 7.5, "result": {}}`},
		{name: "null_id", body: `{"id": null, "error": {"code": -32700, "message": "x"}}`},
		{name: "no_id", body: `{"result": {}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var msg rpcMessage
			if err := json.Unmarshal([]byte(tt.body), &msg); err != nil {
				t.Fatal(err)
			}
			id, ok := msg.responseID()
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("responseID() = %d, %v, want %d, %v", id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestHandshakeTimeout(t *testing.T) {
	if handshakeTimeout != 20*time.Second {
		t.Errorf("handshakeTimeout = %v, want 20s", handshakeTimeout)
	}
}

func TestRPCEngine_concurrentCalls(t *testing.T) {
	e := mustStartFake(t, modeOK)
	withTimeout(t, func() {
		var g errgroup.Group
		for i := range 50 {
			g.Go(func() error {
				name := fmt.Sprintf("f%d.bicep", i)
				got, err := e.Compile(filepath.Join(t.TempDir(), name))
				if err != nil {
					return err
				}
				if want := `{"compiled":"` + name + `"}`; string(got) != want {
					return fmt.Errorf("got %q, want %q", got, want)
				}
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			t.Error(err)
		}
	})
}

func TestRPCEngine_rpcErrorSurfacesMessageNotData(t *testing.T) {
	e := mustStartFake(t, modeError)
	withTimeout(t, func() {
		_, err := e.Compile(filepath.Join(t.TempDir(), "missing.bicep"))
		if err == nil {
			t.Fatal("Compile() expected an error")
		}
		var rpcErr *rpcError
		if !errors.As(err, &rpcErr) || rpcErr.Code != -32000 {
			t.Errorf("error %v does not wrap the rpc error", err)
		}
		if !strings.Contains(err.Error(), "File not found") {
			t.Errorf("error %q does not contain the message", err)
		}
		if strings.Contains(err.Error(), "STACKTRACE") {
			t.Errorf("error %q leaks the data of the rpc error", err)
		}
	})
}

func TestRPCEngine_serverFailures(t *testing.T) {
	tests := []struct {
		name         string
		mode         string
		expectedPart string
	}{
		{name: "server_exits_mid_request", mode: modeDie, expectedPart: "boom: unhandled exception"},
		{name: "protocol_violation", mode: modeGarbage, expectedPart: "invalid message"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := mustStartFake(t, tt.mode)
			withTimeout(t, func() {
				path := filepath.Join(t.TempDir(), "main.bicep")
				_, err := e.Compile(path)
				if !errors.Is(err, ErrServerExited) || !strings.Contains(err.Error(), tt.expectedPart) {
					t.Errorf("Compile() error = %v, want ErrServerExited containing %q", err, tt.expectedPart)
				}
				// Later calls fail fast too.
				if _, err = e.Compile(path); !errors.Is(err, ErrServerExited) {
					t.Errorf("second Compile() error = %v, want ErrServerExited", err)
				}
				if err = e.Close(); err != nil {
					t.Errorf("Close() = %v", err)
				}
			})
		})
	}
}

func TestRPCEngine_restore(t *testing.T) {
	tests := []struct {
		name          string
		mode          string
		expectedError bool
		expectedPart  string
	}{
		{name: "retried_once_after_restore", mode: modeRestoreOK},
		{name: "restore_failure_reported", mode: modeRestoreBad, expectedError: true, expectedPart: "registry unreachable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := mustStartFake(t, tt.mode)
			withTimeout(t, func() {
				got, err := e.Compile(filepath.Join(t.TempDir(), "main.bicep"))
				if (err != nil) != tt.expectedError {
					t.Fatalf("Compile() = %q, %v, expected error: %v", got, err, tt.expectedError)
				}
				if err != nil && !strings.Contains(err.Error(), tt.expectedPart) {
					t.Errorf("error %q does not contain %q", err, tt.expectedPart)
				}
			})
		})
	}
}

func TestRPCEngine_DeploymentGraph(t *testing.T) {
	e := mustStartFake(t, modeOK)
	got, err := e.DeploymentGraph(filepath.Join(t.TempDir(), "main.bicep"))
	if err != nil {
		t.Fatalf("DeploymentGraph() error: %v", err)
	}
	want := &types.DeploymentGraph{
		Nodes: []types.GraphNode{
			{Name: "rg", Type: "Microsoft.Resources/resourceGroups"},
			{Name: "kv", Type: "Microsoft.KeyVault/vaults", Existing: true},
			{Name: "identity", Type: "<module>", Module: true, Source: "../mods/main.bicep"},
		},
		Edges: []types.GraphEdge{{From: "rg", To: "identity"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DeploymentGraph() = %+v, want %+v", got, want)
	}
}

func TestRPCEngine_Close(t *testing.T) {
	t.Run("idempotent_and_concurrent", func(t *testing.T) {
		e := mustStartFake(t, modeOK)
		withTimeout(t, func() {
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() { _ = e.Close() })
			}
			wg.Wait()
			if err := e.Close(); err != nil {
				t.Errorf("Close() = %v", err)
			}
			if _, err := e.Compile("main.bicep"); !errors.Is(err, ErrEngineClosed) {
				t.Errorf("Compile() after Close error = %v, want ErrEngineClosed", err)
			}
		})
	})
	t.Run("fails_pending_calls", func(t *testing.T) {
		e := mustStartFake(t, modeHangCall)
		withTimeout(t, func() {
			errc := make(chan error, 1)
			var g errgroup.Group
			g.Go(func() error {
				_, err := e.Compile(filepath.Join(t.TempDir(), "main.bicep"))
				errc <- err
				return nil
			})
			time.Sleep(100 * time.Millisecond)
			_ = e.Close()
			if err := g.Wait(); err != nil {
				t.Error(err)
			}
			if err := <-errc; !errors.Is(err, ErrEngineClosed) {
				t.Errorf("pending Compile() error = %v, want ErrEngineClosed", err)
			}
		})
	})
}

func TestNewRPCEngine_handshakeFailures(t *testing.T) {
	old := handshakeTimeout
	handshakeTimeout = 300 * time.Millisecond
	t.Cleanup(func() { handshakeTimeout = old })

	tests := []struct {
		name         string
		mode         string
		expectedPart string
	}{
		{name: "server_exits", mode: modeExitEarly, expectedPart: "unknown command jsonrpc"},
		{name: "server_never_answers", mode: modeHang, expectedPart: "no response to bicep/version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withTimeout(t, func() {
				_, err := startFake(t, tt.mode)
				if !errors.Is(err, ErrEngineUnavailable) || !strings.Contains(err.Error(), tt.expectedPart) {
					t.Errorf("newRPCEngine() error = %v, want ErrEngineUnavailable containing %q", err, tt.expectedPart)
				}
			})
		})
	}
}

func TestNewRPCEngine_binaryMissing(t *testing.T) {
	if _, err := newRPCEngine(filepath.Join(t.TempDir(), "no-such-bicep")); !errors.Is(err, ErrEngineUnavailable) {
		t.Errorf("newRPCEngine() error = %v, want ErrEngineUnavailable", err)
	}
}
