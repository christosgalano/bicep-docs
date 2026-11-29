package template

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	json "github.com/json-iterator/go"
	"golang.org/x/sync/errgroup"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// Timeouts of the jsonrpc engine. They are variables so that tests can shorten them.
var (
	// The handshake timeout bounds the 'bicep/version' handshake after the server was started.
	handshakeTimeout = 20 * time.Second
	// The close timeout is how long Close waits for the server to exit after its stdin was closed, before killing it.
	closeTimeout = 5 * time.Second
	// The reap timeout is how long the engine waits for a server whose stdout was closed to exit, before killing it.
	reapTimeout = 2 * time.Second
)

const (
	// The stderr tail size is the number of bytes of the server's stderr that are kept for error messages.
	stderrTailSize = 4096
	// The frame size limit is the largest accepted Content-Length.
	maxFrameSize = 1 << 30
	// The read buffer size is the size of the buffer of the reader of the server's stdout.
	readBufferSize = 64 * 1024
	// The JSON-RPC version is the version of the protocol.
	jsonRPCVersion = "2.0"
	// The Content-Length header is the (lower-cased) name of the only header that matters.
	contentLengthHeader = "content-length"
)

// Diagnostic codes that tell that a registry module has not been restored.
const (
	codeModuleNotRestored    = "BCP190"
	codeModuleNotRestoredAlt = "BCP192"
	levelError               = "Error"
)

// errFrame is wrapped by the errors of a malformed frame.
var errFrame = errors.New("malformed frame")

// pathParams are the parameters of the methods that take a file.
type pathParams struct {
	Path string `json:"path"`
}

// rpcRequest is a JSON-RPC 2.0 request.
type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// rpcMessage is a message received from the server: a response (a message without Method and with an integer ID),
// or a request or notification of the server (Method set), which the engine does not serve.
// ID is kept raw: only an integer id can belong to a call of the engine.
type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method json.RawMessage `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// responseID returns the id of the call that the message answers. The boolean is false if the message is not a
// response to a call of the engine: it has a method (a request or notification of the server, whose id has nothing
// to do with the ids of the engine), or its id is absent or not an integer.
func (m *rpcMessage) responseID() (id int64, ok bool) {
	if len(m.Method) > 0 && string(m.Method) != "null" {
		return 0, false
	}
	id, err := strconv.ParseInt(string(m.ID), 10, 64)
	return id, err == nil
}

// rpcError is the error object of a JSON-RPC response. The data of the error (a stack trace for Bicep) is deliberately dropped.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("%s (code %d)", e.Message, e.Code)
}

// rpcResult is what the reader delivers to a pending call.
type rpcResult struct {
	result json.RawMessage
	err    error
}

// rpcEngine compiles Bicep files through one long-lived 'bicep jsonrpc --stdio' process.
//
// Concurrency: calls are pipelined. Each call registers a buffered channel under a unique id, writes its request frame
// under the writer mutex and waits for its channel. A single reader goroutine parses the frames of stdout and hands
// every response to the channel of its id. When the stream ends or breaks the reader reaps the process and fails every
// pending call (and every later one), so that no call waits forever.
type rpcEngine struct {
	bicep   string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stderr  *tailBuffer
	version string

	writeMu   sync.Mutex // serializes the frames written to stdin
	restoreMu sync.Mutex // serializes 'bicep restore' runs

	mu      sync.Mutex // guards the fields below
	pending map[int64]chan rpcResult
	failure error // set once the reader has stopped

	nextID    atomic.Int64
	closing   atomic.Bool
	done      chan struct{} // closed after the reader stopped, the process was reaped and failure is set
	reader    errgroup.Group
	closeOnce sync.Once
	closeErr  error
}

// newRPCEngine starts '<bicep> jsonrpc --stdio' and performs the 'bicep/version' handshake.
// Any failure is returned wrapping ErrEngineUnavailable and leaves no process behind.
func newRPCEngine(bicep string) (*rpcEngine, error) {
	cmd := exec.Command(bicep, "jsonrpc", "--stdio") //nolint:gosec // The binary is chosen by the user (BICEP_DOCS_BICEP, PATH).
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEngineUnavailable, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEngineUnavailable, err)
	}
	e := &rpcEngine{
		bicep:   bicep,
		cmd:     cmd,
		stdin:   stdin,
		stderr:  &tailBuffer{max: stderrTailSize},
		pending: make(map[int64]chan rpcResult),
		done:    make(chan struct{}),
	}
	cmd.Stderr = e.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: failed to start '%s jsonrpc --stdio': %w", ErrEngineUnavailable, bicep, err)
	}
	e.reader.Go(func() error {
		e.readLoop(stdout)
		return nil
	})

	raw, err := e.call("bicep/version", struct{}{}, handshakeTimeout)
	if err == nil {
		var v struct {
			Version string `json:"version"`
		}
		if err = json.Unmarshal(raw, &v); err == nil {
			e.version = v.Version
		}
	}
	if err != nil {
		e.kill() // A server that does not answer the handshake is of no use: do not wait for it to exit.
		if closeErr := e.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return nil, fmt.Errorf("%w: bicep jsonrpc handshake failed: %w", ErrEngineUnavailable, err)
	}
	return e, nil
}

// Name returns "jsonrpc".
func (*rpcEngine) Name() string { return engineNameJSONRPC }

// Version returns the version reported by the server during the handshake.
func (e *rpcEngine) Version() string {
	if e.version == "" {
		return unknownVersion
	}
	return e.version
}

// Compile compiles the Bicep file with 'bicep/compile'. If a registry module was not restored (BCP190/BCP192),
// it runs 'bicep restore' once and retries once. Every error diagnostic is part of the returned error.
func (e *rpcEngine) Compile(path string) ([]byte, error) {
	if err := checkBicepFile(path); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	res, err := e.compile(abs)
	if err != nil {
		return nil, err
	}
	if !res.ok() && res.needsRestore() {
		if err := e.restore(abs); err != nil {
			return nil, err
		}
		if res, err = e.compile(abs); err != nil {
			return nil, err
		}
	}
	if !res.ok() {
		return nil, res.err()
	}
	return []byte(*res.Contents), nil
}

// DeploymentGraph returns the deployment graph with 'bicep/getDeploymentGraph'. Edges go from the dependency to the dependent.
// See Engine.DeploymentGraph: call it only after Compile succeeded.
func (e *rpcEngine) DeploymentGraph(path string) (*types.DeploymentGraph, error) {
	if err := checkBicepFile(path); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	raw, err := e.call("bicep/getDeploymentGraph", pathParams{Path: abs}, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to get the deployment graph of %s: %w", path, err)
	}
	var g struct {
		Nodes []struct {
			Name         string `json:"name"`
			Type         string `json:"type"`
			IsExisting   bool   `json:"isExisting"`
			RelativePath string `json:"relativePath"`
		} `json:"nodes"`
		Edges []struct {
			Source string `json:"source"`
			Target string `json:"target"`
		} `json:"edges"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("failed to decode the deployment graph of %s: %w", path, err)
	}

	graph := &types.DeploymentGraph{
		Nodes: make([]types.GraphNode, 0, len(g.Nodes)),
		Edges: make([]types.GraphEdge, 0, len(g.Edges)),
	}
	for _, n := range g.Nodes {
		graph.Nodes = append(graph.Nodes, types.GraphNode{
			Name:     n.Name,
			Type:     n.Type,
			Existing: n.IsExisting,
			Module:   n.Type == moduleNodeType,
			Source:   n.RelativePath,
		})
	}
	for _, edge := range g.Edges {
		graph.Edges = append(graph.Edges, types.GraphEdge{From: edge.Target, To: edge.Source})
	}
	return graph, nil
}

// moduleNodeType is the type of the modules in the deployment graph.
const moduleNodeType = "<module>"

// compile issues one 'bicep/compile' call.
func (e *rpcEngine) compile(abs string) (*compileResult, error) {
	raw, err := e.call("bicep/compile", pathParams{Path: abs}, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to compile %s: %w", abs, err)
	}
	var res compileResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("failed to decode the compilation result of %s: %w", abs, err)
	}
	return &res, nil
}

// restore runs '<bicep> restore <path>'; runs are serialized.
func (e *rpcEngine) restore(abs string) error {
	e.restoreMu.Lock()
	defer e.restoreMu.Unlock()
	if _, err := runCommand(exec.Command(e.bicep, "restore", abs)); err != nil {
		return fmt.Errorf("failed to restore the modules of %s: %w", abs, err)
	}
	return nil
}

// call sends a request and waits for its response; a timeout of 0 waits for as long as the server lives.
func (e *rpcEngine) call(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	ch := make(chan rpcResult, 1)
	id := e.nextID.Add(1)
	if err := e.register(id, ch); err != nil {
		return nil, err
	}
	body, err := json.Marshal(rpcRequest{JSONRPC: jsonRPCVersion, ID: id, Method: method, Params: params})
	if err != nil {
		e.unregister(id)
		return nil, err
	}
	if err = e.write(body); err != nil {
		e.unregister(id)
		return nil, e.writeFailure(err)
	}

	var expired <-chan time.Time
	if timeout > 0 {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		expired = timer.C
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-expired:
		e.unregister(id)
		return nil, fmt.Errorf("no response to %s within %s", method, timeout)
	}
}

// register adds a pending call, or returns the failure if the reader has stopped.
func (e *rpcEngine) register(id int64, ch chan rpcResult) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failure != nil {
		return e.failure
	}
	e.pending[id] = ch
	return nil
}

func (e *rpcEngine) unregister(id int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.pending, id)
}

// write sends one frame: 'Content-Length: <n>' (n is the length of the body) and the body.
func (e *rpcEngine) write(body []byte) error {
	frame := make([]byte, 0, len(body)+32) //nolint:mnd // Room for the header.
	frame = append(frame, "Content-Length: "...)
	frame = strconv.AppendInt(frame, int64(len(body)), 10) //nolint:mnd // Decimal.
	frame = append(frame, "\r\n\r\n"...)
	frame = append(frame, body...)

	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	_, err := e.stdin.Write(frame)
	return err
}

// writeFailure explains a failed write: if the server is gone (the usual cause) its failure, with the stderr tail, is returned.
func (e *rpcEngine) writeFailure(writeErr error) error {
	timer := time.NewTimer(reapTimeout)
	defer timer.Stop()
	select {
	case <-e.done:
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.failure
	case <-timer.C:
		return fmt.Errorf("failed to send a request to the bicep jsonrpc server: %w", writeErr)
	}
}

// readLoop reads the frames of the server until the stream ends or breaks, then reaps the process and fails the pending calls.
func (e *rpcEngine) readLoop(stdout io.Reader) {
	br := bufio.NewReaderSize(stdout, readBufferSize)
	var loopErr error
	for loopErr == nil {
		var body []byte
		if body, loopErr = readFrame(br); loopErr == nil {
			loopErr = e.dispatch(body)
		}
	}
	e.shutdown(loopErr)
}

// dispatch hands the response in body to its pending call. Anything else is dropped: notifications and requests of the
// server (messages with a method), messages without an integer id, and responses to calls that gave up.
// An undecodable message is a protocol violation and ends the loop.
func (e *rpcEngine) dispatch(body []byte) error {
	var msg rpcMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return fmt.Errorf("invalid message from the server: %w", err)
	}
	id, isResponse := msg.responseID()
	if !isResponse {
		return nil
	}
	e.mu.Lock()
	ch, ok := e.pending[id]
	delete(e.pending, id)
	e.mu.Unlock()
	if !ok {
		return nil
	}
	if msg.Error != nil {
		ch <- rpcResult{err: msg.Error}
	} else {
		ch <- rpcResult{result: msg.Result}
	}
	return nil
}

// shutdown runs on the reader goroutine after the stream ended: it reaps the process, records the failure
// (with the tail of the stderr) and fails every pending call.
func (e *rpcEngine) shutdown(loopErr error) {
	if !errors.Is(loopErr, io.EOF) {
		e.kill() // The stream is broken: the server is of no use any more.
	}
	timer := time.AfterFunc(reapTimeout, e.kill)
	waitErr := e.cmd.Wait()
	timer.Stop()

	var failure error
	if e.closing.Load() {
		failure = ErrEngineClosed
	} else {
		failure = e.exitError(loopErr, waitErr)
	}

	e.mu.Lock()
	e.failure = failure
	pending := e.pending
	e.pending = make(map[int64]chan rpcResult)
	e.mu.Unlock()
	for _, ch := range pending {
		ch <- rpcResult{err: failure}
	}
	close(e.done)
}

// exitError describes why the server stopped.
func (e *rpcEngine) exitError(loopErr, waitErr error) error {
	var sb strings.Builder
	sb.WriteString("the connection was closed")
	if !errors.Is(loopErr, io.EOF) {
		sb.WriteString(": ")
		sb.WriteString(loopErr.Error())
	}
	if waitErr != nil {
		sb.WriteString("; ")
		sb.WriteString(waitErr.Error())
	}
	if tail := e.stderr.String(); tail != "" {
		sb.WriteString("; stderr: ")
		sb.WriteString(tail)
	}
	return fmt.Errorf("%w: %s", ErrServerExited, sb.String())
}

// Close closes the stdin of the server, which makes it exit, waits up to 5 seconds for that and kills it otherwise.
// Pending calls fail with ErrEngineClosed. It is idempotent and safe to call concurrently.
func (e *rpcEngine) Close() error {
	e.closeOnce.Do(func() {
		e.closing.Store(true)
		if err := e.stdin.Close(); err != nil {
			e.stderr.note(fmt.Sprintf("failed to close the stdin of the server: %v", err))
		}
		timer := time.NewTimer(closeTimeout)
		defer timer.Stop()
		select {
		case <-e.done:
		case <-timer.C:
			e.kill()
			<-e.done
		}
		e.closeErr = e.reader.Wait()
	})
	return e.closeErr
}

// kill kills the server. A failure (other than the server having exited already) is noted in the stderr tail.
func (e *rpcEngine) kill() {
	if err := e.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		e.stderr.note(fmt.Sprintf("failed to kill the server: %v", err))
	}
}

// readFrame reads one message: headers ending with an empty line, then Content-Length bytes.
//
// Servers disagree on whether Content-Length includes a trailing "\r\n\r\n" after the JSON: both are accepted,
// because such a trailer is either part of the body (whitespace for the JSON decoder) or skipped as empty lines
// before the next header. Header names are case-insensitive. It returns io.EOF if the stream ends between frames
// and io.ErrUnexpectedEOF if it ends inside one.
func readFrame(r *bufio.Reader) ([]byte, error) {
	length, err := readHeaders(r)
	if err != nil {
		return nil, err
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return body, nil
}

// readHeaders reads the headers of a frame up to the empty line that ends them and returns the Content-Length.
// Empty lines before the first header are skipped.
func readHeaders(r *bufio.Reader) (int, error) {
	length := -1
	seenHeader := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && (seenHeader || line != "") {
				err = io.ErrUnexpectedEOF
			}
			return 0, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if !seenHeader {
				continue // Left over from a trailing "\r\n\r\n".
			}
			break
		}
		seenHeader = true
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return 0, fmt.Errorf("%w: malformed header %q", errFrame, line)
		}
		if strings.EqualFold(strings.TrimSpace(name), contentLengthHeader) {
			if length, err = parseContentLength(value); err != nil {
				return 0, err
			}
		}
	}
	if length < 0 {
		return 0, fmt.Errorf("%w: missing Content-Length header", errFrame)
	}
	return length, nil
}

// parseContentLength parses the value of a Content-Length header.
func parseContentLength(value string) (int, error) {
	value = strings.TrimSpace(value)
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n > maxFrameSize {
		return 0, fmt.Errorf("%w: invalid Content-Length %q", errFrame, value)
	}
	return n, nil
}

// tailBuffer is an io.Writer that keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.add(p)
	return len(p), nil
}

// add appends p, dropping the oldest bytes beyond max.
func (t *tailBuffer) add(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if extra := len(t.buf) - t.max; extra > 0 {
		n := copy(t.buf, t.buf[extra:])
		t.buf = t.buf[:n]
	}
}

// note appends a line to the tail.
func (t *tailBuffer) note(msg string) {
	t.add([]byte("\n" + msg + "\n"))
}

// String returns the buffered tail, trimmed.
func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// diagnostic is a diagnostic of 'bicep/compile'. Source is the absolute path of the file it is in (possibly a module).
type diagnostic struct {
	Source  string   `json:"source"`
	Range   rpcRange `json:"range"`
	Level   string   `json:"level"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
}

type rpcRange struct {
	Start rpcPosition `json:"start"`
}

// rpcPosition is a zero-based position.
type rpcPosition struct {
	Line int `json:"line"`
	Char int `json:"char"`
}

// compileResult is the result of 'bicep/compile'.
type compileResult struct {
	Success     bool         `json:"success"`
	Diagnostics []diagnostic `json:"diagnostics"`
	Contents    *string      `json:"contents"`
}

// ok reports whether the compilation produced a template.
func (r *compileResult) ok() bool {
	return r.Success && r.Contents != nil
}

// needsRestore reports whether a diagnostic says that a registry module has not been restored.
func (r *compileResult) needsRestore() bool {
	for _, d := range r.Diagnostics {
		if d.Code == codeModuleNotRestored || d.Code == codeModuleNotRestoredAlt {
			return true
		}
	}
	return false
}

// err returns the error of a failed compilation: every error diagnostic, as "bicep build" prints them.
func (r *compileResult) err() error {
	if msg := formatDiagnostics(r.Diagnostics); msg != "" {
		return errors.New(msg)
	}
	return errors.New("compilation failed without error diagnostics")
}

// formatDiagnostics renders the diagnostics of level Error, one per line, in the style of 'bicep build':
// "<source>(<line>,<char>) : Error <code>: <message>" with one-based positions. Other levels are dropped.
func formatDiagnostics(diags []diagnostic) string {
	var sb strings.Builder
	for _, d := range diags {
		if !strings.EqualFold(d.Level, levelError) {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		fmt.Fprintf(&sb, "%s(%d,%d) : Error %s: %s", d.Source, d.Range.Start.Line+1, d.Range.Start.Char+1, d.Code, d.Message)
	}
	return sb.String()
}

// Compile-time check that the engines implement Engine.
var (
	_ Engine = (*rpcEngine)(nil)
	_ Engine = (*buildEngine)(nil)
)
