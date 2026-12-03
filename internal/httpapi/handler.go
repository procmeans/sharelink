package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/procmeans/sharelink/internal/bilibili"
	"github.com/procmeans/sharelink/internal/douyin"
	"github.com/procmeans/sharelink/internal/extract"
	"github.com/procmeans/sharelink/internal/tiktok"
	"github.com/procmeans/sharelink/internal/wechat"
	"github.com/procmeans/sharelink/internal/xhs"
	"github.com/procmeans/sharelink/internal/yfsp"
	"github.com/procmeans/sharelink/internal/youtube"
)

// ExtractFunc is the dependency injected into the handler so tests can stub
// the extraction logic without touching the real implementation.
type ExtractFunc func(input string) (extract.Result, error)

type parseRequest struct {
	URL string `json:"url"`
}

type successResponse struct {
	Code     int               `json:"code"`
	Source   string            `json:"source,omitempty"`
	PlayURL  string            `json:"play_url,omitempty"`
	VideoURL string            `json:"video_url,omitempty"`
	AudioURL string            `json:"audio_url,omitempty"`
	Images   []string          `json:"images,omitempty"`
	Title    string            `json:"title,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
}

type errorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewHandler returns the top-level http.Handler for the service.
func NewHandler(extract ExtractFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", healthHandler)
	mux.HandleFunc("/api/parse", parseHandler(extract))
	return mux
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func parseHandler(extract ExtractFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, 1004, "method not allowed")
			return
		}

		var req parseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 1001, "invalid json body")
			return
		}
		if strings.TrimSpace(req.URL) == "" {
			writeError(w, http.StatusBadRequest, 1001, "url is required")
			return
		}

		res, err := extract(req.URL)
		if err != nil {
			status, code := mapError(err)
			writeError(w, status, code, err.Error())
			logRequest(req.URL, res.VideoID, "", "error", code, res.CacheHit, res.TTWidRefreshed, time.Since(start))
			return
		}

		writeJSON(w, http.StatusOK, successResponse{
			Code:     0,
			Source:   res.Source,
			PlayURL:  res.PlayURL,
			VideoURL: res.VideoURL,
			AudioURL: res.AudioURL,
			Images:   res.Images,
			Title:    res.Title,
			Headers:  res.Headers,
		})
		loggedURL := res.PlayURL
		if res.Source == "wechat" {
			// The signed download URL grants temporary access to the video.
			loggedURL = ""
		}
		logRequest(req.URL, res.VideoID, loggedURL, "ok", 0, res.CacheHit, res.TTWidRefreshed, time.Since(start))
	}
}

func mapError(err error) (int, int) {
	switch {
	case errors.Is(err, douyin.ErrNoShortURL),
		errors.Is(err, youtube.ErrNoVideoURL),
		errors.Is(err, bilibili.ErrNoVideoURL),
		errors.Is(err, yfsp.ErrNoVideoURL),
		errors.Is(err, xhs.ErrNoVideoURL),
		errors.Is(err, tiktok.ErrNoURL),
		errors.Is(err, extract.ErrUnsupportedURL):
		return http.StatusUnprocessableEntity, 1002
	case errors.Is(err, douyin.ErrInvalidRedirect):
		return http.StatusUnprocessableEntity, 1003
	case errors.Is(err, douyin.ErrUpstream),
		errors.Is(err, youtube.ErrUpstream),
		errors.Is(err, bilibili.ErrUpstream),
		errors.Is(err, yfsp.ErrUpstream),
		errors.Is(err, xhs.ErrUpstream),
		errors.Is(err, tiktok.ErrUpstream),
		errors.Is(err, wechat.ErrUpstream):
		return http.StatusBadGateway, 2001
	case errors.Is(err, douyin.ErrNoPlayURL),
		errors.Is(err, youtube.ErrNoStream),
		errors.Is(err, bilibili.ErrNoStream),
		errors.Is(err, yfsp.ErrNoStream),
		errors.Is(err, xhs.ErrNoStream),
		errors.Is(err, tiktok.ErrNoPlayURL),
		errors.Is(err, wechat.ErrNoStream):
		return http.StatusBadGateway, 2002
	default:
		return http.StatusInternalServerError, 1000
	}
}

func writeError(w http.ResponseWriter, status, code int, msg string) {
	writeJSON(w, status, errorResponse{Code: code, Message: msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func logRequest(input, videoID, playURL, result string, code int, cacheHit, ttwidRefreshed bool, dur time.Duration) {
	in := input
	if len(in) > 100 {
		in = in[:100]
	}
	slog.Info("parse",
		"input", in,
		"video_id", videoID,
		"play_url", playURL,
		"result", result,
		"code", code,
		"cache_hit", cacheHit,
		"ttwid_refreshed", ttwidRefreshed,
		"duration_ms", dur.Milliseconds(),
	)
}
