package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The same table is checked against the preview in
// tests/inline-download-ui.test.mjs.
func TestLongCarouselCaptionWrapsInsteadOfFailing(t *testing.T) {
	cases := []struct {
		caption  string
		advanced bool
		size     int
		want     string
		wantSize int
	}{
		{"짧은 문구\n둘째 줄", false, 76, "짧은 문구\n둘째 줄", 76},
		{strings.Repeat("가", 25), false, 76, strings.Repeat("가", 25), 40},
		{strings.Repeat("가", 30), false, 76, strings.Repeat("가", 15) + "\n" + strings.Repeat("가", 15), 66},
		{"영탁이 말하는 연애의 조건 이거 하나면 충분하다고 합니다 정말로", false, 76, "영탁이 말하는 연애의 조건 이거\n하나면 충분하다고 합니다 정말로", 66},
		{"연애의 조건은 딱 하나라고 말한 영탁", true, 76, "연애의 조건은 딱\n하나라고 말한 영탁", 76},
	}
	for _, c := range cases {
		s := &segmentSpec{End: 10, Kind: "carousel", Caption: c.caption, Advanced: c.advanced, Size: c.size, Color: "#ffffff", X: 50, Y: 72, Fit: "cover", Position: "auto"}
		if err := s.validate(); err != nil {
			t.Fatal(err)
		}
		wrapSegmentCaption(s)
		size, _, _, _, err := segmentBodyLayout(s)
		if err != nil || s.Caption != c.want || size != c.wantSize {
			t.Errorf("%q => %q size=%d err=%v", c.caption, s.Caption, size, err)
		}
	}
}

func TestCaptionTooLongForCardIsRejectedBeforeDownload(t *testing.T) {
	old := appChannel
	appChannel = "stable"
	defer func() { appChannel = old }()
	root := t.TempDir()
	a := newApp(filepath.Join(root, "data"), filepath.Join(root, "downloads"))
	body, _ := json.Marshal(map[string]any{
		"url": "https://www.youtube.com/watch?v=aaaaaaaaaaa", "start_seconds": 0, "end_seconds": 5, "kind": "carousel",
		"caption": strings.Repeat("가", 200), "advanced": true, "size": 110, "color": "#ffffff", "x": 50, "y": 72, "fit": "cover",
	})
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/segment", bytes.NewReader(body)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "본문이 길어서") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if len(a.state.Jobs) != 0 {
		t.Fatal("rejected caption must not start a download")
	}
}

func TestSegmentRenderReasonIsSpecificAndPathFree(t *testing.T) {
	for err, want := range map[error]string{
		errors.New("quality-storage"):                               "저장하지 못했어",
		errors.New("rendered MP4 audio track missing"):              "검사를 통과하지",
		errors.New("POP font not installed"):                        "글꼴",
		&exec.Error{Name: `C:\secret\ffmpeg.exe`, Err: exec.ErrDot}: "변환 도구",
	} {
		got := segmentRenderReason(err)
		if !strings.Contains(got, want) || strings.Contains(got, "secret") {
			t.Errorf("%v => %q", err, got)
		}
	}
}
