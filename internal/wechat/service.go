package wechat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/procmeans/sharelink/internal/httpclient"
	"github.com/procmeans/sharelink/internal/ytdlp"
)

var (
	ErrUpstream = errors.New("wechat: resolver request failed")
	ErrNoStream = errors.New("wechat: no downloadable video URL")
)

type Service struct {
	client        *http.Client
	endpoint      string
	bugPKEndpoint string
	runYTDLP      func(...string) ([]byte, error)
	bugPKMu       sync.Mutex
	nextBugPK     time.Time
}

func NewService() *Service {
	return &Service{
		client:        httpclient.NewNoRedirect(),
		endpoint:      "https://v.mtotech.com/api/resolve",
		bugPKEndpoint: "https://api.bugpk.com/api/short_videos",
		runYTDLP:      ytdlp.Run,
	}
}

type Video struct {
	Title   string
	PlayURL string
}

func (s *Service) Resolve(id string) (Video, error) {
	share := "https://weixin.qq.com/sph/" + id
	video, primaryErr := s.mtotech(share)
	if primaryErr == nil {
		return video, nil
	}
	video, backupErr := s.bugPK(share)
	if backupErr == nil {
		return video, nil
	}
	video, localErr := s.local(share)
	if localErr == nil {
		return video, nil
	}
	return Video{}, fmt.Errorf("mtotech: %w; BugPK: %w; yt-dlp: %w", primaryErr, backupErr, localErr)
}

func (s *Service) mtotech(share string) (Video, error) {
	body, err := json.Marshal(map[string]string{"url": share})
	if err != nil {
		return Video{}, err
	}
	resp, err := s.client.Post(s.endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return Video{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Video{}, fmt.Errorf("%w: HTTP %d", ErrUpstream, resp.StatusCode)
	}
	var result struct {
		OK   bool `json:"ok"`
		Data struct {
			Description string `json:"description"`
			H264        string `json:"h264_url"`
			H265        string `json:"h265_url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return Video{}, fmt.Errorf("%w: invalid JSON response", ErrUpstream)
	}
	if !result.OK {
		return Video{}, fmt.Errorf("%w: share link rejected", ErrUpstream)
	}
	for _, raw := range []string{result.Data.H264, result.Data.H265} {
		if isMediaURL(raw) {
			return Video{Title: result.Data.Description, PlayURL: raw}, nil
		}
	}
	return Video{}, ErrNoStream
}

func isMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "finder.video.qq.com" && u.User == nil
}

// Skip a busy backup rather than queue callers at the legacy gateway's 1 QPS limit.
func (s *Service) reserveBugPK() bool {
	s.bugPKMu.Lock()
	defer s.bugPKMu.Unlock()
	now := time.Now()
	if now.Before(s.nextBugPK) {
		return false
	}
	s.nextBugPK = now.Add(time.Second)
	return true
}

func (s *Service) bugPK(share string) (Video, error) {
	if !s.reserveBugPK() {
		return Video{}, fmt.Errorf("%w: rate limit (1 request/s)", ErrUpstream)
	}
	resp, err := s.client.Get(s.bugPKEndpoint + "?" + url.Values{"url": {share}}.Encode())
	if err != nil {
		return Video{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Video{}, fmt.Errorf("%w: HTTP %d", ErrUpstream, resp.StatusCode)
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return Video{}, fmt.Errorf("%w: invalid JSON response", ErrUpstream)
	}
	if result.Code != 200 {
		return Video{}, fmt.Errorf("%w: API code %d", ErrUpstream, result.Code)
	}
	if !isMediaURL(result.Data.URL) {
		return Video{}, ErrNoStream
	}
	return Video{Title: result.Data.Title, PlayURL: result.Data.URL}, nil
}

func (s *Service) local(share string) (Video, error) {
	out, err := s.runYTDLP("--ignore-config", "--no-playlist", "--no-warnings", "--skip-download", "-J", "-f", "best[protocol=https][ext=mp4]", "--", share)
	if err != nil {
		switch {
		case errors.Is(err, exec.ErrNotFound):
			return Video{}, fmt.Errorf("%w: executable missing", ErrUpstream)
		case strings.Contains(err.Error(), "Unsupported URL"):
			return Video{}, fmt.Errorf("%w: unsupported share link", ErrNoStream)
		default:
			return Video{}, fmt.Errorf("%w: extraction failed", ErrUpstream)
		}
	}
	var result struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return Video{}, fmt.Errorf("%w: invalid JSON response", ErrUpstream)
	}
	if !isMediaURL(result.URL) {
		return Video{}, ErrNoStream
	}
	return Video{Title: result.Title, PlayURL: result.URL}, nil
}
