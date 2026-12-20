package sidecar

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type Supervisor struct {
	Host       string
	Port       int
	SidecarDir string
	Client     *Client

	mu       sync.Mutex
	cmd      *exec.Cmd
	owned    bool
	stopOnce sync.Once
}

func NewSupervisor(host string, port int, sidecarDir string) *Supervisor {
	return &Supervisor{
		Host:       host,
		Port:       port,
		SidecarDir: sidecarDir,
		Client:     NewClient(host, port),
	}
}

func (s *Supervisor) Start(ctx context.Context) error {
	// If already running externally (e.g., manual dev uvicorn), attach without spawning.
	checkCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	_, err := s.Client.Health(checkCtx)
	cancel()
	if err == nil {
		return nil
	}

	dir, err := s.resolveDir()
	if err != nil {
		return err
	}

	cmd := s.buildCommand(dir)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start python sidecar: %w", err)
	}

	s.mu.Lock()
	s.cmd = cmd
	s.owned = true
	s.mu.Unlock()

	// Poll /health until ready or timeout.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			s.Stop()
			return ctx.Err()
		}
		hCtx, hCancel := context.WithTimeout(ctx, 500*time.Millisecond)
		_, hErr := s.Client.Health(hCtx)
		hCancel()
		if hErr == nil {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}

	s.Stop()
	return fmt.Errorf("sidecar failed to become healthy on %s:%d", s.Host, s.Port)
}

func (s *Supervisor) Stop() {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		cmd := s.cmd
		owned := s.owned
		s.mu.Unlock()

		if !owned || cmd == nil || cmd.Process == nil {
			return
		}
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)

		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	})
}

func (s *Supervisor) resolveDir() (string, error) {
	if s.SidecarDir != "" {
		if st, err := os.Stat(s.SidecarDir); err == nil && st.IsDir() {
			return s.SidecarDir, nil
		}
	}
	candidates := []string{"sidecar"}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates,
			filepath.Join(filepath.Dir(exe), "sidecar"),
			filepath.Join(filepath.Dir(exe), "..", "sidecar"),
			filepath.Join(filepath.Dir(exe), "..", "share", "ciel", "sidecar"),
		)
	}
	candidates = append(candidates, "/usr/share/ciel/sidecar")
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("sidecar directory not found")
}

func (s *Supervisor) buildCommand(dir string) *exec.Cmd {
	portStr := strconv.Itoa(s.Port)
	venvUvicorn := filepath.Join(dir, ".venv", "bin", "uvicorn")
	if _, err := os.Stat(venvUvicorn); err == nil {
		cmd := exec.Command(venvUvicorn,
			"ciel_sidecar.main:app",
			"--host", s.Host,
			"--port", portStr,
			"--log-level", "warning",
		)
		cmd.Dir = dir
		return cmd
	}

	cmd := exec.Command("uv", "run",
		"--directory", dir,
		"uvicorn", "ciel_sidecar.main:app",
		"--host", s.Host,
		"--port", portStr,
		"--log-level", "warning",
	)
	// When packaged under /usr/share, keep the uv venv in user cache instead of read-only /usr.
	if filepath.IsAbs(dir) && len(dir) >= 5 && dir[:5] == "/usr/" {
		if cacheDir, err := os.UserCacheDir(); err == nil {
			cmd.Env = append(os.Environ(), "UV_PROJECT_ENVIRONMENT="+filepath.Join(cacheDir, "ciel", "sidecar-venv"))
		}
	}
	return cmd
}
