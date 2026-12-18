package recording

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

func checkDependencies(ctx context.Context, ffmpeg, ffprobe string) string {
	if _, err := exec.LookPath(ffmpeg); err != nil {
		return "recording encoder unavailable: install FFmpeg with libopus"
	}
	if _, err := exec.LookPath(ffprobe); err != nil {
		return "recording probe unavailable: install FFprobe"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders")
	cmd.WaitDelay = time.Second
	var output limitedBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil || output.overflow || !bytes.Contains(output.Bytes(), []byte("libopus")) {
		return "recording encoder unavailable: FFmpeg requires libopus"
	}
	return ""
}
