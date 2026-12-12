package phonon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type LanguageStatus struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	KoreanName  string  `json:"koreanName"`
	ModelURL    string  `json:"modelUrl"`
	Installed   bool    `json:"installed"`
	Status      string  `json:"status"`
	Progress    float64 `json:"progress"`
	CurrentFile string  `json:"currentFile"`
	Error       string  `json:"error"`
}

type Status struct {
	Supported     bool             `json:"supported"`
	Reason        string           `json:"reason"`
	RuntimeReady  bool             `json:"runtimeReady"`
	TokenVerified bool             `json:"tokenVerified"`
	Busy          bool             `json:"busy"`
	Languages     []LanguageStatus `json:"languages"`
}

// Service owns one ephemeral installation session. No token enters settings or
// a child process; only authenticated HF requests receive it.
type Service struct {
	mu             sync.Mutex
	root           string
	client         *http.Client
	supported      bool
	reason         string
	token          string
	generation     uint64
	session        context.Context
	endSession     context.CancelFunc
	cancelDownload context.CancelFunc
	busy           bool
	states         map[string]LanguageStatus
}

func New(root string) *Service {
	supported, reason := support()
	return &Service{root: root, supported: supported, reason: reason, states: make(map[string]LanguageStatus),
		client: &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true,
			ResponseHeaderTimeout: 30 * time.Second, IdleConnTimeout: 90 * time.Second}}}
}

func (s *Service) runtimePath() string {
	name := "ptts"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(s.root, "runtime", Version, name)
}

func regularFile(path string, size int64) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && (size == 0 || info.Size() == size)
}

func (s *Service) modelInstalled(model Model) bool {
	for _, file := range model.Files {
		if !regularFile(filepath.Join(modelDirectory(s.root, model), file.Name), file.Size) {
			return false
		}
	}
	return true
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := Status{Supported: s.supported, Reason: s.reason, RuntimeReady: regularFile(s.runtimePath(), 0),
		TokenVerified: s.token != "", Busy: s.busy, Languages: make([]LanguageStatus, 0, len(models))}
	for _, model := range models {
		state := s.states[model.Code]
		state.Code, state.Name, state.KoreanName = model.Code, model.Name, model.KoreanName
		state.ModelURL = "https://huggingface.co/gradium/phonon-40m-" + model.Code
		state.Installed = s.modelInstalled(model)
		if state.Status == "" {
			state.Status = "idle"
		}
		if state.Installed && state.Status != "downloading" {
			state.Status = "done"
			state.Progress = 100
		}
		result.Languages = append(result.Languages, state)
	}
	return result
}

func (s *Service) OpenInstaller() Status {
	s.CloseInstaller()
	s.mu.Lock()
	s.session, s.endSession = context.WithCancel(context.Background())
	s.mu.Unlock()
	return s.Status()
}

func (s *Service) CloseInstaller() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	if s.endSession != nil {
		s.endSession()
		s.endSession = nil
	}
	if s.cancelDownload != nil {
		s.cancelDownload()
		s.cancelDownload = nil
	}
	s.session, s.token = nil, ""
	// A cancelled operation retains the busy flag until its goroutine has
	// finished cleaning up; a new session must not race its file writes.
}

func (s *Service) VerifyToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return errors.New("token_invalid")
	}
	s.mu.Lock()
	if s.session == nil {
		s.mu.Unlock()
		return errors.New("session_closed")
	}
	if s.busy {
		s.mu.Unlock()
		return errors.New("download_busy")
	}
	parent, generation := s.session, s.generation
	s.token = ""
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	if err := s.checkAccess(ctx, "https://huggingface.co/api/whoami-v2", token, http.MethodGet, true); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation || ctx.Err() != nil {
		return errors.New("session_closed")
	}
	s.token = token
	return nil
}

func (s *Service) checkAccess(ctx context.Context, url, token, method string, identity bool) error {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return errors.New("network_error")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("network_error")
	}
	defer response.Body.Close()
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil
	}
	if response.StatusCode == 401 || response.StatusCode == 403 {
		if identity {
			return errors.New("token_invalid")
		}
		return errors.New("model_access_denied")
	}
	if response.StatusCode == 429 {
		return errors.New("rate_limited")
	}
	return fmt.Errorf("server_error (%d)", response.StatusCode)
}

func (s *Service) StartDownload(code string) error {
	model, err := findModel(code)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.supported {
		return errors.New("unsupported_" + s.reason)
	}
	if s.session == nil || s.token == "" {
		return errors.New("token_required")
	}
	if s.busy {
		return errors.New("download_busy")
	}
	ctx, cancel := context.WithCancel(s.session)
	s.cancelDownload, s.busy = cancel, true
	s.states[code] = LanguageStatus{Status: "downloading"}
	token := s.token
	go func() {
		defer cancel()
		err := s.install(ctx, model, token)
		token = ""
		s.mu.Lock()
		defer s.mu.Unlock()
		s.busy, s.cancelDownload = false, nil
		state := s.states[code]
		state.CurrentFile = ""
		switch {
		case ctx.Err() != nil:
			state.Status, state.Error = "idle", ""
		case err != nil:
			state.Status, state.Error = "error", err.Error()
		default:
			state.Status, state.Progress = "done", 100
		}
		s.states[code] = state
	}()
	return nil
}

func (s *Service) CancelDownload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelDownload != nil {
		s.cancelDownload()
	}
}

func (s *Service) progress(code, file string, progress float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[code]
	state.CurrentFile, state.Progress = file, progress
	s.states[code] = state
}
