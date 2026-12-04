package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	bridgeVideo    = "https://www.youtube.com/watch?v=XXXXXXXXXXX"
	bridgeV1Origin = "https://n-f6a7nwpnid3wtwnp55otlgtgnmq6kwy253hryni-0lu-script.googleusercontent.com"
)

func bridgeTestApp(t *testing.T) *App {
	t.Helper()
	oldChannel, oldVersion := appChannel, appVersion
	appChannel, appVersion = "stable", appDefaultVersion
	t.Cleanup(func() { appChannel, appVersion = oldChannel, oldVersion })
	t.Setenv("CLIPCATCH_PREVIEW_FONT", "")
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("WINDIR", t.TempDir())
	a := discoveryApp(t)
	a.updateCheck.nextAutomatic = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	t.Cleanup(a.stopWork)
	return a
}

func bridgeRequest(a *App, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	r.Header.Set("Origin", bridgeV1Origin)
	r.Header.Set("Content-Type", "application/json; charset=UTF-8")
	w := httptest.NewRecorder()
	a.serveHTTP(w, r)
	return w
}

func bridgeBody(url string, start, end int, caption string) string {
	return fmt.Sprintf(`{"source_url":%q,"start_seconds":%d,"end_seconds":%d,"caption":%q}`, url, start, end, caption)
}

func bridgeError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Code    string `json:"error_code"`
		Message string `json:"message"`
	}
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Code != code || body.Message == "" ||
		w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("want %d %s, got %d %s", status, code, w.Code, w.Body.String())
	}
}

type bridgeAcceptance struct {
	ID        string `json:"job_id"`
	Duplicate bool   `json:"duplicate"`
}

func bridgeAccept(t *testing.T, w *httptest.ResponseRecorder) bridgeAcceptance {
	t.Helper()
	var got struct {
		ID        string `json:"job_id"`
		Duplicate *bool  `json:"duplicate"`
	}
	if w.Code != http.StatusAccepted || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.ID == "" || got.Duplicate == nil {
		t.Fatalf("want accepted job ID, got %d %s", w.Code, w.Body.String())
	}
	return bridgeAcceptance{ID: got.ID, Duplicate: *got.Duplicate}
}

func bridgeLocalPost(a *App, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://127.0.0.1:8765"+path, strings.NewReader(body))
	r.Header.Set("Origin", "http://127.0.0.1:8765")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.serveHTTP(w, r)
	return w
}

func TestBridgeV1HTTPBoundary(t *testing.T) {
	a := bridgeTestApp(t)
	body := bridgeBody(bridgeVideo, 0, 1, "")
	for _, tc := range []struct {
		name    string
		origins []string
	}{
		{"missing", nil},
		{"null", []string{"null"}},
		{"different", []string{"https://n-other-0lu-script.googleusercontent.com"}},
		{"suffix", []string{bridgeV1Origin + ".example.org"}},
		{"uppercase host", []string{"https://" + strings.ToUpper(strings.TrimPrefix(bridgeV1Origin, "https://"))}},
		{"http", []string{strings.Replace(bridgeV1Origin, "https://", "http://", 1)}},
		{"port", []string{bridgeV1Origin + ":443"}},
		{"trailing slash", []string{bridgeV1Origin + "/"}},
		{"path", []string{bridgeV1Origin + "/bridge"}},
		{"user info", []string{strings.Replace(bridgeV1Origin, "https://", "https://user@", 1)}},
		{"three digits", []string{strings.Replace(bridgeV1Origin, "-0lu-", "-100lu-", 1)}},
		{"no digits", []string{strings.Replace(bridgeV1Origin, "-0lu-", "-lu-", 1)}},
		{"non-digit", []string{strings.Replace(bridgeV1Origin, "-0lu-", "-xlu-", 1)}},
		{"negative", []string{strings.Replace(bridgeV1Origin, "-0lu-", "--1lu-", 1)}},
		{"joined", []string{bridgeV1Origin + ", " + bridgeV1Origin}},
		{"repeated", []string{bridgeV1Origin, bridgeV1Origin}},
		{"different repeated", []string{bridgeV1Origin, strings.Replace(bridgeV1Origin, "-0lu-", "-1lu-", 1)}},
		{"web suffix", []string{"https://owned.siwonai.ai.example.com"}},
		{"web HTTP", []string{"http://owned.siwonai.ai"}},
		{"web trailing slash", []string{"https://owned.siwonai.ai/"}},
		{"web uppercase", []string{"https://Owned.siwonai.ai"}},
		{"web port", []string{"https://owned.siwonai.ai:443"}},
		{"web repeated", []string{"https://owned.siwonai.ai", bridgeV1Origin}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, method := range []string{"GET", "POST", "OPTIONS"} {
				path := bridgeV1JobPath
				if method == "GET" {
					path = bridgeV1StatusPath
				}
				r := httptest.NewRequest(method, "http://localhost:8765"+path, strings.NewReader(body))
				for _, origin := range tc.origins {
					r.Header.Add("Origin", origin)
				}
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				a.serveHTTP(w, r)
				bridgeError(t, w, 403, "FORBIDDEN")
				for header := range w.Header() {
					if strings.HasPrefix(header, "Access-Control-") {
						t.Fatalf("rejected request set %s", header)
					}
				}
			}
		})
	}
	for _, path := range []string{bridgeV1StatusPath, bridgeV1JobPath, bridgeV1ResultPath} {
		w := bridgeRequest(a, "OPTIONS", path, "")
		h := w.Header()
		if w.Code != 204 || w.Body.Len() != 0 ||
			h.Get("Access-Control-Allow-Origin") != bridgeV1Origin || h.Get("Vary") != "Origin" ||
			h.Get("Access-Control-Allow-Methods") != "GET, POST" || h.Get("Access-Control-Allow-Headers") != "Content-Type" ||
			h.Get("Access-Control-Max-Age") != "600" || h.Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("preflight: %d %v %q", w.Code, h, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "http://invalid.test"+bridgeV1JobPath, strings.NewReader(body))
	r.Header.Set("Origin", bridgeV1Origin)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.serveHTTP(w, r)
	if w.Code != 403 || w.Body.String() != "Local access only\n" || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("Host precedence: %d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/state", 200},
		{"POST", "/api/download", 403},
		{"POST", "/bridge/download", 403},
		{"GET", bridgeV1StatusPath + "/", 404},
		{"GET", "/api/bridge/v2/status", 404},
	} {
		w = bridgeRequest(a, tc.method, tc.path, body)
		if w.Code != tc.status || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, w.Code, w.Header())
		}
	}
	w = bridgeRequest(a, "GET", bridgeV1JobPath, "")
	bridgeError(t, w, 405, "BAD_REQUEST")
	if w.Header().Get("Access-Control-Allow-Origin") != bridgeV1Origin || w.Header().Get("Vary") != "Origin" {
		t.Fatal("allowed method error lost CORS")
	}
	if len(a.state.Jobs) != 0 || len(a.queue) != 0 || a.workspaceIdleTimer != nil {
		t.Fatal("HTTP boundary changed jobs or idle timer")
	}
	if runtimePort() != "8765" {
		t.Fatal("stable uses a non-production port")
	}
	appChannel = "test"
	for _, path := range []string{bridgeV1StatusPath, bridgeV1JobPath, bridgeV1ResultPath} {
		for _, method := range []string{"GET", "OPTIONS", "POST"} {
			w = bridgeRequest(a, method, path, body)
			if w.Code != 404 || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("TEST2 %s %s exposed v1: %d %v", method, path, w.Code, w.Header())
			}
		}
		if w := bridgeLocalPost(a, path, body); w.Code != 404 {
			t.Errorf("TEST2 local POST %s: %d", path, w.Code)
		}
	}
}

func TestBridgeV1WebOrigin(t *testing.T) {
	a := bridgeTestApp(t)
	const origin = "https://owned.siwonai.ai"
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, bridgeV1StatusPath, http.StatusOK},
		{http.MethodPost, bridgeV1JobPath, http.StatusAccepted},
		{http.MethodOptions, bridgeV1JobPath, http.StatusNoContent},
		{http.MethodOptions, bridgeV1ResultPath, http.StatusNoContent},
	} {
		var body string
		if tc.method == http.MethodPost {
			body = bridgeBody(bridgeVideo, 0, 3, "")
		}
		r := httptest.NewRequest(tc.method, "http://127.0.0.1:8765"+tc.path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		if tc.method == http.MethodOptions {
			r.Header.Set("Access-Control-Request-Private-Network", "true")
		}
		w := httptest.NewRecorder()
		a.serveHTTP(w, r)
		h := w.Header()
		if w.Code != tc.status || h.Get("Access-Control-Allow-Origin") != origin || h.Get("Vary") != "Origin" {
			t.Errorf("%s %s: want %d with CORS, got %d %v", tc.method, tc.path, tc.status, w.Code, h)
			continue
		}
		switch tc.method {
		case http.MethodOptions:
			if w.Body.Len() != 0 || h.Get("Access-Control-Allow-Methods") != "GET, POST" ||
				h.Get("Access-Control-Allow-Headers") != "Content-Type" || h.Get("Access-Control-Max-Age") != "600" ||
				h.Get("Content-Type") != "application/json; charset=utf-8" || h.Get("Access-Control-Allow-Private-Network") != "" {
				t.Errorf("%s preflight differs from the bridge: %v", tc.path, h)
			}
		case http.MethodPost:
			job := a.getJob(bridgeAccept(t, w).ID)
			if job == nil || job.Segment == nil || job.Segment.Caption != "" {
				t.Fatal("empty caption was not queued")
			}
		}
	}
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/state", nil)
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	a.serveHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("existing API CORS changed: %d %v", w.Code, w.Header())
	}
}

func TestBridgeV1Result(t *testing.T) {
	a := bridgeTestApp(t)
	id := bridgeAccept(t, bridgeRequest(a, http.MethodPost, bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))).ID
	result := bridgeV1ResultPath + "?id=" + id
	bridgeError(t, bridgeRequest(a, http.MethodGet, result, ""), http.StatusConflict, "NOT_READY")

	const contents = "MP4 fixture bytes"
	file := filepath.Join(t.TempDir(), "completed clip.mp4")
	if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	a.mutateJob(id, func(j *Job) { j.Status, j.File = "done", file })
	s := bridgeResultTestServer(t, a, a.serveHTTP)
	for _, tc := range []struct {
		origin, byteRange, body string
		status                  int
	}{
		{"https://owned.siwonai.ai", "", contents, http.StatusOK},
		{bridgeV1Origin, "", contents, http.StatusOK},
		{"https://owned.siwonai.ai", "bytes=4-10", "fixture", http.StatusPartialContent},
	} {
		resp := bridgeResultTestGET(t, s, result, tc.origin, tc.byteRange)
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		h := resp.Header
		if err != nil || resp.StatusCode != tc.status || string(body) != tc.body || h.Get("Content-Type") != "video/mp4" ||
			h.Get("Access-Control-Allow-Origin") != tc.origin || h.Get("Vary") != "Origin" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("result from %s: %d %v %q (%v)", tc.origin, resp.StatusCode, h, body, err)
		}
		if tc.byteRange != "" && h.Get("Content-Range") != "bytes 4-10/17" {
			t.Errorf("unexpected content range: %q", h.Get("Content-Range"))
		}
	}
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765"+result, nil)
	r.Header.Set("Origin", "https://example.com")
	w := httptest.NewRecorder()
	a.serveHTTP(w, r)
	bridgeError(t, w, http.StatusForbidden, "FORBIDDEN")
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("rejected result request set CORS")
	}
	for _, query := range []string{"", "?path=completed.mp4", "?id=..%2F" + id, "?id=..%5C" + id, "?id=" + id + "&id=1-2", "?id=" + id + "&path=completed.mp4"} {
		bridgeError(t, bridgeRequest(a, http.MethodGet, bridgeV1ResultPath+query, ""), http.StatusBadRequest, "BAD_REQUEST")
	}
	bridgeError(t, bridgeRequest(a, http.MethodGet, bridgeV1ResultPath+"?id=1-2", ""), http.StatusNotFound, "NOT_FOUND")
	t.Run("symlink", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "symlink.mp4")
		if err := os.Symlink(file, link); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("Windows symlink privilege unavailable: %v", err)
			}
			t.Fatal(err)
		}
		a.mutateJob(id, func(j *Job) { j.File = link })
		t.Cleanup(func() { a.mutateJob(id, func(j *Job) { j.File = file }) })
		bridgeError(t, bridgeRequest(a, http.MethodGet, result, ""), http.StatusNotFound, "NOT_FOUND")
	})
	a.mutateJob(id, func(j *Job) { j.Status = "error" })
	bridgeError(t, bridgeRequest(a, http.MethodGet, result, ""), http.StatusConflict, "NOT_READY")
	a.mutateJob(id, func(j *Job) { j.Status, j.File = "done", "" })
	bridgeError(t, bridgeRequest(a, http.MethodGet, result, ""), http.StatusNotFound, "NOT_FOUND")
	a.mutateJob(id, func(j *Job) { j.File = file })
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	bridgeError(t, bridgeRequest(a, http.MethodGet, result, ""), http.StatusNotFound, "NOT_FOUND")
	if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	a.mutateJob(id, func(j *Job) { j.BridgeKey = "" })
	bridgeError(t, bridgeRequest(a, http.MethodGet, result, ""), http.StatusNotFound, "NOT_FOUND")
}

func TestBridgeV1AccountOrigins(t *testing.T) {
	a := bridgeTestApp(t)
	accounts := []string{"0", "1", "12"}
	for i, account := range accounts {
		t.Run(account+"lu", func(t *testing.T) {
			origin := strings.Replace(bridgeV1Origin, "-0lu-", "-"+account+"lu-", 1)
			for _, tc := range []struct {
				method, path string
				status       int
			}{
				{http.MethodGet, bridgeV1StatusPath, http.StatusOK},
				{http.MethodOptions, bridgeV1StatusPath, http.StatusNoContent},
				{http.MethodOptions, bridgeV1JobPath, http.StatusNoContent},
				{http.MethodPost, bridgeV1JobPath, http.StatusAccepted},
			} {
				var body string
				if tc.method == http.MethodPost {
					body = bridgeBody(bridgeVideo, i, i+1, "")
				}
				r := httptest.NewRequest(tc.method, "http://127.0.0.1:8765"+tc.path, strings.NewReader(body))
				r.Header.Set("Origin", origin)
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				a.serveHTTP(w, r)
				if w.Code != tc.status || w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Vary") != "Origin" {
					t.Errorf("%s %s from %s: want %d with matching CORS, got %d %v", tc.method, tc.path, origin, tc.status, w.Code, w.Header())
				}
			}
		})
	}
	if len(a.state.Jobs) != len(accounts) || len(a.queue) != len(accounts) {
		t.Fatal("each accepted origin must be able to enqueue a job")
	}
}

func TestBridgeV1Validation(t *testing.T) {
	a := bridgeTestApp(t)
	valid := bridgeBody(bridgeVideo, 0, 1, "")
	r := httptest.NewRequest("POST", "http://localhost:8765"+bridgeV1JobPath, strings.NewReader(valid))
	r.Header.Set("Origin", bridgeV1Origin)
	r.Header.Set("Content-Type", "application/jsonish")
	w := httptest.NewRecorder()
	a.serveHTTP(w, r)
	bridgeError(t, w, 415, "BAD_CONTENT_TYPE")
	for _, tc := range []struct{ name, body, code string }{
		{"null object", "null", "BAD_REQUEST"},
		{"array", "[]", "BAD_REQUEST"},
		{"trailing object", valid + " {}", "BAD_REQUEST"},
		{"oversize", valid + strings.Repeat(" ", 16000), "BAD_REQUEST"},
		{"malformed UTF-8", strings.Replace(valid, `""`, "\"\xff\"", 1), "BAD_REQUEST"},
		{"missing URL", `{"start_seconds":0,"end_seconds":1}`, "BAD_URL"},
		{"disallowed host", bridgeBody("https://example.com/video", 0, 1, ""), "BAD_URL"},
		{"Reddit", bridgeBody("https://www.reddit.com/r/aww/comments/1wilsax/puppy/", 0, 1, ""), "BAD_URL"},
		{"missing start", strings.Replace(valid, `"start_seconds":0,`, "", 1), "BAD_RANGE"},
		{"null end", strings.Replace(valid, `"end_seconds":1`, `"end_seconds":null`, 1), "BAD_RANGE"},
		{"fraction", strings.Replace(valid, `"start_seconds":0`, `"start_seconds":0.5`, 1), "BAD_REQUEST"},
		{"string range", strings.Replace(valid, `"end_seconds":1`, `"end_seconds":"1"`, 1), "BAD_REQUEST"},
		{"negative", bridgeBody(bridgeVideo, -1, 1, ""), "BAD_RANGE"},
		{"empty range", bridgeBody(bridgeVideo, 1, 1, ""), "BAD_RANGE"},
		{"too long", bridgeBody(bridgeVideo, 1, 3602, ""), "BAD_RANGE"},
		{"null caption", strings.Replace(valid, `"caption":""`, `"caption":null`, 1), "BAD_CAPTION"},
		{"wrong caption type", strings.Replace(valid, `"caption":""`, `"caption":[]`, 1), "BAD_CAPTION"},
		{"raw 221 runes", bridgeBody(bridgeVideo, 0, 1, strings.Repeat(" ", 220)+"글"), "BAD_CAPTION"},
		{"whitespace", bridgeBody(bridgeVideo, 0, 1, " \r\n\t"), "BAD_CAPTION"},
		{"control", strings.Replace(valid, `"caption":""`, `"caption":"a\u0000b"`, 1), "BAD_CAPTION"},
		{"nine lines", bridgeBody(bridgeVideo, 0, 1, strings.Repeat("줄\n", 8)+"줄"), "BAD_CAPTION"},
		{"cannot shrink", bridgeBody(bridgeVideo, 0, 1, strings.Repeat("글", 26)), "BAD_CAPTION"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := bridgeRequest(a, "POST", bridgeV1JobPath, tc.body)
			bridgeError(t, w, 400, tc.code)
			if w.Header().Get("Access-Control-Allow-Origin") != bridgeV1Origin || w.Header().Get("Vary") != "Origin" {
				t.Fatal("validation error lost CORS")
			}
		})
	}
	bridgeError(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 1, "본문")), 409, "FONT_MISSING")
	a.state.Phase = "preparing"
	bridgeError(t, bridgeRequest(a, "POST", bridgeV1JobPath, valid), 409, "NOT_READY")
	a.state.Phase = "ready"
	a.state.AppUpdate.Status = "installing"
	bridgeError(t, bridgeRequest(a, "POST", bridgeV1JobPath, valid), 409, "BLOCKED")
	a.state.AppUpdate.Status = "current"
	a.stopping = true
	bridgeError(t, bridgeRequest(a, "POST", bridgeV1JobPath, valid), 409, "BLOCKED")
	a.stopping = false
	if len(a.state.Jobs) != 0 || len(a.queue) != 0 || a.created != 0 {
		t.Fatal("rejected job left state behind")
	}
	longOffset := strings.Replace(bridgeBody(bridgeVideo, 86401, 90001, ""), `"caption":""`, `"new_field":{"ignored":true}`, 1)
	job := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, longOffset))
	if got := a.getJob(job.ID).Segment; got.Start != 86401 || got.End != 90001 || got.Caption != "" || got.Kind != "carousel" || got.Fit != "cover" {
		t.Fatalf("unexpected segment: %+v", got)
	}
	manual := fmt.Sprintf(`{"url":%q,"start_seconds":86401,"end_seconds":86402,"kind":"clip"}`, bridgeVideo)
	if w := bridgeLocalPost(a, "/api/segment", manual); w.Code != 400 {
		t.Fatalf("manual 24-hour bound: %d %s", w.Code, w.Body.String())
	}
	manual = fmt.Sprintf(`{"url":%q,"start_seconds":0,"end_seconds":1,"kind":"carousel","caption":""}`, bridgeVideo)
	if w := bridgeLocalPost(a, "/api/segment", manual); w.Code != 400 {
		t.Fatalf("manual empty caption: %d %s", w.Code, w.Body.String())
	}
}

func TestBridgeV1ConcurrentDedupAndLimit(t *testing.T) {
	a := bridgeTestApp(t)
	batch := func(bodies []string) []*httptest.ResponseRecorder {
		replies := make([]*httptest.ResponseRecorder, len(bodies))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i, body := range bodies {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				replies[i] = bridgeRequest(a, "POST", bridgeV1JobPath, body)
			}()
		}
		close(start)
		wg.Wait()
		return replies
	}
	same := make([]string, 12)
	for i := range same {
		same[i] = bridgeBody(bridgeVideo+"&utm_medium=test", 0, 1, "")
	}
	var first string
	newJobs := 0
	for _, w := range batch(same) {
		got := bridgeAccept(t, w)
		if first == "" {
			first = got.ID
		}
		if got.ID != first {
			t.Fatal("same request was accepted with different IDs")
		}
		if !got.Duplicate {
			newJobs++
		}
	}
	if newJobs != 1 || len(a.queue) != 1 {
		t.Fatalf("created %d jobs, queue length %d", newJobs, len(a.queue))
	}
	distinct := make([]string, 24)
	for i := range distinct {
		distinct[i] = bridgeBody(bridgeVideo, i+1, i+2, "")
	}
	accepted, limited := 0, 0
	for _, w := range batch(distinct) {
		if w.Code == 429 {
			bridgeError(t, w, 429, "TOO_MANY")
			limited++
		} else {
			if bridgeAccept(t, w).Duplicate {
				t.Fatal("distinct request matched another job")
			}
			accepted++
		}
	}
	if accepted != 19 || limited != 5 || len(a.queue) != 20 {
		t.Fatalf("accepted %d limited %d queue %d", accepted, limited, len(a.queue))
	}
	sameWithoutCaption := strings.Replace(bridgeBody(bridgeVideo, 0, 1, ""), `,"caption":""`, "", 1)
	a.mu.Lock()
	a.state.Phase = "preparing"
	a.state.AppUpdate.Status = "installing"
	a.mu.Unlock()
	if got := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, sameWithoutCaption)); got.ID != first || !got.Duplicate {
		t.Fatalf("duplicate lost under readiness/update/limit gates: %+v", got)
	}
	a.mu.Lock()
	a.state.Phase = "ready"
	a.state.AppUpdate.Status = "current"
	a.mu.Unlock()
	file := filepath.Join(a.saveDir, "result.mp4")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	a.mutateJob(first, func(j *Job) { j.Status, j.File = "done", file })
	if got := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 100, 101, ""))); got.Duplicate || got.ID == first {
		t.Fatalf("slot not released: %+v", got)
	}
	if got := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, sameWithoutCaption)); !got.Duplicate || got.ID != first {
		t.Fatalf("completed job was not reused: %+v", got)
	}
}

func TestBridgeV1RawCaptionAndSharedQueue(t *testing.T) {
	a := bridgeTestApp(t)
	fakeFont := filepath.Join(t.TempDir(), "fixture.ttf")
	if err := os.WriteFile(fakeFont, append([]byte{0, 1, 0, 0}, make([]byte, 1024)...), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLIPCATCH_PREVIEW_FONT", fakeFont)
	a.queue = make(chan string, 2)
	bodies := []string{bridgeBody(bridgeVideo, 0, 3, " 문구 "), bridgeBody(bridgeVideo, 0, 3, "문구")}
	first := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bodies[0]))
	second := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bodies[1]))
	if second.Duplicate || second.ID == first.ID || a.getJob(second.ID).Segment.Caption != a.getJob(first.ID).Segment.Caption {
		t.Fatal("raw caption identity was mixed with render trimming")
	}
	bridgeError(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 2, "")), 409, "BLOCKED")
	if len(a.state.Jobs) != 2 || a.created != 2 || len(a.queue) != 2 {
		t.Fatal("queue saturation left a job or changed creation state")
	}
	t.Setenv("CLIPCATCH_PREVIEW_FONT", "")
	a.mutateJob(first.ID, func(j *Job) { j.Status, j.Stage = "downloading", "rendering" })
	if got := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bodies[0])); !got.Duplicate || got.ID != first.ID {
		t.Fatalf("running duplicate lost with missing font/full queue: %+v", got)
	}
}

func TestBridgeV1StatusProjection(t *testing.T) {
	a := bridgeTestApp(t)
	w := bridgeRequest(a, "GET", bridgeV1StatusPath, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"jobs":[]`) ||
		!strings.Contains(w.Body.String(), `"api":1`) || !strings.Contains(w.Body.String(), `"ready":true`) ||
		!strings.Contains(w.Body.String(), `"font":false`) ||
		!strings.Contains(w.Body.String(), `"app":{"channel":"stable","version":"`+appDefaultVersion+`"}`) {
		t.Fatalf("unexpected empty status: %d %s", w.Code, w.Body.String())
	}
	a.state.Jobs = []*Job{
		{ID: "q", BridgeKey: "1", Status: "queued", Percent: -5, URL: "secret-url", Segment: &segmentSpec{Caption: "secret-caption"}},
		{ID: "dl", BridgeKey: "2", Status: "downloading", Percent: 21.3},
		{ID: "r", BridgeKey: "3", Status: "downloading", Stage: "rendering", Percent: math.NaN()},
		{ID: "d", BridgeKey: "4", Status: "done", Stage: "rendering", Percent: 140, File: `C:\private-path\ClipCatch_1.mp4`},
		{ID: "e", BridgeKey: "5", Status: "error", Stage: "rendering", Percent: math.Inf(1), File: "secret-path", ErrorCode: "CC-425", ErrorTitle: "영상 제작 실패", Detail: "raw-secret"},
		{ID: "c", BridgeKey: "6", Status: "cancelled", Stage: "rendering", ErrorCode: "CC-199", ErrorTitle: "secret", File: "secret"},
		{ID: "manual", Status: "done", File: "secret-manual-file"},
	}
	w = bridgeRequest(a, "GET", bridgeV1StatusPath+"?ids=q,dl,r,d,e,c,manual,missing", "")
	want := []bridgeV1JobStatus{
		{ID: "q", Status: "queued"}, {ID: "dl", Status: "downloading", Percent: 21.3},
		{ID: "r", Status: "rendering"}, {ID: "d", Status: "done", Percent: 100, FileName: "ClipCatch_1.mp4"},
		{ID: "e", Status: "error", ErrorCode: "CC-425", ErrorTitle: "영상 제작 실패"}, {ID: "c", Status: "cancelled"},
		{ID: "manual", Status: "unknown"}, {ID: "missing", Status: "unknown"},
	}
	var result struct{ Jobs []bridgeV1JobStatus }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Jobs) != len(want) {
		t.Fatalf("unexpected status: %d %s", w.Code, w.Body.String())
	}
	for i, job := range result.Jobs {
		if job != want[i] {
			t.Fatalf("job %d: got %+v, want %+v", i, job, want[i])
		}
	}
	if strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "private-path") {
		t.Fatalf("status exposed private data: %s", w.Body.String())
	}
	query := bridgeV1StatusPath + "?ids=" + strings.Repeat("x,", 49) + "x"
	if w = bridgeRequest(a, "GET", query, ""); w.Code != 200 {
		t.Fatalf("50 IDs should work: %d %s", w.Code, w.Body.String())
	}
	bridgeError(t, bridgeRequest(a, "GET", query+",x", ""), 400, "BAD_REQUEST")
}

func TestBridgeV1HistoryAndManualRetry(t *testing.T) {
	a := bridgeTestApp(t)
	body := bridgeBody(bridgeVideo, 0, 3, "")
	first := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body))
	key := canonicalJobKey(bridgeVideo)
	if a.hasQueuedDownloadLocked(key) {
		t.Fatal("bridge work occupied the ordinary download key")
	}
	a.mutateJob(first.ID, func(j *Job) { j.Status = "error" })
	a.mu.Lock()
	a.state.Jobs = append(a.state.Jobs, &Job{ID: "manual", URL: bridgeVideo, Status: "error"})
	a.mu.Unlock()
	w := bridgeLocalPost(a, "/api/retry-failed", "{}")
	if w.Code != 200 || a.getJob(first.ID).Status != "error" || a.getJob("manual").Status != "queued" {
		t.Fatalf("manual retry isolation: %d %s", w.Code, w.Body.String())
	}
	second := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body))
	if first.ID == second.ID || second.Duplicate {
		t.Fatal("failed job could not be reposted")
	}
	w = bridgeLocalPost(a, "/api/cancel-download", fmt.Sprintf(`{"id":%q}`, second.ID))
	if w.Code != 200 || a.getJob(second.ID).BridgeFinishedAt.IsZero() {
		t.Fatalf("local cancel did not record completion: %d %s", w.Code, w.Body.String())
	}
	third := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body))
	if third.Duplicate || third.ID == second.ID {
		t.Fatal("cancelled job could not be reposted")
	}
	file := filepath.Join(a.saveDir, "ClipCatch_test.mp4")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	a.mutateJob(third.ID, func(j *Job) { j.Status, j.File = "done", file })
	a.saveHistory()
	if _, ok := a.existingDownloadLocked(key); ok || len(a.downloaded) != 0 {
		t.Fatal("bridge output entered ordinary download index")
	}
	restored := newApp(a.dataDir, a.saveDir)
	if got := restored.getJob(third.ID); got == nil || got.BridgeKey == "" || !got.BridgeFinishedAt.IsZero() {
		t.Fatal("persisted bridge identity or process-local grace missing")
	}
	a.mu.Lock()
	for i := 0; i < historyLimit+2; i++ {
		a.state.Jobs = append([]*Job{{ID: strconv.Itoa(i), Status: "done"}}, a.state.Jobs...)
	}
	a.trimHistoryLocked()
	a.mu.Unlock()
	for _, id := range []string{first.ID, second.ID, third.ID} {
		if a.getJob(id) == nil {
			t.Fatal("recent terminal result was trimmed")
		}
	}
	a.mu.Lock()
	for _, j := range a.state.Jobs {
		j.BridgeFinishedAt = j.BridgeFinishedAt.Add(-2 * bridgeV1ResultGrace)
	}
	a.trimHistoryLocked()
	a.mu.Unlock()
	if a.getJob(third.ID) != nil {
		t.Fatal("expired results exceeded regular history retention")
	}
}

func TestBridgeV1DuplicateKeyFields(t *testing.T) {
	a := bridgeTestApp(t)
	for _, body := range []string{
		bridgeBody(bridgeVideo, 0, 3, ""),
		bridgeBody("https://www.youtube.com/watch?v=YYYYYYYYYYY", 0, 3, ""),
		bridgeBody(bridgeVideo, 0, 4, ""),
		bridgeBody(bridgeVideo, 1, 3, ""),
	} {
		if got := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body)); got.Duplicate {
			t.Errorf("distinct input was deduplicated: %s", body)
		}
	}
}

func TestBridgeV1CompletedDuplicateRequiresFile(t *testing.T) {
	for _, restored := range []bool{false, true} {
		t.Run(fmt.Sprintf("restored=%t", restored), func(t *testing.T) {
			a := bridgeTestApp(t)
			body := bridgeBody(bridgeVideo, 0, 3, "")
			post := func() bridgeAcceptance {
				return bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body))
			}
			first := post()
			file := filepath.Join(a.saveDir, "result.mp4")
			if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			a.mutateJob(first.ID, func(j *Job) { j.Status, j.File = "done", file })
			if restored {
				a.saveHistory()
				a = newApp(a.dataDir, a.saveDir)
				a.state.Phase = "ready"
				t.Cleanup(a.stopWork)
			}
			if got := post(); !got.Duplicate || got.ID != first.ID {
				t.Fatalf("existing output was not reused: %+v", got)
			}
			if err := os.Rename(file, filepath.Join(a.saveDir, "moved.mp4")); err != nil {
				t.Fatal(err)
			}
			replies := make(chan *httptest.ResponseRecorder, 2)
			for i := 0; i < 2; i++ {
				go func() { replies <- bridgeRequest(a, "POST", bridgeV1JobPath, body) }()
			}
			left, right := bridgeAccept(t, <-replies), bridgeAccept(t, <-replies)
			if left.ID == first.ID || left.ID != right.ID || left.Duplicate == right.Duplicate {
				t.Fatalf("missing output was not replaced by one new job: left=%+v right=%+v", left, right)
			}
		})
	}
}

func TestBridgeV1WorkerCleansWorkspace(t *testing.T) {
	for _, mode := range []string{"download-failure", "render-failure", "fallback-failure", "cancelled", "shutdown", "manual-failure"} {
		t.Run(mode, func(t *testing.T) {
			a := bridgeTestApp(t)
			a.workspaceCloseDelay = time.Hour
			fixtureMode := mode
			if mode == "cancelled" || mode == "shutdown" {
				fixtureMode = "held-pipes"
			}
			dir := segmentFixtureEnv(t, fixtureMode)
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			a.ytDlp = self
			ffprobe := filepath.Join(dir, "ffprobe")
			a.ffmpeg = filepath.Join(dir, "ffmpeg")
			if runtime.GOOS == "windows" {
				ffprobe += ".exe"
				a.ffmpeg += ".exe"
			}
			if err := os.Link(self, ffprobe); err != nil {
				if err := copyFileSimple(self, ffprobe); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(ffprobe, 0700); err != nil {
					t.Fatal(err)
				}
			}
			var id string
			if mode == "manual-failure" {
				a.mu.Lock()
				job := a.newSegmentJobLocked(bridgeVideo, "www.youtube.com", &segmentSpec{Kind: "carousel", End: 3})
				a.addSegmentJobLocked(job)
				a.mu.Unlock()
				id = job.ID
			} else {
				id = bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))).ID
			}
			if mode == "cancelled" || mode == "shutdown" {
				finished := make(chan struct{})
				go func() { a.runReadyJob(id); close(finished) }()
				t.Cleanup(func() {
					if err := os.WriteFile(filepath.Join(dir, "release"), []byte("release"), 0600); err != nil {
						t.Error(err)
					}
					a.stopWork()
					<-finished
					if nonempty(filepath.Join(dir, "child")) {
						awaitSegmentFixtureFile(t, dir, "child-done")
					}
				})
				awaitSegmentFixtureParent(t, dir)
				if mode == "shutdown" {
					a.stopWork()
				} else if w := bridgeLocalPost(a, "/api/cancel-download", fmt.Sprintf(`{"id":%q}`, id)); w.Code != 200 {
					t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
				}
				select {
				case <-finished:
				case <-time.After(2 * time.Second):
					t.Fatal("bridge worker did not finish while its child held the pipes")
				}
			} else {
				a.runReadyJob(id)
			}
			j := a.getJob(id)
			if mode == "manual-failure" {
				if j.Status != "error" || !nonempty(filepath.Join(j.DownloadDir, "input.mp4")) {
					t.Fatalf("manual failure lost its retry input: %+v", j)
				}
				return
			}
			if mode == "fallback-failure" {
				input := string(awaitSegmentFixtureFile(t, dir, "fallback"))
				if nonempty(input) {
					t.Fatal("fallback left its temporary input")
				}
			}
			wantStatus := "error"
			if mode == "cancelled" || mode == "shutdown" {
				wantStatus = "cancelled"
			}
			left, err := os.ReadDir(filepath.Join(a.dataDir, "segment-work"))
			if j.Status != wantStatus || j.DownloadDir != "" || j.File != "" || len(j.Media) != 0 || err != nil || len(left) != 0 {
				t.Fatalf("workspace remained after %s: status=%s dir=%q file=%q folders=%d err=%v", mode, j.Status, j.DownloadDir, j.File, len(left), err)
			}
		})
	}
}

func TestBridgeV1CancelCompletionRace(t *testing.T) {
	for _, tc := range []struct {
		name     string
		bridge   bool
		complete bool
		shutdown bool
		wantFile bool
	}{
		{"bridge cancel first removes output", true, false, false, false},
		{"bridge completion first keeps output", true, true, false, true},
		{"manual cancel first keeps output", false, false, false, true},
		{"manual shutdown first keeps output", false, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := bridgeTestApp(t)
			spec := &segmentSpec{Kind: "carousel", End: 3}
			job := a.newSegmentJobLocked(bridgeVideo, "www.youtube.com", spec)
			if tc.bridge {
				job.BridgeKey = "test-key"
			}
			job.Status, job.Stage = "downloading", "rendering"
			a.addSegmentJobLocked(job)
			rendered := filepath.Join(a.saveDir, "published.mp4")
			if err := os.WriteFile(rendered, []byte("published output"), 0600); err != nil {
				t.Fatal(err)
			}

			result := func() { a.completeSegmentOutput(context.Background(), a.getJob(job.ID), rendered) }
			cancel := func(want int) {
				w := bridgeLocalPost(a, "/api/cancel-download", fmt.Sprintf(`{"id":%q}`, job.ID))
				if w.Code != want {
					t.Fatalf("cancel: got %d, want %d", w.Code, want)
				}
			}
			wantStatus := "cancelled"
			switch {
			case tc.complete:
				result()
				cancel(409)
				wantStatus = "done"
			case tc.shutdown:
				a.stopWork()
				result()
			default:
				cancel(200)
				if tc.bridge {
					a.mutateJob(job.ID, func(j *Job) { j.Status = "error" })
				}
				result()
			}
			got := a.getJob(job.ID)
			if got.Status != wantStatus || nonempty(rendered) != tc.wantFile || (tc.bridge && got.BridgeFinishedAt.IsZero()) {
				t.Fatalf("status=%s want=%s, retained=%t want=%t, finish=%s", got.Status, wantStatus, nonempty(rendered), tc.wantFile, got.BridgeFinishedAt)
			}
			if got.Status == "done" && got.File != rendered {
				t.Fatal("completed job did not record its output")
			}
		})
	}
}

func TestBridgeV1FontRefresh(t *testing.T) {
	a := bridgeTestApp(t)
	fontPresent := func() bool {
		t.Helper()
		w := bridgeRequest(a, "GET", bridgeV1StatusPath, "")
		var status struct {
			Font bool `json:"font"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &status) != nil {
			t.Fatalf("status: %d %s", w.Code, w.Body.String())
		}
		return status.Font
	}
	body := bridgeBody(bridgeVideo, 0, 3, "문구")
	bridgeError(t, bridgeRequest(a, "POST", bridgeV1JobPath, body), 409, "FONT_MISSING")
	fonts := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	if err := os.Mkdir(fonts, 0700); err != nil {
		t.Fatal(err)
	}
	font := filepath.Join(fonts, "ONE Mobile POP.ttf")
	if err := os.WriteFile(font, append([]byte{0, 1, 0, 0}, make([]byte, 1024)...), 0600); err != nil {
		t.Fatal(err)
	}
	if fontPresent() {
		t.Fatal("status rescanned the font directory before cache expiry")
	}
	bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body))
	if !fontPresent() {
		t.Fatal("retry did not discover the newly installed font")
	}
	if err := os.Remove(font); err != nil {
		t.Fatal(err)
	}
	a.bridgeFont.checkedAt = time.Now().Add(-5 * time.Second)
	if fontPresent() {
		t.Fatal("status cache did not refresh")
	}
}

func TestBridgeV1WorkspaceLifetime(t *testing.T) {
	a := bridgeTestApp(t)
	a.workspaceCloseDelay = time.Hour
	server := httptest.NewServer(http.HandlerFunc(a.serveHTTP))
	t.Cleanup(func() { a.stopWork(); server.Close() })
	id := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))).ID

	idleSerial := func() uint64 {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.workspaceIdleTimer == nil {
			t.Fatal("expected an armed idle timer")
		}
		return a.workspaceIdleSerial
	}
	firstSerial := idleSerial()
	if w := bridgeLocalPost(a, "/api/workspace/open", "{}"); w.Code != 200 {
		t.Fatalf("workspace open: %d %s", w.Code, w.Body.String())
	}
	rearmed := idleSerial()
	if rearmed == firstSerial {
		t.Fatal("opening before the first SSE connection did not rearm the idle timer")
	}
	a.closeIdleWorkspace(firstSerial)
	aliveSession(t, a)
	a.closeIdleWorkspace(rearmed)
	aliveSession(t, a)

	pageID := strings.Repeat("a", 32)
	page := connectSession(t, server.URL, pageID)
	page.Close()
	awaitSessionCount(t, a, 0)
	closedSerial := idleSerial()
	reopened := connectSession(t, server.URL, pageID)
	defer reopened.Close()
	a.closeIdleWorkspace(closedSerial)
	aliveSession(t, a)
	reopened.Close()
	awaitSessionCount(t, a, 0)
	if bridgeV1ResultGrace != 90*time.Second {
		t.Fatal("bridge results must remain available for 90 seconds")
	}
	a.mutateJob(id, func(j *Job) {
		j.Status = "done"
	})
	a.mu.Lock()
	a.state.Jobs[0].BridgeFinishedAt = time.Now().Add(-60 * time.Second)
	a.mu.Unlock()
	a.closeIdleWorkspace(idleSerial())
	aliveSession(t, a)
	serial := idleSerial()
	if w := bridgeRequest(a, "GET", bridgeV1StatusPath+"?ids="+id, ""); w.Code != 200 || idleSerial() != serial {
		t.Fatal("status failed or extended the idle timer")
	}

	a.mu.Lock()
	a.state.Jobs[0].BridgeFinishedAt = time.Now().Add(-91 * time.Second)
	a.mu.Unlock()
	a.closeIdleWorkspace(serial)
	select {
	case <-a.workerStop:
	default:
		t.Fatal("app remained open after grace expired")
	}
}

func TestBridgeV1AdmissionShutdownRace(t *testing.T) {
	a := bridgeTestApp(t)
	a.workspaceCloseDelay = time.Hour
	old := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))).ID
	a.mutateJob(old, func(j *Job) { j.Status = "done" })
	a.mu.Lock()
	a.state.Jobs[0].BridgeFinishedAt = time.Now().Add(-bridgeV1ResultGrace - time.Second)
	serial := a.workspaceIdleSerial
	a.mu.Unlock()

	start := make(chan struct{})
	closed := make(chan struct{})
	go func() {
		<-start
		a.closeIdleWorkspace(serial)
		close(closed)
	}()
	close(start)
	w := bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 3, 6, ""))
	<-closed
	if w.Code == http.StatusAccepted {
		queued := bridgeAccept(t, w)
		aliveSession(t, a)
		if queued.Duplicate || a.getJob(queued.ID).Status != "queued" {
			t.Fatal("admission winner did not leave queued work")
		}
	} else {
		bridgeError(t, w, 409, "BLOCKED")
		if a.created != 1 || len(a.queue) != 1 {
			t.Fatal("shutdown winner partially admitted a job")
		}
		select {
		case <-a.workerStop:
		default:
			t.Fatal("shutdown winner did not stop the app")
		}
	}
}

func TestBridgeCarouselLocalRender(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getenv("CLIPCATCH_SEGMENT_MEDIA_TEST") != "1" {
		t.Skip("requires local FFmpeg and a test-only POP font")
	}
	font := os.Getenv("CLIPCATCH_PREVIEW_FONT")
	if !validLocalFont(font) {
		t.Fatal("set CLIPCATCH_PREVIEW_FONT to the installed POP font")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	a := bridgeTestApp(t)
	a.ffmpeg = ffmpeg
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ff := func(args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, ffmpeg, append([]string{"-v", "error"}, args...)...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("ffmpeg: %v (%s)", err, cmd.Stderr)
		}
		return out
	}
	source := filepath.Join(t.TempDir(), "source.mp4")
	ff("-f", "lavfi", "-i", "color=0x228888:size=320x240:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-t", "1.2", "-c:v", "libx264", "-c:a", "aac", source)
	t.Setenv("CLIPCATCH_FIXTURE_SOURCE", source)
	a.ytDlp = filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(a.ytDlp, []byte(`#!/bin/sh
set -e
while [ "$1" != '-P' ]; do shift; done
file="$2/fixture.mp4"
cp "$CLIPCATCH_FIXTURE_SOURCE" "$file"
printf 'CLIP_FILE_JSON|"%s"\n' "$file"
`), 0700); err != nil {
		t.Fatal(err)
	}
	for _, caption := range []string{"", "안녕하세요\n두 번째 줄"} {
		name := "without font or caption"
		if caption != "" {
			name = "POP overlay"
		}
		t.Run(name, func(t *testing.T) {
			if caption != "" {
				t.Setenv("CLIPCATCH_PREVIEW_FONT", font)
			} else if _, ok := installedPopFont(); ok {
				t.Fatal("fixture unexpectedly found a font")
			}
			id := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 2, caption))).ID
			a.runReadyJob(id)
			j := a.getJob(id)
			if want := "ClipCatch_00-00-00_00-00-02_" + id + "_1080x1350.mp4"; j.Status != "done" ||
				filepath.Base(j.File) != want || j.DownloadDir != "" {
				t.Fatalf("unexpected render: %s %s %s", j.Status, filepath.Base(j.File), j.ErrorCode)
			}
			ffprobe := filepath.Join(filepath.Dir(ffmpeg), "ffprobe")
			data, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-show_entries",
				"stream=codec_name,codec_type,width,height,r_frame_rate,profile,bit_rate,sample_rate,channels", "-of", "json", j.File).Output()
			if err != nil {
				t.Fatal(err)
			}
			var meta struct {
				Streams []struct {
					Codec      string `json:"codec_name"`
					Type       string `json:"codec_type"`
					Rate       string `json:"r_frame_rate"`
					SampleRate string `json:"sample_rate"`
					BitRate    string `json:"bit_rate"`
					Profile    string `json:"profile"`
					Width      int    `json:"width"`
					Height     int    `json:"height"`
					Channels   int    `json:"channels"`
				}
			}
			if json.Unmarshal(data, &meta) != nil || len(meta.Streams) != 2 {
				t.Fatalf("unexpected MP4 streams: %s", data)
			}
			v, audio := meta.Streams[0], meta.Streams[1]
			bitRate, _ := strconv.Atoi(audio.BitRate)
			if v.Type != "video" || v.Codec != "h264" || v.Width != 1080 || v.Height != 1350 || v.Rate != "30/1" ||
				audio.Type != "audio" || audio.Codec != "aac" || audio.Profile != "LC" || audio.SampleRate != "48000" ||
				audio.Channels != 2 || bitRate < 110000 || bitRate > 145000 {
				t.Fatalf("unexpected MP4 properties: %s", data)
			}
			pixels := ff("-ss", "0.3", "-i", j.File, "-vf", "crop=1080:300:0:1050,format=rgb24", "-frames:v", "1", "-f", "rawvideo", "-")
			if len(pixels) != 1080*300*3 {
				t.Fatalf("invalid frame size: %d", len(pixels))
			}
			white, outline := 0, 0
			for i := 0; i < len(pixels); i += 3 {
				r, g, b := pixels[i], pixels[i+1], pixels[i+2]
				if r > 215 && g > 215 && b > 215 {
					white++
				}
				if r < 40 && g < 40 && b < 40 {
					outline++
				}
			}
			if caption == "" && (white > 0 || outline > 0) || caption != "" && (white < 500 || outline < 500) {
				t.Fatalf("unexpected overlay pixels: white=%d outline=%d", white, outline)
			}
			t.Logf("%s: 1080x1350 H.264/30 fps, AAC-LC 48 kHz stereo %d bps, white/outline pixels %d/%d", name, bitRate, white, outline)
		})
	}
}

func TestBridgeV1ShutdownDoesNotWaitForStuckCleanup(t *testing.T) {
	a := bridgeTestApp(t)
	body := bridgeBody(bridgeVideo, 0, 3, "")
	id := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body)).ID
	job := a.getJob(id)
	if err := a.prepareSegmentWorkspace(job); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(job.DownloadDir, "held.mp4")
	if err := os.WriteFile(input, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.mutateJob(id, func(j *Job) { j.Status = "downloading" })
	a.mu.Lock()
	a.activeRuns[id] = &jobExecution{ctx: ctx, cancel: cancel, bridgeDone: make(chan struct{})}
	a.mu.Unlock()
	start := time.Now()
	a.stopWork()
	if elapsed := time.Since(start); elapsed > time.Second || ctx.Err() != context.Canceled || !nonempty(input) {
		t.Fatalf("shutdown cleanup deadline failed: elapsed=%s context=%v", elapsed, ctx.Err())
	}
}

func TestBridgeV1CompletionPreservesOverlappingSaveDir(t *testing.T) {
	for _, route := range []string{"direct child", "symlink alias"} {
		t.Run(route, func(t *testing.T) {
			if route == "symlink alias" && runtime.GOOS == "windows" {
				t.Skip("the native Windows reproduction uses a direct child")
			}
			a := bridgeTestApp(t)
			id := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 2, ""))).ID
			job := a.getJob(id)
			if err := a.prepareSegmentWorkspace(job); err != nil {
				t.Fatal(err)
			}
			saved := filepath.Join(job.DownloadDir, "saved")
			if err := os.Mkdir(saved, 0700); err != nil {
				t.Fatal(err)
			}
			configured := saved
			if route == "symlink alias" {
				configured = filepath.Join(t.TempDir(), "configured-save")
				if err := os.Symlink(saved, configured); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("CLIPCATCH_SAVEDIR", configured)
			a.saveDir = runtimeSaveDir(t.TempDir())
			existing := filepath.Join(saved, "existing.mp4")
			if err := os.WriteFile(existing, []byte("previous saved video"), 0600); err != nil {
				t.Fatal(err)
			}
			rendered := filepath.Join(t.TempDir(), "rendered.mp4")
			if err := os.WriteFile(rendered, []byte("rendered video"), 0600); err != nil {
				t.Fatal(err)
			}
			completed, err := publishQuality(context.Background(), rendered, a.saveDir, "completed", ".mp4")
			if err != nil {
				t.Fatal(err)
			}
			a.completeSegmentOutput(context.Background(), job, completed)
			if done := a.getJob(id); done.Status != "done" || done.File != completed {
				t.Fatalf("completion status=%s output=%q", done.Status, done.File)
			}
			cleanupErr := a.cleanupSegmentWorkspace(job)
			for file, expected := range map[string]string{completed: "rendered video", existing: "previous saved video"} {
				got, err := os.ReadFile(file)
				if err != nil || string(got) != expected {
					t.Errorf("%s was not preserved: read=%v cleanup=%v", filepath.Base(file), err, cleanupErr)
				}
			}
		})
	}
}

func TestBridgeV1StableUpdateGate(t *testing.T) {
	a := bridgeTestApp(t)
	body := bridgeBody(bridgeVideo, 0, 3, "")
	admit := func(a *App) *httptest.ResponseRecorder {
		return bridgeRequest(a, "POST", bridgeV1JobPath, body)
	}

	a.requireStartupCheck = true
	a.state.AppUpdate.Status = "checking"
	if a.newWorkBlockedLocked() {
		t.Fatal("the first check alone must not block Bridge requests")
	}
	a.requireStartupCheck = false
	a.latestRelease = discoveryRelease(t, "99.0.0")
	a.state.AppUpdate = UpdateInfo{Status: "available", Latest: "99.0.0"}
	if a.newWorkBlockedLocked() {
		t.Fatal("a release offered during work must not block Bridge requests")
	}
	a.state.AppUpdate.Status = "installing"
	wait := admit(a)
	bridgeError(t, wait, 409, "BLOCKED")
	if !strings.Contains(wait.Body.String(), "잠시 후 다시 시도해 줘.") {
		t.Errorf("active installation should ask the user to wait: %s", wait.Body.String())
	}
	a.state.AppUpdate.Status = "available"

	if w := bridgeLocalPost(a, "/api/defer-app-update", "{}"); w.Code != 200 {
		t.Fatalf("same-process deferral: %d %s", w.Code, w.Body.String())
	}
	accepted := bridgeAccept(t, admit(a))
	checkInstall := func() {
		t.Helper()
		a.mu.Lock()
		pending := a.pendingTasksLocked()
		a.mu.Unlock()
		if pending != 1 {
			t.Fatalf("installation does not see the Bridge job: pending=%d", pending)
		}
		if runtime.GOOS == "windows" {
			for _, request := range []string{"{}", `{"auto_resume":true}`} {
				w := bridgeLocalPost(a, "/api/install-app-update", request)
				if w.Code != 409 || !strings.Contains(w.Body.String(), "진행 중인 작업") {
					t.Fatalf("install with Bridge work: %d %s", w.Code, w.Body.String())
				}
			}
		}
	}
	checkInstall()
	a.mutateJob(accepted.ID, func(j *Job) { j.Status, j.Stage = "downloading", "rendering" })
	checkInstall()

	reopened := newApp(a.dataDir, t.TempDir())
	t.Cleanup(reopened.stopWork)
	reopened.state.Phase = "ready"
	reopened.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return a.latestRelease, nil }
	reopened.checkAppUpdate()
	if !reopened.deferredResumeReadyLocked() {
		t.Fatal("reserved release must resume on a new process")
	}
	bridgeError(t, admit(reopened), 409, "BLOCKED")
}

func TestBridgeV1ReservedUpdateWaitsForResultGrace(t *testing.T) {
	a := bridgeTestApp(t)
	a.workspaceCloseDelay = time.Hour
	id := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))).ID
	// Model a confirmed reservation alongside existing Bridge work to exercise
	// the independent, final guard against installing over its result grace.
	a.updateResumeVersion = "99.0.0"
	a.updateResumeDeadline = time.Now().Add(startupUpdateWait)
	a.latestRelease = discoveryRelease(t, a.updateResumeVersion)
	a.state.AppUpdate = UpdateInfo{Status: "available", Latest: a.updateResumeVersion}
	a.completeSegmentOutput(context.Background(), a.getJob(id), filepath.Join(a.saveDir, "done.mp4"))
	finished := a.getJob(id).BridgeFinishedAt
	if finished.IsZero() {
		t.Fatal("Bridge completion did not record a result timestamp")
	}

	checkState := func(grace bool) {
		t.Helper()
		w := httptest.NewRecorder()
		a.serveHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8765/api/state", nil))
		var state struct {
			ClientState
			BridgeGrace bool `json:"update_bridge_grace"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &state); w.Code != 200 || err != nil {
			t.Fatalf("workspace state: %d %s", w.Code, w.Body.String())
		}
		if state.ActiveTasks != 0 || state.UpdateResume == grace || state.BridgeGrace != grace {
			t.Errorf("grace=%t: active tasks=%d, resume offered=%t, update wait=%t",
				grace, state.ActiveTasks, state.UpdateResume, state.BridgeGrace)
		}
	}
	checkState(true)
	if w := bridgeRequest(a, "GET", bridgeV1StatusPath+"?ids="+id, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "done.mp4") {
		t.Errorf("bridge result unavailable during grace: %d %s", w.Code, w.Body.String())
	}
	if !a.getJob(id).BridgeFinishedAt.Equal(finished) {
		t.Error("status polling extended the result grace")
	}

	checkInstall := func(message string) {
		t.Helper()
		for _, request := range []string{"{}", `{"auto_resume":true}`} {
			w := bridgeLocalPost(a, "/api/install-app-update", request)
			if w.Code != 409 || !strings.Contains(w.Body.String(), message) {
				t.Errorf("install %s: want 409 with %q, got %d %s", request, message, w.Code, w.Body.String())
			}
		}
	}
	if runtime.GOOS == "windows" {
		checkInstall("진행 중인 작업이 종료된 후 다시 시도해 줘.")
	}
	a.mu.Lock()
	a.state.Jobs[0].BridgeFinishedAt = time.Now().Add(-91 * time.Second)
	a.mu.Unlock()
	checkState(false)
	if runtime.GOOS == "windows" {
		// The test binary is not installed. Reaching this check means the regular
		// install request and the saved reservation passed the work/workspace gates.
		checkInstall("설치 폴더의 ClipCatch를 실행해 주세요.")
	}
}
