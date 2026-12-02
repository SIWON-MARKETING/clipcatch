package main

import (
    "net/http/httptest"
    "os"
    "path/filepath"
    "strings"
    "testing"
)
func TestStableDeferredUpdateIsProcessScoped(t *testing.T){
    old:=appChannel;appChannel="stable";defer func(){appChannel=old}()
    dir:=t.TempDir()
    a:=newApp(dir,t.TempDir())
    a.latestRelease=discoveryRelease(t,"99.0.0")
    a.state.AppUpdate=UpdateInfo{Status:"available",Latest:"99.0.0"}
    if !a.newWorkBlockedLocked(){t.Fatal("verified release must gate new work")}
    w:=httptest.NewRecorder();a.mux.ServeHTTP(w,httptest.NewRequest("POST","/api/defer-app-update",strings.NewReader("{}")))
    if w.Code!=200||!a.updateDeferred||a.newWorkBlockedLocked()||a.deferredResumeReadyLocked(){t.Fatalf("defer failed: %d %s",w.Code,w.Body.String())}
    b:=newApp(dir,t.TempDir())
    b.latestRelease=a.latestRelease;b.state.AppUpdate=a.state.AppUpdate
    if b.updateDeferred||!b.newWorkBlockedLocked()||!b.deferredResumeReadyLocked(){t.Fatal("new process must resume, not remain deferred")}
    b.updateResumeAttempted=true
    if b.deferredResumeReadyLocked(){t.Fatal("automatic retry loop")}
    if err:=os.WriteFile(filepath.Join(dir,"deferred-app-update"),[]byte(appVersion),0600);err!=nil{t.Fatal(err)}
    c:=newApp(dir,t.TempDir())
    if c.updateResumeVersion!=""{t.Fatal("completed reservation should not reapply")}
}
func TestStableUpdateGuardsOtherWorkspaceDrafts(t *testing.T){
    a:=newApp(t.TempDir(),t.TempDir())
    one,two:=strings.Repeat("a",32),strings.Repeat("b",32)
    a.workspaceStreams=map[string]*workspaceStream{one:{updateReported:true,updateDraft:true},two:{updateReported:true}}
    if a.validateUpdateInstallWorkspaceLocked(appUpdateInstallRequest{})==nil{t.Fatal("unconfirmed draft lost")}
    if a.validateUpdateInstallWorkspaceLocked(appUpdateInstallRequest{WorkspaceID:two,ConfirmDrafts:true})==nil{t.Fatal("cannot discard another tab")}
    if err:=a.validateUpdateInstallWorkspaceLocked(appUpdateInstallRequest{WorkspaceID:one,ConfirmDrafts:true});err!=nil{t.Fatal(err)}
    a.workspaceStreams[two].updateDraft=true
    if a.validateUpdateInstallWorkspaceLocked(appUpdateInstallRequest{WorkspaceID:one,ConfirmDrafts:true})==nil{t.Fatal("multiple drafts lost")}
    a.workspaceStreams[two].updateReported=false
    if a.validateUpdateInstallWorkspaceLocked(appUpdateInstallRequest{WorkspaceID:one,ConfirmDrafts:true})==nil{t.Fatal("unreported workspace must block installation")}
}
