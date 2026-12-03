package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStableUpdateAutomaticallyReservesForNextProcess(t *testing.T) {
	a := discoveryApp(t)
	a.updateHooks.now = time.Now
	release := discoveryRelease(t, "99.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.state.Jobs = []*Job{{ID: "existing", Status: "downloading"}}
	a.checkAppUpdate()

	saved, err := os.ReadFile(a.deferredUpdatePath())
	if err != nil || string(saved) != release.Version+"\n" {
		t.Fatalf("not reserved on discovery: %q, %v", saved, err)
	}
	if !a.updateDeferred || a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() ||
		a.state.AppUpdate.Status != "available" || a.state.Jobs[0].Status != "downloading" {
		t.Fatal("reservation must let the current process continue without starting installation")
	}
	token := browserTestPair(t, a)
	w := browserRequest(a, "/bridge/status", testExtensionOrigin, token, `{"ids":[]}`)
	var browserState struct {
		UpdateRequired bool `json:"update_required"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &browserState) != nil || browserState.UpdateRequired {
		t.Fatal("reserved update must not block the browser extension", w.Code, w.Body.String())
	}

	restarted := newApp(a.dataDir, t.TempDir())
	restarted.state.Phase = "ready"
	restarted.updateHooks.now = time.Now
	restarted.checkAppUpdate()
	if restarted.updateDeferred || !restarted.newWorkBlockedLocked() || !restarted.deferredResumeReadyLocked() ||
		restarted.state.AppUpdate.Status != "available" {
		t.Fatal("cached restart must keep the reservation ready to install")
	}
	id := strings.Repeat("a", 32)
	restarted.workspaceStreams = map[string]*workspaceStream{id: {updateReported: true}}
	request := appUpdateInstallRequest{WorkspaceID: id, AutoResume: true}
	if err := restarted.validateUpdateInstallWorkspaceLocked(request); err != nil {
		t.Fatal("clean workspace should need no confirmation", err)
	}
	restarted.workspaceStreams[id].updateDraft = true
	if restarted.validateUpdateInstallWorkspaceLocked(request) == nil {
		t.Fatal("automatic installation must wait for the draft")
	}
}

func TestStableUpdateReservationWriteFailureKeepsPrompt(t *testing.T) {
	a := discoveryApp(t)
	if err := os.Mkdir(a.deferredUpdatePath(), 0700); err != nil {
		t.Fatal(err)
	}
	release := discoveryRelease(t, "99.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()

	if a.updateDeferred || !a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() ||
		a.state.AppUpdate.Status != "error" || !strings.Contains(a.state.AppUpdate.Detail, "예약을 저장하지 못했어") {
		t.Fatal("reservation write failure must keep the actionable update prompt", a.state.AppUpdate)
	}
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/defer-app-update", strings.NewReader("{}")))
	if w.Code != http.StatusInternalServerError || a.updateDeferred {
		t.Fatal("manual reservation must report the same failure", w.Code)
	}
}

func TestMandatoryUpdateKeepsUpdateGate(t *testing.T) {
	a := discoveryApp(t)
	a.updateHooks.now = time.Now
	a.latestRelease = discoveryRelease(t, "98.0.0")
	a.state.AppUpdate = UpdateInfo{Status: "available"}
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/defer-app-update", strings.NewReader("{}")))
	if w.Code != http.StatusOK || !a.updateDeferred {
		t.Fatal("ordinary reservation setup failed", w.Code)
	}

	input := releaseFixture("99.0.0")
	input.Body = "<!-- clipcatch: mandatory-update -->\r\n필수 업데이트"
	release, err := parseGithubRelease(input)
	if err != nil {
		t.Fatal(err)
	}
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()
	if a.updateDeferred || !a.newWorkBlockedLocked() || a.state.AppUpdate.Status != "available" ||
		a.state.AppUpdate.Notes != "필수 업데이트" {
		t.Fatal("mandatory update must restore the prompt and gate", a.state.AppUpdate)
	}
	w = httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/defer-app-update", strings.NewReader("{}")))
	if w.Code != http.StatusConflict {
		t.Fatal("mandatory release cannot be scheduled", w.Code)
	}
	restarted := newApp(a.dataDir, t.TempDir())
	if !restarted.newWorkBlockedLocked() || restarted.deferredResumeReadyLocked() || restarted.updateDeferred {
		t.Fatal("an older reservation must not silently install a mandatory version")
	}
}
