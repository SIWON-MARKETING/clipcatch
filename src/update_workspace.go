package main

// Session-scoped update deferral. Persist only an official target version, not
// links, captions, files, edit settings, or any user content.
import (
    "encoding/json"
    "errors"
    "log"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "time"
)

type appUpdateInstallRequest struct {
    WorkspaceID string `json:"workspace_id,omitempty"`
    ConfirmDrafts bool `json:"confirm_drafts,omitempty"`
    AutoResume bool `json:"auto_resume,omitempty"`
}

func (a *App) updateWorkspaceCountsLocked()(drafts,unreported int) {
    for _,s:=range a.workspaceStreams {
        if s==nil {continue}
        if !s.updateReported {unreported++;continue}
        if s.updateDraft {drafts++}
    }
    return
}

func (a *App) updateWorkspaceHandler(w http.ResponseWriter,r *http.Request) {
    r.Body=http.MaxBytesReader(w,r.Body,2048)
    var in struct { ID string `json:"id"`; Draft bool `json:"draft"` }
    dec:=json.NewDecoder(r.Body);dec.DisallowUnknownFields()
    if dec.Decode(&in)!=nil || !validWorkspaceID(in.ID) {writeError(w,400,"작업창 상태를 확인해 줘.");return}
    a.mu.Lock();defer a.mu.Unlock()
    s:=a.workspaceStreams[in.ID]
    if s==nil {writeError(w,409,"작업창 연결을 다시 확인해 줘.");return}
    s.updateDraft=in.Draft;s.updateReported=true
    writeJSON(w,200,map[string]bool{"ok":true})
}

func (a *App) deferredUpdatePath()string {return filepath.Join(a.dataDir,"deferred-app-update")}
func (a *App) readDeferredAppUpdate() string {
	data, err := os.ReadFile(a.deferredUpdatePath())
	if err != nil || len(data) > 64 {
		return ""
	}
	version := strings.TrimSpace(string(data))
	if !validReceiptVersion(version) {
		return ""
	}
	return version
}

func (a *App) loadDeferredAppUpdate() {
	a.startupReservation = a.readDeferredAppUpdate()
	if receipt := readUpdateReceipt(a.dataDir); receipt != nil && receipt.Status == "rolled_back" &&
		a.startupReservation != "" && compareRuntimeVersions(receipt.Version, a.startupReservation) >= 0 &&
		compareRuntimeVersions(receipt.Version, appVersion) > 0 {
		if err := a.recordAutoUpdateAttempt(receipt.Version); err != nil && !os.IsExist(err) {
			log.Printf("Could not retain rolled-back version %s: %v", receipt.Version, err)
		}
	}
}

const (
	startupUpdateWait      = 90 * time.Second
	startupUpdateEmptyWait = 5 * time.Second
)

func (a *App) expireStartupUpdateLocked() {
	if a.updateResumeVersion == "" || updateInProgress(a.state.AppUpdate.Status) ||
		a.updateCheckHooksLocked().now().Before(a.updateResumeDeadline) {
		return
	}
	// Startup already loaded the on-disk reservation. Leave it for the next launch.
	a.updateResumeVersion = ""
	a.updateDeferred = true
}

func (a *App) deferredResumeReadyLocked() bool {
	a.expireStartupUpdateLocked()
	return a.updateResumeVersion != "" && a.updateResumeVersion == a.latestRelease.Version &&
		a.state.AppUpdate.Status == "available" && a.bridgeResultGraceRemainingLocked() <= 0
}

const failedAutoUpdateNotice = "지난 업데이트 설치가 끝나지 않아 이전 버전으로 계속 씁니다."

func (a *App) autoUpdateAttemptPath(version string) string {
	return filepath.Join(a.dataDir, "auto-update-attempts", version)
}

func (a *App) recordAutoUpdateAttempt(version string) error {
	path := a.autoUpdateAttemptPath(version)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	// Record before download so even a failed or older update helper cannot
	// relaunch this version into another unattended installation.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return file.Close()
}

func (a *App) autoUpdateFailed(version string) bool {
	if version == "" {
		return false
	}
	if _, err := os.Stat(a.autoUpdateAttemptPath(version)); err == nil {
		return true
	}
	// A receipt also covers an installation started by earlier code.
	receipt := readUpdateReceipt(a.dataDir)
	return receipt != nil && receipt.Status == "rolled_back" && receipt.Version == version
}

func (a *App) showAutoUpdateFailureLocked(info *UpdateInfo) {
	a.updateDeferred = false
	a.updateResumeVersion = ""
	info.AutoFailed = true
	if info.Status != "error" || info.Detail == "" {
		info.Detail = failedAutoUpdateNotice
	} else if !strings.HasPrefix(info.Detail, failedAutoUpdateNotice) {
		info.Detail = failedAutoUpdateNotice + "\n" + info.Detail
	}
	info.Status = "error"
}

const updateReservationError = "업데이트 예약을 저장하지 못했어."

func (a *App) canDeferAppUpdateLocked() bool {
	return !isTrialBuild() && !a.stopping && !updateInProgress(a.state.AppUpdate.Status) &&
		a.updateRequiredLocked() && !a.state.AppUpdate.AutoFailed && releaseCacheValid(a.latestRelease)
}

func (a *App) saveDeferredAppUpdateLocked() error {
	if err := os.MkdirAll(a.dataDir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(a.dataDir, "deferred-app-update-*.tmp")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	_, err = file.WriteString(a.latestRelease.Version + "\n")
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if err := os.Rename(name, a.deferredUpdatePath()); err != nil {
		return err
	}
	a.updateDeferred = true
	a.startupReservation = ""
	a.updateResumeVersion = ""
	return nil
}

func (a *App) reserveDiscoveredAppUpdateLocked(startupReservation string) {
	if isTrialBuild() {
		return
	}
	version := a.latestRelease.Version
	if a.updateResumeVersion != version {
		a.updateResumeVersion = ""
	}
	if !a.updateRequiredLocked() {
		a.updateDeferred = false
		if startupReservation != "" {
			if err := os.Remove(a.deferredUpdatePath()); err != nil && !os.IsNotExist(err) {
				log.Printf("Could not remove obsolete update reservation: %v", err)
			}
		}
		return
	}
	if a.autoUpdateFailed(version) {
		a.showAutoUpdateFailureLocked(&a.state.AppUpdate)
		return
	}
	if a.state.AppUpdate.Status != "available" || a.updateResumeVersion != "" {
		return
	}
	drafts, _ := a.updateWorkspaceCountsLocked()
	if !a.updateDeferred && startupReservation != "" && compareRuntimeVersions(startupReservation, appVersion) > 0 &&
		compareRuntimeVersions(version, startupReservation) >= 0 && a.pendingTasksLocked() == 0 &&
		a.bridgeResultGraceRemainingLocked() <= 0 && drafts == 0 {
		hooks := a.updateCheckHooksLocked()
		now := hooks.now()
		a.updateResumeVersion = version
		a.updateResumeDeadline = now.Add(startupUpdateWait)
		if !a.hasWorkspaceLocked(now) {
			a.updateResumeEmptySince = now
		}
		a.updateDeferred = false
		if a.server != nil {
			ticks, stop := hooks.newTicker(time.Second)
			go a.watchStartupUpdate(ticks, stop)
		}
		return
	}
	if saved := a.readDeferredAppUpdate(); saved != "" &&
		(compareRuntimeVersions(version, saved) == 0 || (startupReservation == "" && compareRuntimeVersions(version, saved) < 0)) {
		a.updateDeferred = true
		return
	}
	if err := a.saveDeferredAppUpdateLocked(); err != nil {
		a.updateDeferred = false
		a.state.AppUpdate.Status = "error"
		a.state.AppUpdate.Detail = updateReservationError
	}
}

func (a *App) watchStartupUpdate(ticks <-chan time.Time, stop func()) {
	defer stop()
	for {
		select {
		case <-a.workerStop:
			return
		case <-ticks:
			if a.checkStartupUpdateWithoutWorkspace() {
				return
			}
		}
	}
}

func (a *App) checkStartupUpdateWithoutWorkspace() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.expireStartupUpdateLocked()
	if a.stopping || a.updateResumeVersion == "" || updateInProgress(a.state.AppUpdate.Status) {
		return true
	}
	now := a.updateCheckHooksLocked().now()
	if a.hasWorkspaceLocked(now) {
		a.updateResumeEmptySince = time.Time{}
		return false
	}
	if a.updateResumeEmptySince.IsZero() {
		a.updateResumeEmptySince = now
	}
	if now.Sub(a.updateResumeEmptySince) < startupUpdateEmptyWait || a.state.Phase != "ready" {
		return false
	}
	status, _ := a.startAppUpdateLocked(appUpdateInstallRequest{AutoResume: true})
	return status == http.StatusOK || a.updateResumeVersion == ""
}

func (a *App) deferAppUpdateHandler(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.canDeferAppUpdateLocked() {
		writeError(w, 409, "예약할 수 있는 공식 새 버전을 먼저 확인해 줘.")
		return
	}
	if err := a.saveDeferredAppUpdateLocked(); err != nil {
		writeError(w, 500, updateReservationError)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (a *App) validateUpdateInstallWorkspaceLocked(in appUpdateInstallRequest)error {
    if in.WorkspaceID!="" && !validWorkspaceID(in.WorkspaceID) {
        return errors.New("작업창을 다시 확인해 줘.")
    }
    drafts,unknown:=a.updateWorkspaceCountsLocked()
    if unknown>0 {
        return errors.New("다른 작업창의 상태를 확인하고 다시 시도해 줘.")
    }
    if in.AutoResume {
        if !a.deferredResumeReadyLocked()||drafts>0||in.ConfirmDrafts {
            return errors.New("안전한 다음 실행 업데이트 조건이 아직 충족되지 않았어.")
        }
    }
    if drafts>0 {
        own:=a.workspaceStreams[in.WorkspaceID]
        if drafts!=1||own==nil||!own.updateDraft||!in.ConfirmDrafts {
            return errors.New("편집 중인 다른 작업창 또는 미저장 작업을 먼저 확인해 줘.")
        }
    }
    return nil
}
