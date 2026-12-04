package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func bridgeResultTestServer(t *testing.T, a *App, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewUnstartedServer(handler)
	a.server = s.Config
	s.Start()
	s.Client().Timeout = 5 * time.Second
	t.Cleanup(s.Close)
	return s
}

func bridgeResultTestGET(t *testing.T, s *httptest.Server, path, origin, byteRange string) *http.Response {
	t.Helper()
	r, err := http.NewRequest(http.MethodGet, s.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Origin", origin)
	if byteRange != "" {
		r.Header.Set("Range", byteRange)
	}
	resp, err := s.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func bridgeCompletedResult(t *testing.T, a *App, size int64) (id, file string) {
	t.Helper()
	a.workspaceCloseDelay = time.Hour
	id = bridgeAccept(t, bridgeRequest(a, http.MethodPost, bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))).ID
	file = filepath.Join(t.TempDir(), "result.mp4")
	if err := os.WriteFile(file, []byte("MP4 fixture bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(file, size); err != nil {
		t.Fatal(err)
	}
	a.mutateJob(id, func(j *Job) { j.Status, j.File = "done", file })
	return id, file
}

func expireBridgeJobGrace(a *App, id string) {
	a.mutateJob(id, func(j *Job) { j.BridgeFinishedAt = time.Now().Add(-bridgeV1ResultGrace - time.Second) })
}

func checkBridgeResultIdle(a *App) {
	a.mu.Lock()
	serial := a.workspaceIdleSerial
	a.mu.Unlock()
	a.closeIdleWorkspace(serial)
}

func TestBridgeV1ResultTransfersBlockIdleAndInstall(t *testing.T) {
	a := bridgeTestApp(t)
	const size = 16 << 20
	id, file := bridgeCompletedResult(t, a, size)
	wantHash, err := sha256File(file)
	if err != nil {
		t.Fatal(err)
	}
	a.latestRelease = discoveryRelease(t, "99.0.0")
	a.state.AppUpdate = UpdateInfo{Status: "available"}
	a.updateHooks.installTarget = func() (string, error) { return "", errors.New("fixture install target") }
	done := make(chan struct{}, 2)
	s := bridgeResultTestServer(t, a, func(w http.ResponseWriter, r *http.Request) {
		a.serveHTTP(w, r)
		done <- struct{}{}
	})
	path := bridgeV1ResultPath + "?id=" + id
	first := bridgeResultTestGET(t, s, path, "https://owned.siwonai.ai", "")
	second := bridgeResultTestGET(t, s, path, "https://owned.siwonai.ai", "")
	expireBridgeJobGrace(a, id)
	for _, body := range []string{"{}", `{"auto_resume":true}`} {
		w := bridgeLocalPost(a, "/api/install-app-update", body)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "진행 중인 작업이 종료된 후 다시 시도해 줘.") {
			t.Errorf("install while streaming %s: %d %s", body, w.Code, w.Body.String())
		}
	}
	checkBridgeResultIdle(a)
	for _, resp := range []*http.Response{first, second} {
		digest := sha256.New()
		n, err := io.Copy(digest, resp.Body)
		if resp.StatusCode != http.StatusOK || n != size || err != nil || fmt.Sprintf("%x", digest.Sum(nil)) != wantHash {
			t.Errorf("concurrent result: status=%d, bytes=%d, error=%v", resp.StatusCode, n, err)
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("transfer handler did not return")
		}
	}
	aliveSession(t, a)
	w := bridgeLocalPost(a, "/api/install-app-update", "{}")
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "fixture install target") {
		t.Fatalf("finished transfers still block install: %d %s", w.Code, w.Body.String())
	}
	a.mu.Lock()
	a.state.AppUpdate.Status = "installing"
	a.mu.Unlock()
	bridgeError(t, bridgeRequest(a, http.MethodGet, path, ""), http.StatusConflict, "BLOCKED")
}

func TestBridgeV1ResultRefreshesIdle(t *testing.T) {
	a := bridgeTestApp(t)
	id, _ := bridgeCompletedResult(t, a, 32)
	a.mutateJob(id, func(j *Job) { j.BridgeFinishedAt = time.Now().Add(-80 * time.Second) })
	done := make(chan struct{})
	s := bridgeResultTestServer(t, a, func(w http.ResponseWriter, r *http.Request) {
		a.serveHTTP(w, r)
		close(done)
	})
	resp := bridgeResultTestGET(t, s, bridgeV1ResultPath+"?id="+id, "https://owned.siwonai.ai", "")
	if n, err := io.Copy(io.Discard, resp.Body); resp.StatusCode != http.StatusOK || n != 32 || err != nil {
		t.Fatalf("late result: status=%d, bytes=%d, error=%v", resp.StatusCode, n, err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("transfer handler did not return")
	}
	expireBridgeJobGrace(a, id)
	checkBridgeResultIdle(a)
	aliveSession(t, a)
}

type shortBridgeDeadline struct{ http.ResponseWriter }

func (w shortBridgeDeadline) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w shortBridgeDeadline) SetWriteDeadline(deadline time.Time) error {
	if !deadline.IsZero() {
		deadline = time.Now().Add(time.Second)
	}
	return http.NewResponseController(w.ResponseWriter).SetWriteDeadline(deadline)
}

func TestBridgeV1ResultDeadlineReleasesIdle(t *testing.T) {
	a := bridgeTestApp(t)
	const size = 16 << 20
	id, _ := bridgeCompletedResult(t, a, size)
	done := make(chan struct{})
	s := bridgeResultTestServer(t, a, func(w http.ResponseWriter, r *http.Request) {
		a.serveHTTP(shortBridgeDeadline{w}, r)
		close(done)
	})
	resp := bridgeResultTestGET(t, s, bridgeV1ResultPath+"?id="+id, "https://owned.siwonai.ai", "")
	if resp.StatusCode != http.StatusOK || resp.ContentLength != size {
		t.Fatalf("transfer did not start: %d, %d bytes", resp.StatusCode, resp.ContentLength)
	}
	expireBridgeJobGrace(a, id)
	checkBridgeResultIdle(a)
	aliveSession(t, a)
	// Leave the client stalled until the server's write deadline aborts the transfer.
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stalled transfer did not hit its write deadline")
	}
	if n, err := io.Copy(io.Discard, resp.Body); n >= size || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("stalled transfer: bytes=%d, error=%v", n, err)
	}
	select {
	case <-a.workerStop:
	case <-time.After(3 * time.Second):
		t.Fatal("app did not stop after the stalled transfer expired")
	}
}
