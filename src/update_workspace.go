package main

// Session-scoped update deferral. Persist only an official target version, not
// links, captions, files, edit settings, or any user content.
import (
    "encoding/json"
    "errors"
    "net/http"
    "os"
    "path/filepath"
    "strings"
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
func (a *App) loadDeferredAppUpdate() {
    data,err:=os.ReadFile(a.deferredUpdatePath())
    if err!=nil||len(data)>64{return}
    version:=strings.TrimSpace(string(data))
    if _,err=parseSemver(version);err!=nil{return}
    if compareSemver(version,appVersion)<=0 {
        // Do not retry the already-current version. Keep the marker until
        // a verified receipt proves that the installed candidate booted.
        receipt:=readUpdateReceipt(a.dataDir)
        if receipt!=nil&&receipt.Status=="verified"&&compareSemver(receipt.Version,version)>=0 {_=os.Remove(a.deferredUpdatePath())}
        return
    }
    a.updateResumeVersion=version
}
func (a *App) deferredResumeReadyLocked()bool {
    return !isTrialBuild() && !a.updateDeferred && !a.updateResumeAttempted &&
        a.updateResumeVersion!="" && a.updateRequiredLocked() && !a.latestRelease.Mandatory &&
        releaseCacheValid(a.latestRelease) && compareSemver(a.latestRelease.Version,a.updateResumeVersion)>=0 &&
        a.bridgeResultGraceRemainingLocked() <= 0
}

const updateReservationError = "업데이트 예약을 저장하지 못했어."

func (a *App) canDeferAppUpdateLocked() bool {
	return !isTrialBuild() && !a.stopping && !updateInProgress(a.state.AppUpdate.Status) &&
		a.updateRequiredLocked() && !a.latestRelease.Mandatory && releaseCacheValid(a.latestRelease)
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
	a.updateResumeVersion = ""
	return nil
}

func (a *App) reserveDiscoveredAppUpdateLocked() {
	if appChannel != "stable" || a.updateDeferred || a.state.AppUpdate.Status != "available" || !a.canDeferAppUpdateLocked() {
		return
	}
	// A saved reservation belongs to the installer on this launch.
	if a.updateResumeVersion != "" && compareSemver(a.latestRelease.Version, a.updateResumeVersion) >= 0 {
		return
	}
	if err := a.saveDeferredAppUpdateLocked(); err != nil {
		a.state.AppUpdate.Status = "error"
		a.state.AppUpdate.Detail = updateReservationError
	}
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
