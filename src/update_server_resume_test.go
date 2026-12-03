package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type startupUpdateSession struct {
	app          *App
	url          string
	release      verifiedRelease
	elapsed      atomic.Int64
	ticks        chan time.Time
	watchDone    chan struct{}
	checks       atomic.Int32
	checkStarted chan struct{}
	finishCheck  func()
}

func newStartupUpdateSession(t *testing.T, phase string) *startupUpdateSession {
	t.Helper()
	a, server := sessionApp(t)
	f := &startupUpdateSession{
		app: a, url: server.URL, release: discoveryRelease(t, "98.0.0"),
		ticks: make(chan time.Time), watchDone: make(chan struct{}), checkStarted: make(chan struct{}, 2),
	}
	reply := make(chan struct{})
	f.finishCheck = sync.OnceFunc(func() { close(reply) })
	checksum := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.checks.Add(1)
		select {
		case f.checkStarted <- struct{}{}:
		default:
		}
		<-reply
		http.Error(w, "test checksum unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(checksum.Close)
	t.Cleanup(f.finishCheck)
	base := time.Now()
	a.state.Phase = phase
	a.startupReservation = f.release.Version
	if err := os.WriteFile(a.deferredUpdatePath(), []byte(f.release.Version+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.updateHooks.now = func() time.Time { return base.Add(time.Duration(f.elapsed.Load())) }
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return f.release, nil }
	a.updateHooks.newTicker = func(time.Duration) (<-chan time.Time, func()) {
		return f.ticks, func() { close(f.watchDone) }
	}
	a.updateHooks.installTarget = func() (string, error) { return filepath.Join(a.dataDir, "ClipCatch.exe"), nil }
	a.checkAppUpdate()
	a.mu.Lock()
	// Exercise the real install claim and verification failure with a local response.
	a.latestRelease.SumsURL = checksum.URL
	reserved := a.updateResumeVersion == f.release.Version
	a.mu.Unlock()
	if !reserved {
		t.Fatal("startup update not reserved")
	}
	return f
}

func (f *startupUpdateSession) advance(elapsed time.Duration) { f.elapsed.Store(int64(elapsed)) }

func (f *startupUpdateSession) tick(t *testing.T) {
	t.Helper()
	select {
	case f.ticks <- time.Now():
	case <-time.After(2 * time.Second):
		t.Fatal("startup update watcher did not schedule a check")
	}
}

func (f *startupUpdateSession) expectWaiting(t *testing.T) {
	t.Helper()
	if f.app.checkStartupUpdateWithoutWorkspace() || f.checks.Load() != 0 || f.app.autoUpdateFailed(f.release.Version) {
		t.Fatal("the server should still be waiting without an install attempt")
	}
}

func (f *startupUpdateSession) awaitWatchDone(t *testing.T) {
	t.Helper()
	select {
	case <-f.watchDone:
	case <-time.After(2 * time.Second):
		t.Fatal("startup update watcher did not stop")
	}
}

func (f *startupUpdateSession) expectOneFailedInstall(t *testing.T) {
	t.Helper()
	select {
	case <-f.checkStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("installation did not reach checksum verification")
	}
	select {
	case <-f.watchDone:
	case f.ticks <- time.Now():
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not observe the install claim")
	}
	f.awaitWatchDone(t)
	if !f.app.autoUpdateFailed(f.release.Version) {
		t.Fatal("install attempt was not recorded before downloading")
	}
	f.finishCheck()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.app.mu.Lock()
		info := f.app.state.AppUpdate
		blocked := f.app.newWorkBlockedLocked()
		f.app.mu.Unlock()
		if info.Status == "error" {
			if !info.AutoFailed || blocked || f.checks.Load() != 1 || !strings.Contains(info.Detail, failedAutoUpdateNotice) {
				t.Fatalf("failed install did not safely reopen work: checks=%d blocked=%t update=%+v", f.checks.Load(), blocked, info)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("checksum failure did not clear the install gate")
}

func TestStableServerStartupUpdateWaitsFiveSecondsAfterLastTab(t *testing.T) {
	f := newStartupUpdateSession(t, "ready")
	f.advance(2 * time.Second)
	page := connectSession(t, f.url, strings.Repeat("a", 32))
	page.Close()
	awaitSessionCount(t, f.app, 0)
	f.advance(7*time.Second - time.Nanosecond)
	f.expectWaiting(t)
	f.advance(7 * time.Second)
	f.tick(t)
	f.expectOneFailedInstall(t)
}

func TestStableServerStartupUpdateWithoutTabWaitsForToolsAndDoesNotRetry(t *testing.T) {
	f := newStartupUpdateSession(t, "preparing")
	f.advance(8 * time.Second)
	f.expectWaiting(t)
	f.app.mu.Lock()
	f.app.state.Phase = "ready"
	f.app.qualityUploads = 1
	f.app.mu.Unlock()
	f.expectWaiting(t)
	f.app.mu.Lock()
	f.app.qualityUploads = 0
	f.app.state.Jobs = []*Job{{BridgeKey: "fixture", Status: "done", BridgeFinishedAt: time.Now()}}
	f.app.mu.Unlock()
	f.expectWaiting(t)
	f.app.mu.Lock()
	f.app.state.Jobs = nil
	f.app.mu.Unlock()
	f.tick(t)
	f.expectOneFailedInstall(t)

	if w := bridgeLocalPost(f.app, "/api/install-app-update", `{"auto_resume":true}`); w.Code != http.StatusConflict {
		t.Fatalf("failed install was accepted again in the same process: %d %s", w.Code, w.Body.String())
	}
	restarted := reopenReservedUpdate(t, f.app.dataDir)
	restarted.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return f.release, nil }
	restarted.checkAppUpdate()
	if restarted.deferredResumeReadyLocked() || restarted.newWorkBlockedLocked() || !restarted.state.AppUpdate.AutoFailed {
		t.Fatal("persisted attempt must prevent replay and allow work on the next launch")
	}
}

func TestStableServerStartupUpdateDefersWhileWorkspaceHasDraft(t *testing.T) {
	f := newStartupUpdateSession(t, "ready")
	id := strings.Repeat("b", 32)
	page := connectSession(t, f.url, id)
	defer page.Close()
	if w := bridgeLocalPost(f.app, "/api/update-workspace", `{"id":"`+id+`","draft":true}`); w.Code != http.StatusOK {
		t.Fatal("could not report the draft", w.Code)
	}
	f.advance(6 * time.Second)
	f.expectWaiting(t)
	f.advance(90 * time.Second)
	f.tick(t)
	f.awaitWatchDone(t)
	bridgeAccept(t, bridgeRequest(f.app, http.MethodPost, bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, "")))
	if f.checks.Load() != 0 || f.app.autoUpdateFailed(f.release.Version) {
		t.Fatal("the server installed with a live draft")
	}
	readMarker(t, f.app, f.release.Version)
}

func TestStableServerStartupUpdateCompetesWithWorkspaceRequest(t *testing.T) {
	for _, name := range []string{"window connected at the deadline", "request from recently closed window"} {
		t.Run(name, func(t *testing.T) {
			f := newStartupUpdateSession(t, "ready")
			f.advance(5 * time.Second)
			id := strings.Repeat("c", 32)
			connected := name == "window connected at the deadline"
			if connected {
				page := connectSession(t, f.url, id)
				defer page.Close()
				if w := bridgeLocalPost(f.app, "/api/update-workspace", `{"id":"`+id+`","draft":false}`); w.Code != http.StatusOK {
					t.Fatal("could not report the clean workspace", w.Code)
				}
				f.expectWaiting(t)
			}
			response := make(chan int, 1)
			go func() {
				w := bridgeLocalPost(f.app, "/api/install-app-update", `{"workspace_id":"`+id+`","auto_resume":true}`)
				response <- w.Code
			}()
			f.tick(t)
			f.expectOneFailedInstall(t)
			select {
			case status := <-response:
				if status != http.StatusOK && (connected || status != http.StatusConflict) {
					t.Fatalf("unexpected UI install response: %d", status)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("UI install request did not finish")
			}
		})
	}
}
