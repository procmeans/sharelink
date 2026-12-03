package wechat

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShortID(t *testing.T) {
	for input, want := range map[string]string{
		"https://weixin.qq.com/sph/Ab12":                   "Ab12",
		"分享：https://weixin.qq.com/sph/Ab12?from=share 看一看": "Ab12",
		"https://weixin.qq.com.example.org/sph/Ab12":       "",
		"https://weixin.qq.com/sph/":                       "",
	} {
		if got := ShortID(input); got != want {
			t.Errorf("ShortID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMtotech(t *testing.T) {
	const url264 = "https://finder.video.qq.com/play?id=1"
	const url265 = "https://finder.video.qq.com/play?id=2"
	for _, tc := range []struct {
		name, body, wantURL string
		status              int
		wantErr             error
	}{
		{"prefer H264", `{"ok":true,"data":{"description":"demo","h264_url":"` + url264 + `","h265_url":"` + url265 + `"}}`, url264, 200, nil},
		{"fallback H265", `{"ok":true,"data":{"description":"demo","h265_url":"` + url265 + `"}}`, url265, 200, nil},
		{"empty", `{"ok":true,"data":{}}`, "", 200, ErrNoStream},
		{"unexpected host", `{"ok":true,"data":{"h264_url":"https://other.example/file"}}`, "", 200, ErrNoStream},
		{"rejected", `{"ok":false}`, "", 200, ErrUpstream},
		{"rate limited", "", "", 429, ErrUpstream},
		{"malformed", "<html>", "", 200, ErrUpstream},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]string
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload) != 1 || payload["url"] != "https://weixin.qq.com/sph/Ab12" || r.Method != http.MethodPost {
					t.Errorf("unexpected request: %s %v (%v)", r.Method, payload, err)
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			s := Service{client: server.Client(), endpoint: server.URL}
			got, err := s.mtotech("https://weixin.qq.com/sph/Ab12")
			if !errors.Is(err, tc.wantErr) || got.PlayURL != tc.wantURL || (err == nil && got.Title != "demo") {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}
