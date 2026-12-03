package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	if w := bridgeLocalPost(a, "/api/dismiss-update-notice", "{}"); w.Code != http.StatusOK || !a.state.UpdateNoticeDismissed {
		t.Fatal("the reservation notice must be dismissible for the process", w.Code)
	}

	restarted := newApp(a.dataDir, t.TempDir())
	restarted.state.Phase = "ready"
	restarted.updateHooks.now = time.Now
	fetches := 0
	restarted.updateHooks.fetch = func(context.Context) (verifiedRelease, error) {
		fetches++
		return release, nil
	}
	if restarted.deferredResumeReadyLocked() || restarted.newWorkBlockedLocked() {
		t.Fatal("the cache must not authorize installation before the first check")
	}
	restarted.checkAppUpdate()
	if fetches != 1 {
		t.Fatal("the startup reservation must be revalidated even with a fresh cache")
	}
	if restarted.updateDeferred || !restarted.newWorkBlockedLocked() || !restarted.deferredResumeReadyLocked() ||
		restarted.state.AppUpdate.Status != "available" || restarted.state.UpdateNoticeDismissed {
		t.Fatal("verified startup must keep the reservation ready to install")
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

	if a.updateDeferred || a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() ||
		a.state.AppUpdate.Status != "error" || !strings.Contains(a.state.AppUpdate.Detail, "예약을 저장하지 못했어") {
		t.Fatal("reservation write failure must keep the actionable update prompt", a.state.AppUpdate)
	}
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/defer-app-update", strings.NewReader("{}")))
	if w.Code != http.StatusInternalServerError || a.updateDeferred {
		t.Fatal("manual reservation must report the same failure", w.Code)
	}
}

func openReservedUpdate(t *testing.T, version string) *App {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "deferred-app-update"), []byte(version+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return reopenReservedUpdate(t, dir)
}

func reopenReservedUpdate(t *testing.T, dir string) *App {
	t.Helper()
	a := newApp(dir, t.TempDir())
	a.state.Phase = "ready"
	a.requireStartupCheck = a.state.AppUpdate.Status == "checking"
	a.updateHooks.now = time.Now
	return a
}

func TestStableReleaseNotesDoNotChangeReservation(t *testing.T) {
	a := discoveryApp(t)
	input := releaseFixture("99.0.0")
	input.Body = "<!-- clipcatch: mandatory-update -->\r\nrelease notes"
	release, err := parseGithubRelease(input)
	if err != nil {
		t.Fatal(err)
	}
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()
	if !a.updateDeferred || a.newWorkBlockedLocked() || !strings.Contains(a.state.AppUpdate.Notes, "mandatory-update") {
		t.Fatal("release notes must not create a different update policy", a.state.AppUpdate)
	}
}

func TestStableStartupOnlyResumesAfterFirstSuccessfulCheck(t *testing.T) {
	for _, tc := range []struct {
		name           string
		startupVersion string
		startupError   error
		markerAfter    string
	}{
		{"offline", "", errors.New("test offline"), "98.0.0"},
		{"withdrawn", appVersion, nil, ""},
		{"superseded by lower version", "97.0.0", nil, "97.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := openReservedUpdate(t, "98.0.0")
			a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) {
				if tc.startupError != nil {
					return verifiedRelease{}, tc.startupError
				}
				return discoveryRelease(t, tc.startupVersion), nil
			}
			a.checkAppUpdate()
			if a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() {
				t.Fatal("the first check did not confirm an applicable reservation", a.state.AppUpdate)
			}
			readMarker(t, a, tc.markerAfter)
			next := discoveryRelease(t, "99.0.0")
			a.updateHooks.probe = func(context.Context) (updateHint, error) { return discoveryHint(t, next.Version), nil }
			a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return next, nil }
			advanceDiscovery(a)
			runDiscovery(t, a)
			if a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() || !a.updateDeferred {
				t.Fatal("a later release must not enable automatic installation this run", a.state.AppUpdate)
			}
			readMarker(t, a, next.Version)
		})
	}
}

func TestStableStartupKeepsWorkAlreadyAccepted(t *testing.T) {
	a := openReservedUpdate(t, "98.0.0")
	a.state.Jobs = []*Job{{ID: "existing", Status: "downloading"}}
	release := discoveryRelease(t, "98.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()

	if a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() || !a.updateDeferred {
		t.Fatal("the check finished after work started; the install must wait for another launch")
	}
}

func TestStableRunningReservationAdvancesWithoutInstalling(t *testing.T) {
	a := discoveryApp(t)
	rel := discoveryRelease(t, "98.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return rel, nil }
	a.checkAppUpdate()
	readMarker(t, a, rel.Version)

	rel = discoveryRelease(t, "99.0.0")
	check, reason := a.beginAppUpdateCheck(false, false)
	if check == nil {
		t.Fatal(reason)
	}
	a.runAppUpdateCheck(check)
	readMarker(t, a, rel.Version)
	if a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() {
		t.Fatal("a higher version must be reserved for a new launch")
	}
}

func TestStableRolledBackReservationRequiresManualRetry(t *testing.T) {
	a := openReservedUpdate(t, "98.0.0")
	if err := writeUpdateReceipt(a.dataDir, "rolled_back", "98.0.0", "candidate failed health check"); err != nil {
		t.Fatal(err)
	}
	a = reopenReservedUpdate(t, a.dataDir)
	release := discoveryRelease(t, "98.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()
	if a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() || a.updateDeferred ||
		!strings.Contains(a.state.AppUpdate.Detail, "지난 업데이트 설치가 끝나지 않아 이전 버전으로 계속 씁니다.") {
		t.Fatal("the rolled back version must require a manual retry", a.state.AppUpdate)
	}
	if err := a.validateUpdateInstallWorkspaceLocked(appUpdateInstallRequest{}); err != nil {
		t.Fatal("manual retry must still be possible", err)
	}
}

func TestStableAutoAttemptSuppressesInstallAfterFailureOrHelperExit(t *testing.T) {
	a := openReservedUpdate(t, "98.0.0")
	release := discoveryRelease(t, "98.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()
	if !a.deferredResumeReadyLocked() {
		t.Fatal("startup reservation should be ready")
	}
	if err := a.recordAutoUpdateAttempt(release.Version); err != nil {
		t.Fatal(err)
	}
	a.claimAppUpdateInstallLocked(release)
	a.setUpdate(UpdateInfo{Status: "error", Detail: "checksum mismatch"})
	if a.newWorkBlockedLocked() || a.deferredResumeReadyLocked() || !a.state.AppUpdate.AutoFailed ||
		!strings.Contains(a.state.AppUpdate.Detail, "checksum mismatch") {
		t.Fatal("a failed download must reopen work and retain the cause", a.state.AppUpdate)
	}

	b := reopenReservedUpdate(t, a.dataDir)
	b.updateHooks.fetch = a.updateHooks.fetch
	b.checkAppUpdate()
	if b.newWorkBlockedLocked() || b.deferredResumeReadyLocked() || !b.state.AppUpdate.AutoFailed {
		t.Fatal("a helper exit without a receipt must not allow the same version to auto-install")
	}
	release = discoveryRelease(t, "99.0.0")
	check, reason := b.beginAppUpdateCheck(false, false)
	if check == nil {
		t.Fatal(reason)
	}
	b.runAppUpdateCheck(check)
	if !b.updateDeferred || b.newWorkBlockedLocked() || b.deferredResumeReadyLocked() || b.state.AppUpdate.AutoFailed {
		t.Fatal("a newer release should be reserved for the next launch")
	}
	readMarker(t, b, release.Version)
}

func TestStableStartupTriesNewerReleaseOnceAfterRollback(t *testing.T) {
	a := openReservedUpdate(t, "98.0.0")
	if err := writeUpdateReceipt(a.dataDir, "rolled_back", "98.0.0", "candidate failed health check"); err != nil {
		t.Fatal(err)
	}
	a = reopenReservedUpdate(t, a.dataDir)
	release := discoveryRelease(t, "99.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()
	request := appUpdateInstallRequest{AutoResume: true}
	if !a.autoUpdateFailed("98.0.0") || a.updateResumeVersion != release.Version {
		t.Fatal("the first check must select the higher version despite the older rollback")
	}
	if err := a.validateUpdateInstallWorkspaceLocked(request); err != nil {
		t.Fatal(err)
	}
	if err := a.recordAutoUpdateAttempt(release.Version); err != nil {
		t.Fatal(err)
	}
	a.claimAppUpdateInstallLocked(release)
	a.setUpdate(UpdateInfo{Status: "error", Detail: "checksum mismatch"})
	if !a.autoUpdateFailed(release.Version) || !a.state.AppUpdate.AutoFailed ||
		a.newWorkBlockedLocked() || a.validateUpdateInstallWorkspaceLocked(request) == nil {
		t.Fatal("the higher version failed; this run must reopen work and require manual retry")
	}

	next := reopenReservedUpdate(t, a.dataDir)
	next.updateHooks.fetch = a.updateHooks.fetch
	next.checkAppUpdate()
	if next.newWorkBlockedLocked() || !next.state.AppUpdate.AutoFailed ||
		next.validateUpdateInstallWorkspaceLocked(request) == nil {
		t.Fatal("a restart must not retry the failed higher version")
	}
}

func TestStableStartupUpdateStopsWaitingAfter90Seconds(t *testing.T) {
	for _, firstRequest := range []string{"workspace state", "bridge job", "automatic install"} {
		t.Run(firstRequest, func(t *testing.T) {
			a := openReservedUpdate(t, "98.0.0")
			now := time.Now()
			a.updateHooks.now = func() time.Time { return now }
			release := discoveryRelease(t, "98.0.0")
			a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) {
				now = now.Add(5 * time.Second)
				return release, nil
			}
			a.checkAppUpdate()
			id := strings.Repeat("b", 32)
			workspace := &workspaceStream{}
			a.workspaceStreams = map[string]*workspaceStream{id: workspace}
			install := appUpdateInstallRequest{AutoResume: true, WorkspaceID: id}
			job := func() *httptest.ResponseRecorder {
				return bridgeRequest(a, http.MethodPost, bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))
			}
			checkDeferredState := func() {
				t.Helper()
				w := httptest.NewRecorder()
				a.mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/state", nil))
				var state ClientState
				if err := json.Unmarshal(w.Body.Bytes(), &state); w.Code != http.StatusOK || err != nil ||
					!state.UpdateDeferred || state.UpdateStartupInstall || state.UpdateResume || state.AppUpdate.Status != "available" {
					t.Fatalf("reserved notice must replace the startup dialog: %d %s", w.Code, w.Body.String())
				}
			}

			now = now.Add(90*time.Second - time.Nanosecond)
			bridgeError(t, job(), http.StatusConflict, "BLOCKED")
			if a.validateUpdateInstallWorkspaceLocked(install) == nil {
				t.Fatal("an unreported workspace must block automatic installation")
			}
			now = now.Add(time.Nanosecond)
			if firstRequest == "workspace state" {
				checkDeferredState()
			}
			if firstRequest == "automatic install" {
				workspace.updateReported = true
				if a.validateUpdateInstallWorkspaceLocked(install) == nil {
					t.Fatal("the deadline must reject a late automatic install even before a status poll")
				}
			}
			bridgeAccept(t, job())
			checkDeferredState()
			workspace.updateReported = true
			if a.validateUpdateInstallWorkspaceLocked(install) == nil || a.autoUpdateFailed(release.Version) {
				t.Fatal("an expired wait must not start or count as an installation attempt")
			}
			readMarker(t, a, release.Version)
		})
	}
}

func TestBridgeV1StartupUpdateStatusAndJob(t *testing.T) {
	a := openReservedUpdate(t, "98.0.0")
	now := time.Now()
	a.updateHooks.now = func() time.Time { return now }
	release := discoveryRelease(t, "98.0.0")
	a.updateHooks.fetch = func(context.Context) (verifiedRelease, error) { return release, nil }
	a.checkAppUpdate()
	for _, state := range []string{"available", "downloading", "installing"} {
		if state == "downloading" {
			a.claimAppUpdateInstallLocked(release)
			now = now.Add(91 * time.Second)
		}
		a.state.AppUpdate.Status = state
		rejected := bridgeRequest(a, http.MethodPost, bridgeV1JobPath, bridgeBody(bridgeVideo, 0, 3, ""))
		bridgeError(t, rejected, http.StatusConflict, "BLOCKED")
		if !strings.Contains(rejected.Body.String(), "ClipCatch가 업데이트를 설치하는 중입니다. 1~2분 뒤 다시 눌러 주세요.") {
			t.Fatal(state, rejected.Body.String())
		}
		status := bridgeRequest(a, http.MethodGet, bridgeV1StatusPath, "")
		if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"ready":true`) {
			t.Fatal(state, status.Code, status.Body.String())
		}
	}
}

func readMarker(t *testing.T, a *App, version string) {
	t.Helper()
	marker, err := os.ReadFile(a.deferredUpdatePath())
	if version == "" {
		if !os.IsNotExist(err) {
			t.Fatalf("expected no stale marker: %q, %v", marker, err)
		}
	} else if err != nil || strings.TrimSpace(string(marker)) != version {
		t.Fatalf("expected reservation %s: %q, %v", version, marker, err)
	}
}
