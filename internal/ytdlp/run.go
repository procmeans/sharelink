// Package ytdlp runs the local yt-dlp executable.
package ytdlp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const timeout = 60 * time.Second

// Run executes yt-dlp from PATH, folding its last stderr line into the
// error so failures like "Sign in to confirm you're not a bot" are visible.
func Run(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("yt-dlp not found in PATH (install with: brew install yt-dlp): %w", exec.ErrNotFound)
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("yt-dlp timed out after %s", timeout)
		}
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("yt-dlp: %v: %s", err, lines[len(lines)-1])
	}
	return stdout.Bytes(), nil
}
