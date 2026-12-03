package wechat

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestFallbackOrder(t *testing.T) {
	const share = "https://weixin.qq.com/sph/Ab12"
	const cdn = "https://finder.video.qq.com/video"
	for _, tc := range []struct {
		name, mtotech, bugpk, ytdlp string
		wantCalls                   []string
	}{
		{"primary", `{"ok":true,"data":{"h264_url":"` + cdn + `"}}`, "", "", []string{"mtotech"}},
		{"bugpk", `{"ok":false}`, `{"code":200,"data":{"type":"video","title":"backup","url":"` + cdn + `"}}`, "", []string{"mtotech", "bugpk"}},
		{"yt-dlp", `{}`, `{"code":200,"data":{"url":"https://example.org/bad"}}`, `{"title":"local","url":"` + cdn + `"}`, []string{"mtotech", "bugpk", "yt-dlp"}},
		{"all fail", `{}`, `{"code":429}`, "", []string{"mtotech", "bugpk", "yt-dlp"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				name := strings.TrimPrefix(r.URL.Path, "/")
				calls = append(calls, name)
				switch name {
				case "mtotech":
					fmt.Fprint(w, tc.mtotech)
				case "bugpk":
					if r.Method != "GET" || r.URL.Query().Get("url") != share {
						t.Errorf("unexpected request %s %s", r.Method, r.URL)
					}
					fmt.Fprint(w, tc.bugpk)
				default:
					t.Errorf("unexpected route %s", name)
				}
			}))
			defer server.Close()
			s := NewService()
			s.endpoint = server.URL + "/mtotech"
			s.bugPKEndpoint = server.URL + "/bugpk"
			s.runYTDLP = func(args ...string) ([]byte, error) {
				calls = append(calls, "yt-dlp")
				if args[len(args)-1] != share || !slices.Contains(args, "--ignore-config") {
					t.Fatalf("unexpected arguments: %q", args)
				}
				if tc.ytdlp == "" {
					return nil, errors.New("Unsupported URL")
				}
				return []byte(tc.ytdlp), nil
			}
			got, err := s.Resolve("Ab12")
			if !slices.Equal(calls, tc.wantCalls) {
				t.Fatalf("called %v, want %v", calls, tc.wantCalls)
			}
			if tc.name == "all fail" {
				if err == nil || !strings.Contains(err.Error(), "BugPK") || !strings.Contains(err.Error(), "yt-dlp") || !strings.Contains(err.Error(), "mtotech") {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err != nil || got.PlayURL != cdn {
				t.Fatalf("got %+v, %v", got, err)
			}
			if tc.name == "bugpk" && got.Title != "backup" || tc.name == "yt-dlp" && got.Title != "local" {
				t.Errorf("unexpected title %q", got.Title)
			}
		})
	}
}
