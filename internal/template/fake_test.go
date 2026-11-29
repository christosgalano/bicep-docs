package template

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The test binary doubles as a fake Bicep CLI: when fakeModeEnv is set (by a test, for the processes it starts),
// TestMain runs runFakeBicep instead of the tests. This is portable (no shell scripts) and exercises the real process handling.
const (
	fakeModeEnv   = "BICEP_DOCS_FAKE_MODE"
	fakeMarkerEnv = "BICEP_DOCS_FAKE_MARKER"
	fakeVersion   = "9.9.9"
	fakeBatchSize = 3
)

// Fake server modes.
const (
	modeOK         = "ok"          // A well-behaved server.
	modeExitEarly  = "exit_early"  // jsonrpc exits at once with a message on stderr.
	modeHang       = "hang"        // jsonrpc never answers.
	modeHangCall   = "hang_call"   // Answers the handshake, never answers a compile.
	modeReverse    = "reverse"     // Answers batches of fakeBatchSize compiles in reverse order.
	modeError      = "error"       // Answers a compile with a JSON-RPC error that has a data stack trace.
	modeDie        = "die"         // Dies on the first compile, after writing to stderr.
	modeGarbage    = "garbage"     // Answers the first compile with a frame that is not JSON.
	modeSplit      = "split"       // Writes upper-case headers, Content-Length including the trailer, in tiny chunks.
	modeTrailer    = "trailer"     // Writes lower-case headers and Content-Length including the trailer.
	modeRestoreOK  = "restore_ok"  // Compiles fail with BCP190 until 'restore' ran.
	modeRestoreBad = "restore_bad" // Compiles fail with BCP192 and 'restore' fails.
	modeMarker     = "marker"      // jsonrpc only creates the marker file and exits.
	modeNoise      = "noise"       // Sends requests, notifications and messages with odd ids before every response.
)

type fakeRequest struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params struct {
		Path string `json:"path"`
	} `json:"params"`
}

// runFakeBicep implements the command line of the fake Bicep CLI and returns the exit code.
func runFakeBicep(mode string, args []string) int {
	if len(args) > 0 && args[0] == "bicep" { // Invoked as the fake 'az'.
		args = args[1:]
	}
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "--version", "version":
		fmt.Println("Bicep CLI version " + fakeVersion + " (fake)")
		return 0
	case "build":
		if mode == modeRestoreOK || mode == modeError {
			fmt.Fprintln(os.Stderr, "/x/main.bicep(1,1) : Error BCP001: build failed")
			return 1
		}
		fmt.Print(`{"engine":"build"}`)
		return 0
	case "restore":
		if mode == modeRestoreBad {
			fmt.Fprintln(os.Stderr, "Error: registry unreachable")
			return 1
		}
		if err := os.WriteFile(args[len(args)-1]+".restored", nil, 0o600); err != nil { //nolint:gosec // Test helper.
			return 1
		}
		return 0
	case "jsonrpc":
		return serveFake(mode, os.Stdin, os.Stdout)
	default:
		return 2
	}
}

func serveFake(mode string, in io.Reader, out io.Writer) int {
	switch mode {
	case modeExitEarly:
		fmt.Fprintln(os.Stderr, "unknown command jsonrpc")
		return 3
	case modeMarker:
		if err := os.WriteFile(os.Getenv(fakeMarkerEnv), nil, 0o600); err != nil { //nolint:gosec // Test helper.
			return 1
		}
		return 3
	case modeHang:
		time.Sleep(time.Hour)
	}

	br := bufio.NewReader(in)
	var held []fakeRequest
	for {
		body, err := readFrame(br)
		if err != nil {
			return 0 // stdin closed: shut down.
		}
		var req fakeRequest
		if err := json.Unmarshal(body, &req); err != nil {
			return 1
		}
		if code, exit := serveRequest(mode, out, req, &held); exit {
			return code
		}
	}
}

// serveRequest answers req according to the mode; exit reports that the server must stop with the code.
func serveRequest(mode string, out io.Writer, req fakeRequest, held *[]fakeRequest) (code int, exit bool) {
	if req.Method != "bicep/compile" {
		fakeReply(mode, out, req)
		return 0, false
	}
	switch mode {
	case modeHangCall:
	case modeDie:
		fmt.Fprintln(os.Stderr, "boom: unhandled exception")
		return 2, true
	case modeGarbage:
		fmt.Fprint(out, "Content-Length: 5\r\n\r\nxxxxx")
	case modeReverse:
		if *held = append(*held, req); len(*held) == fakeBatchSize {
			for i := len(*held) - 1; i >= 0; i-- {
				fakeReply(mode, out, (*held)[i])
			}
			*held = nil
		}
	default:
		fakeReply(mode, out, req)
	}
	return 0, false
}

// fakeReply answers req.
func fakeReply(mode string, out io.Writer, req fakeRequest) {
	if mode == modeNoise {
		writeNoise(mode, out, req.ID)
	}
	msg := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	switch req.Method {
	case "bicep/version":
		msg["result"] = map[string]any{"version": fakeVersion}
	case "bicep/getDeploymentGraph":
		msg["result"] = map[string]any{
			"nodes": []map[string]any{
				{"name": "rg", "type": "Microsoft.Resources/resourceGroups", "isExisting": false},
				{"name": "kv", "type": "Microsoft.KeyVault/vaults", "isExisting": true},
				{"name": "identity", "type": "<module>", "isExisting": false, "relativePath": "../mods/main.bicep"},
			},
			"edges": []map[string]any{{"source": "identity", "target": "rg"}},
		}
	case "bicep/compile":
		compileReply(mode, req, msg)
	default:
		msg["error"] = map[string]any{"code": -32601, "message": "method not found"}
	}
	writeFakeFrame(mode, out, msg)
}

// writeNoise writes the messages that the engine must ignore: a request of the server whose id is the one of the
// pending call (with a result that would break the call if it were taken for the response), a notification, and
// responses whose id is not an integer.
func writeNoise(mode string, out io.Writer, id int64) {
	for _, msg := range []map[string]any{
		{"jsonrpc": "2.0", "id": id, "method": "workspace/configuration", "params": map[string]any{}, "result": map[string]any{"wrong": true}},
		{"jsonrpc": "2.0", "method": "window/logMessage", "params": map[string]any{"message": "hello"}},
		{"jsonrpc": "2.0", "id": "string-id", "result": map[string]any{"wrong": true}},
		{"jsonrpc": "2.0", "id": 1.5, "result": map[string]any{"wrong": true}},
		{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": "parse error"}},
	} {
		writeFakeFrame(mode, out, msg)
	}
}

func compileReply(mode string, req fakeRequest, msg map[string]any) {
	base := filepath.Base(req.Params.Path)
	diag := func(source, level, code, text string) map[string]any {
		return map[string]any{
			"source": source, "level": level, "code": code, "message": text,
			"range": map[string]any{"start": map[string]int{"line": 1, "char": 3}, "end": map[string]int{"line": 1, "char": 5}},
		}
	}
	switch {
	case mode == modeError:
		msg["error"] = map[string]any{"code": -32000, "message": "File not found", "data": "STACKTRACE at Bicep.Server"}
	case strings.Contains(base, "fail"):
		msg["result"] = map[string]any{
			"success": false, "contents": nil,
			"diagnostics": []map[string]any{
				diag(req.Params.Path, "Warning", "no-unused-params", "unused"),
				diag("/mods/mod.bicep", "Error", "BCP033", "bad value"),
				diag(req.Params.Path, "Error", "BCP057", "unknown name"),
			},
		}
	case mode == modeRestoreOK || mode == modeRestoreBad:
		if _, err := os.Stat(req.Params.Path + ".restored"); err != nil {
			code := "BCP190"
			if mode == modeRestoreBad {
				code = "BCP192"
			}
			msg["result"] = map[string]any{
				"success": false, "contents": nil,
				"diagnostics": []map[string]any{diag(req.Params.Path, "Error", code, "module not restored")},
			}
			return
		}
		fallthrough
	default:
		msg["result"] = map[string]any{"success": true, "diagnostics": []any{}, "contents": `{"compiled":"` + base + `"}`}
	}
}

// writeFakeFrame writes msg as a frame in the style of the mode.
func writeFakeFrame(mode string, out io.Writer, msg map[string]any) {
	body, err := json.Marshal(msg)
	if err != nil {
		return
	}
	switch mode {
	case modeSplit:
		frame := fmt.Sprintf("CONTENT-LENGTH: %d\r\n\r\n%s\r\n\r\n", len(body)+4, body)
		for frame != "" {
			n := min(3, len(frame))
			if _, err := io.WriteString(out, frame[:n]); err != nil {
				return
			}
			frame = frame[n:]
		}
	case modeTrailer:
		_, _ = fmt.Fprintf(out, "content-length: %d\r\n\r\n%s\r\n\r\n", len(body)+4, body)
	default:
		_, _ = fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
}
