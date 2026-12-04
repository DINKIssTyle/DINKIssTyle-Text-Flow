//go:build darwin

package ocr

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const workerModeFlag = "--ocr-worker"

type workerRequest struct {
	Op          string `json:"op"`
	PNGData     []byte `json:"pngData,omitempty"`
	Language    string `json:"language,omitempty"`
	UsesCPUOnly bool   `json:"usesCpuOnly,omitempty"`
}

type workerResponse struct {
	Text      string   `json:"text,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type workerProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	enc    *json.Encoder
	dec    *json.Decoder
	done   chan struct{}
	once   sync.Once
}

func (p *workerProcess) kill() {
	p.once.Do(func() {
		if p.stdin != nil {
			_ = p.stdin.Close()
		}
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		if p.done != nil {
			select {
			case <-p.done:
			case <-time.After(2 * time.Second):
			}
		}
	})
}

func (p *workerProcess) alive() bool {
	if p == nil || p.done == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

type workerManager struct {
	reqMu       sync.Mutex
	procMu      sync.Mutex
	proc        *workerProcess
	idleTimer   *time.Timer
	idleTTL     time.Duration
	execPath    func() (string, error)
	workerArgs  []string
	shuttingDwn bool
}

var defaultWorkerManager = newWorkerManager(defaultWorkerIdleTTL, os.Executable, []string{workerModeFlag})

func newWorkerManager(idleTTL time.Duration, execPath func() (string, error), workerArgs []string) *workerManager {
	if idleTTL <= 0 {
		idleTTL = defaultWorkerIdleTTL
	}
	return &workerManager{
		idleTTL:    idleTTL,
		execPath:   execPath,
		workerArgs: append([]string(nil), workerArgs...),
	}
}

// RunWorkerIfRequested checks CLI args and, when started in worker mode,
// serves Vision OCR requests over stdin/stdout without initializing AppKit/Wails UI.
func RunWorkerIfRequested(args []string) bool {
	for _, arg := range args {
		if arg == workerModeFlag {
			runWorkerLoop(os.Stdin, os.Stdout, handleDirectWorkerRequest)
			return true
		}
	}
	return false
}

func handleDirectWorkerRequest(req workerRequest) workerResponse {
	switch req.Op {
	case "ping":
		return workerResponse{}
	case "recognize":
		res, err := recognizePNGDirect(req.PNGData, req.Language, req.UsesCPUOnly)
		if err != nil {
			return workerResponse{Error: err.Error()}
		}
		return workerResponse{Text: res.Text}
	case "warmup":
		if err := warmUpDirect(req.Language, req.UsesCPUOnly); err != nil {
			return workerResponse{Error: err.Error()}
		}
		return workerResponse{}
	case "languages":
		langs, err := supportedLanguagesDirect()
		if err != nil {
			return workerResponse{Error: err.Error()}
		}
		return workerResponse{Languages: langs}
	default:
		return workerResponse{Error: fmt.Sprintf("unknown OCR worker operation: %s", req.Op)}
	}
}

func runWorkerLoop(in io.Reader, out io.Writer, handler func(workerRequest) workerResponse) {
	dec := json.NewDecoder(bufio.NewReaderSize(in, 64*1024))
	enc := json.NewEncoder(out)
	for {
		var req workerRequest
		if err := dec.Decode(&req); err != nil {
			return
		}
		resp := handler(req)
		if err := enc.Encode(resp); err != nil {
			return
		}
	}
}

func (m *workerManager) Recognize(ctx context.Context, data []byte, language string) (Result, error) {
	m.reqMu.Lock()
	defer m.reqMu.Unlock()

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// Attempt 1: warm resident worker (ANE/GPU)
	start := time.Now()
	resp, err := m.callWorker(ctx, workerRequest{
		Op:          "recognize",
		PNGData:     data,
		Language:    language,
		UsesCPUOnly: false,
	})
	if err == nil {
		return Result{Text: strings.TrimSpace(resp.Text)}, nil
	}
	if ctx.Err() != nil || isNonRetryableOCRError(err) {
		return Result{}, err
	}
	println(fmt.Sprintf("Apple Vision OCR primary attempt failed after %s (%v); restarting isolated worker", time.Since(start).Round(time.Millisecond), err))

	// Attempt 2: fresh worker process (recovers from sleep/wake, XPC, Espresso/ANE context corruption)
	m.resetWorker("primary recognition failed")
	retryCtx, retryCancel := deriveRecoveryContext(ctx, defaultRecognizeTimeout)
	defer retryCancel()

	start = time.Now()
	resp, err = m.callWorker(retryCtx, workerRequest{
		Op:          "recognize",
		PNGData:     data,
		Language:    language,
		UsesCPUOnly: false,
	})
	if err == nil {
		return Result{Text: strings.TrimSpace(resp.Text)}, nil
	}
	if ctx.Err() != nil || isNonRetryableOCRError(err) {
		return Result{}, err
	}
	println(fmt.Sprintf("Apple Vision OCR fresh-worker attempt failed after %s (%v); falling back to CPU-only Vision", time.Since(start).Round(time.Millisecond), err))

	// Attempt 3: fresh worker process with CPU-only mode (bypasses Metal/ANE inference failures)
	m.resetWorker("fresh worker recognition failed")
	cpuCtx, cpuCancel := deriveRecoveryContext(ctx, defaultRecognizeTimeout)
	defer cpuCancel()

	resp, err = m.callWorker(cpuCtx, workerRequest{
		Op:          "recognize",
		PNGData:     data,
		Language:    language,
		UsesCPUOnly: true,
	})
	if err != nil {
		m.resetWorker("CPU fallback recognition failed")
		return Result{}, err
	}
	return Result{Text: strings.TrimSpace(resp.Text)}, nil
}

func (m *workerManager) WarmUp(ctx context.Context, language string) error {
	m.reqMu.Lock()
	defer m.reqMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := m.callWorker(ctx, workerRequest{
		Op:       "warmup",
		Language: language,
	})
	if err != nil {
		m.resetWorker("warmup failed")
		return err
	}
	return nil
}

func (m *workerManager) SupportedLanguages(ctx context.Context) ([]string, error) {
	m.reqMu.Lock()
	defer m.reqMu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resp, err := m.callWorker(ctx, workerRequest{Op: "languages"})
	if err == nil {
		return resp.Languages, nil
	}
	if ctx.Err() != nil {
		return nil, err
	}
	m.resetWorker("languages query failed")
	resp, err = m.callWorker(ctx, workerRequest{Op: "languages"})
	if err != nil {
		return nil, err
	}
	return resp.Languages, nil
}

func (m *workerManager) Reset(reason string) {
	m.resetWorker(reason)
}

func (m *workerManager) Shutdown() {
	m.procMu.Lock()
	m.shuttingDwn = true
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	proc := m.proc
	m.proc = nil
	m.procMu.Unlock()

	if proc != nil {
		proc.kill()
	}
}

func (m *workerManager) resetWorker(reason string) {
	m.procMu.Lock()
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	proc := m.proc
	m.proc = nil
	m.procMu.Unlock()

	if proc != nil {
		if reason != "" {
			println("Resetting Apple Vision OCR worker:", reason)
		}
		proc.kill()
	}
}

func (m *workerManager) ensureWorker() (*workerProcess, error) {
	m.procMu.Lock()
	if m.shuttingDwn {
		m.procMu.Unlock()
		return nil, errors.New("OCR worker manager is shutting down")
	}
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	if m.proc != nil && m.proc.alive() {
		proc := m.proc
		m.procMu.Unlock()
		return proc, nil
	}
	stale := m.proc
	m.proc = nil
	m.procMu.Unlock()

	if stale != nil {
		stale.kill()
	}

	exe, err := m.execPath()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve OCR worker executable: %w", err)
	}
	cmd := exec.Command(exe, m.workerArgs...)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to open OCR worker stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("failed to open OCR worker stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("failed to start OCR worker: %w", err)
	}

	reader := bufio.NewReaderSize(stdout, 64*1024)
	proc := &workerProcess{
		cmd:    cmd,
		stdin:  stdin,
		stdout: reader,
		enc:    json.NewEncoder(stdin),
		dec:    json.NewDecoder(reader),
		done:   make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		close(proc.done)
	}()

	m.procMu.Lock()
	if m.shuttingDwn {
		m.procMu.Unlock()
		proc.kill()
		return nil, errors.New("OCR worker manager is shutting down")
	}
	m.proc = proc
	m.procMu.Unlock()
	return proc, nil
}

func (m *workerManager) scheduleIdleShutdown() {
	m.procMu.Lock()
	defer m.procMu.Unlock()
	if m.shuttingDwn || m.proc == nil || m.idleTTL <= 0 {
		return
	}
	if m.idleTimer != nil {
		m.idleTimer.Stop()
	}
	target := m.proc
	m.idleTimer = time.AfterFunc(m.idleTTL, func() {
		m.procMu.Lock()
		if m.proc != target {
			m.procMu.Unlock()
			return
		}
		m.proc = nil
		m.idleTimer = nil
		m.procMu.Unlock()
		println("Stopping idle Apple Vision OCR worker to reclaim memory")
		target.kill()
	})
}

func (m *workerManager) callWorker(ctx context.Context, req workerRequest) (workerResponse, error) {
	proc, err := m.ensureWorker()
	if err != nil {
		return workerResponse{}, err
	}

	type callResult struct {
		resp workerResponse
		err  error
	}
	resultCh := make(chan callResult, 1)
	go func() {
		if err := proc.enc.Encode(req); err != nil {
			resultCh <- callResult{err: fmt.Errorf("OCR worker request write failed: %w", err)}
			return
		}
		var resp workerResponse
		if err := proc.dec.Decode(&resp); err != nil {
			resultCh <- callResult{err: fmt.Errorf("OCR worker response read failed: %w", err)}
			return
		}
		resultCh <- callResult{resp: resp}
	}()

	select {
	case <-ctx.Done():
		m.clearWorkerIfSame(proc)
		proc.kill()
		<-resultCh
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return workerResponse{}, errors.New("Apple Vision OCR timed out")
		}
		return workerResponse{}, ctx.Err()
	case res := <-resultCh:
		if res.err != nil {
			m.clearWorkerIfSame(proc)
			proc.kill()
			return workerResponse{}, res.err
		}
		m.scheduleIdleShutdown()
		if res.resp.Error != "" {
			return workerResponse{}, errors.New(res.resp.Error)
		}
		return res.resp, nil
	}
}

func (m *workerManager) clearWorkerIfSame(target *workerProcess) {
	m.procMu.Lock()
	if m.proc == target {
		if m.idleTimer != nil {
			m.idleTimer.Stop()
			m.idleTimer = nil
		}
		m.proc = nil
	}
	m.procMu.Unlock()
}

func deriveRecoveryContext(parent context.Context, fallbackTimeout time.Duration) (context.Context, context.CancelFunc) {
	if parent != nil {
		if deadline, ok := parent.Deadline(); ok && time.Until(deadline) > 5*time.Second {
			return context.WithCancel(parent)
		}
	}
	return context.WithTimeout(context.Background(), fallbackTimeout)
}

func isNonRetryableOCRError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "does not support") ||
		strings.Contains(msg, "image data is empty") ||
		strings.Contains(msg, "could not decode the captured image") ||
		strings.Contains(msg, "image dimensions are empty")
}
