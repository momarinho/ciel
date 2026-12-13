package audio

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
)

type Monitor struct {
	cmd       *exec.Cmd
	stdout    io.ReadCloser
	tap       *SampleTap
	closeOnce sync.Once
	done      chan struct{}
}

func StartMonitor(ctx context.Context, tap *SampleTap) (*Monitor, error) {
	cmd := exec.Command("parec",
		"--device=@DEFAULT_MONITOR@",
		"--format=s16le",
		"--rate="+strconv.Itoa(SampleRate),
		"--channels="+strconv.Itoa(Channels),
		"--latency-msec=15",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("parec stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start parec: %w", err)
	}

	m := &Monitor{
		cmd:    cmd,
		stdout: stdout,
		tap:    tap,
		done:   make(chan struct{}),
	}

	go func() {
		<-ctx.Done()
		_ = m.Close()
	}()

	go m.pump()
	return m, nil
}

func (m *Monitor) pump() {
	defer close(m.done)
	buf := make([]byte, 4096)
	for {
		n, err := m.stdout.Read(buf)
		if n > 0 {
			m.tap.WritePCM(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func (m *Monitor) Close() error {
	var err error
	m.closeOnce.Do(func() {
		if m.cmd.Process != nil {
			_ = syscall.Kill(-m.cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = m.stdout.Close()
		err = m.cmd.Wait()
		<-m.done
		m.tap.Clear()
	})
	return err
}
