package audio

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type Decoder struct {
	cmd       *exec.Cmd
	feeder    *exec.Cmd
	stdout    io.ReadCloser
	closeOnce sync.Once
	waitErr   error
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

func isYouTubeURL(source string) bool {
	lower := strings.ToLower(source)
	return strings.Contains(lower, "youtube.com/") || strings.Contains(lower, "youtu.be/")
}

func isHTTPStream(source string) bool {
	lower := strings.ToLower(strings.TrimSpace(source))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func buildFFmpegArgs(source string, seekSec int, speed float64) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	if isHTTPStream(source) {
		args = append(args,
			"-timeout", "10000000",
			"-reconnect", "1",
			"-reconnect_streamed", "1",
			"-reconnect_on_network_error", "1",
			"-reconnect_max_retries", "3",
			"-reconnect_delay_max", "5",
			"-reconnect_delay_total_max", "15",
		)
	}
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

func buildFFmpegPipeArgs(seekSec int, speed float64) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-i", "pipe:0"}
	if seekSec > 0 {
		args = append(args, "-ss", strconv.Itoa(seekSec))
	}
	args = append(args, "-vn")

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

func StartDecoder(ctx context.Context, source string, seekSec int, speed float64, cookiesFrom string) (*Decoder, error) {
	if isYouTubeURL(source) {
		return startPipedDecoder(ctx, source, seekSec, speed, cookiesFrom)
	}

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

// buildYouTubeArgs builds the yt-dlp invocation used for playback. When a
// browser is configured, playback uses the same cookie session as playlist
// import; cookie-gated streams are intentionally not retried without cookies.
func buildYouTubeArgs(source, cookiesFrom string) []string {
	args := []string{"--no-warnings"}
	if browser := strings.TrimSpace(cookiesFrom); browser != "" {
		args = append(args, "--cookies-from-browser", browser)
	}
	return append(args,
		"-f", "bestaudio[ext=m4a]/bestaudio/best",
		"--no-playlist",
		"-o", "-",
		source,
	)
}

func startPipedDecoder(ctx context.Context, source string, seekSec int, speed float64, cookiesFrom string) (*Decoder, error) {
	feeder := exec.Command("yt-dlp", buildYouTubeArgs(source, cookiesFrom)...)
	feeder.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	feedOut, err := feeder.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("yt-dlp stdout pipe: %w", err)
	}
	if err := feeder.Start(); err != nil {
		return nil, fmt.Errorf("start yt-dlp: %w", err)
	}

	cmd := exec.Command("ffmpeg", buildFFmpegPipeArgs(seekSec, speed)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdin = feedOut

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = syscall.Kill(-feeder.Process.Pid, syscall.SIGKILL)
		_ = feeder.Wait()
		return nil, fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = syscall.Kill(-feeder.Process.Pid, syscall.SIGKILL)
		_ = feeder.Wait()
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	_ = feedOut.Close()

	d := &Decoder{cmd: cmd, feeder: feeder, stdout: stdout}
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
		if d.feeder != nil && d.feeder.Process != nil {
			_ = syscall.Kill(-d.feeder.Process.Pid, syscall.SIGKILL)
		}
		if d.cmd.Process != nil {
			_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = d.stdout.Close()
		d.waitErr = d.cmd.Wait()
		if d.feeder != nil {
			_ = d.feeder.Wait()
		}
	})
	return d.waitErr
}
