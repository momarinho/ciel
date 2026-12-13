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

type Decoder struct {
	cmd *exec.Cmd
	stdout io.ReadCloser
	closeOnce sync.Once
	waitErr error
}

func ClampSpeed(speed float64) float64 {
	if speed < 0.5 {
		return 0.5
	}
	if speed > 2.0 {
		return 2.0
	}
	return speed
}

func buildFFmpegArgs(source string, seekSec int, speed float64) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	if seekSec > 0 {
		args = append(args, "-ss", strconv.Itoa(seekSec))
	}
	args = append(args, "-i", source, "-vn")

	speed = ClampSpeed(speed)
	if speed != 1.0 {
		args = append(args, "-af", fmt.Sprintf("atempo=%.2f", speed))
	}

	args = append(args,
		"-f", "s16le",
		"-acodec", "pcm_s16le",
		"-ar", strconv.Itoa(SampleRate),
		"-ac", strconv.Itoa(Channels),
		"pipe:1",
	)
	return args
}

func StartDecoder(ctx context.Context, source string, seekSec int, speed float64) (*Decoder, error) {
	args := buildFFmpegArgs(source, seekSec, speed)
	cmd := exec.Command("ffmpeg", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}

	d := &Decoder{cmd: cmd, stdout: stdout}

	go func() {
		<-ctx.Done()
		_ = d.Close()
	}()

	return d, nil
}

func (d *Decoder) Stdout() io.ReadCloser {
	return d.stdout
}

func (d *Decoder) Close() error {
	d.closeOnce.Do(func() { 
		if d.cmd.Process != nil {
			_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = d.stdout.Close()
		d.waitErr = d.cmd.Wait()
	})
	return d.waitErr
}

