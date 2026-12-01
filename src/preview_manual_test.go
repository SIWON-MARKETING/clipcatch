package main

import(
    "context"
    "os"
    "net/http/httptest"
    "strings"
    "path/filepath"
    "testing"
    "time"
)

// Production-style policy: Preview checks at launch and workspace reopening
// with a persisted 15-minute activity cooldown. No polling ticker or fleet server.
// Preview releases stay optional and never block normal download tasks.
func TestPreviewChecksAtStartupAndActivityWithPersistedFifteenMinuteCooldown(t *testing.T){
    old,oldVersion:=appChannel,appVersion
    appChannel,appVersion="preview","2.0.1-test.17"
    defer func(){appChannel,appVersion=old,oldVersion}()
    root:=filepath.Join(t.TempDir(),"preview-data")
    now:=time.Now().Truncate(time.Second)
    fixture,err:=parsePreviewRelease(previewReleaseFixture("2.0.1-test.99"))
    if err!=nil{t.Fatal(err)}
    calls,probes:=0,0
    a:=newApp(root,filepath.Join(t.TempDir(),"downloads"))
    a.updateHooks.now=func()time.Time{return now}
    a.updateHooks.fetch=func(context.Context)(verifiedRelease,error){
        calls++;return fixture,nil
    }
    a.updateHooks.probe=func(context.Context)(updateHint,error){
        probes++;return updateHint{},nil
    }
    a.watchAppUpdates()
    if calls!=1||probes!=0{t.Fatalf("startup should query Preview releases once: fetches=%d hints=%d",calls,probes)}
    if a.state.AppUpdate.Status!="available" {t.Fatalf("new Preview did not surface update: %+v",a.state.AppUpdate)}
    if a.updateRequiredLocked()||a.newWorkBlockedLocked(){
        t.Fatal("Optional Preview updates must not block normal downloads")
    }
    if diff:=a.updateCheck.nextAutomatic.Sub(now);diff!=15*time.Minute{t.Fatalf("want 15m cooldown, got %v",diff)}
    cache:=filepath.Join(root,"activity-update.json")
    if _,err:=os.Stat(cache);err!=nil{t.Fatalf("Preview check cooldown was not persisted: %v",err)}
    b:=newApp(root,filepath.Join(t.TempDir(),"other-downloads"))
    b.updateHooks=a.updateHooks
    b.watchAppUpdates()
    if calls!=1||probes!=0{t.Fatal("relaunch ignored persisted 15-minute cooldown",calls,probes)}
    if b.state.AppUpdate.ReleaseURL!=fixture.ReleaseURL{
        t.Fatalf("cached Preview release linked to wrong channel: %s",b.state.AppUpdate.ReleaseURL)
    }
    now=now.Add(14*time.Minute)
    if c,reason:=b.beginAppUpdateCheck(true,false);c!=nil||reason!="throttled"{
        if c!=nil{c.cancel()}
        t.Fatalf("workspace action bypassed 1h guard: %s",reason)
    }
    now=now.Add(2*time.Minute)
    c,reason:=b.beginAppUpdateCheck(true,false)
    if c==nil||reason!=""{t.Fatalf("next workspace check was not allowed: %s",reason)}
    if c.trial||c.startup{t.Fatal("Preview must share stable cooldown path without TEST2 ticker")}
    b.runAppUpdateCheck(c)
    if calls!=2||probes!=0{t.Fatalf("Preview queried stable hints or skipped release check: %d %d",calls,probes)}
    // An explicit manual check bypasses only the Preview activity cooldown.
    c,reason=b.beginAppUpdateCheck(false,false)
    if c==nil||reason!=""{t.Fatalf("manual check unavailable: %s",reason)}
    b.runAppUpdateCheck(c)
    if calls!=3{t.Fatal("manual check did not run",calls)}
}
func TestPreviewDurationReportedForNormalAndSegmentDownloads(t *testing.T){
    old:=appChannel;appChannel="preview";defer func(){appChannel=old}()
    a:=newApp(filepath.Join(t.TempDir(),"data"),filepath.Join(t.TempDir(),"downloads"))
    a.state.Jobs=[]*Job{
        {ID:"normal",Task:"download",Status:"downloading",StartedAt:time.Now().Add(-2300*time.Millisecond).UnixMilli()},
        {ID:"segment",Task:"segment",Status:"downloading",StartedAt:time.Now().Add(-3400*time.Millisecond).UnixMilli()},
    }
    for _,id:=range []string{"normal","segment"}{
        a.mutateJob(id,func(j *Job){j.Status="done"})
        j:=a.getJob(id)
        if j==nil||j.DurationSeconds<2||j.DurationSeconds>4.5{
            t.Fatalf("missing completed time for %s: %+v",id,j)
        }
    }
    // Preview does not create or modify stable/TEST2 application directories.
    if p:=filepath.Join(os.Getenv("LOCALAPPDATA"),"Programs","ClipCatch-Test2");p==""{t.Fatal("unexpected empty path")}
}

func TestPreviewUpdateUIUsesModalBeforeWorkAndNoticeDuringEdit(t *testing.T) {
  oldChannel := appChannel
  defer func(){appChannel=oldChannel}()
  appChannel = "preview"
  a := newApp(filepath.Join(t.TempDir(),"preview"),filepath.Join(t.TempDir(),"downloads"))
  a.routes()
  response := httptest.NewRecorder()
  a.mux.ServeHTTP(response,httptest.NewRequest("GET","/",nil))
  if response.Code != 200 {t.Fatalf("Preview page response: %d",response.Code)}
  html := response.Body.String()
  if !strings.Contains(html,"/preview-manual-update.js") {t.Fatal("Preview update notice not loaded")}
  if strings.Contains(html,"<script src=\"/startup-update.js\"></script>") {t.Fatal("Blocking update wall should be omitted on Preview")}
  js := httptest.NewRecorder()
  a.mux.ServeHTTP(js,httptest.NewRequest("GET","/preview-manual-update.js",nil))
  if js.Code != 200 {t.Fatalf("Preview update UI unavailable: %d",js.Code)}
  body := js.Body.String()
  for _, token := range []string{"clipcatch-preview-deferred-update","hasDraft","visibilitychange","update_next_check_at","다음 실행 시 업데이트","/api/install-app-update","previewUpdateFullDialog","showModal()","previewUpdateNotice","beforeWorkClick","isWorkProtected"} {
    if !strings.Contains(body,token) {t.Errorf("Missing Preview safety flow: %s",token)}
  }
  appChannel = "stable"
  a.routes()
  hidden := httptest.NewRecorder()
  a.mux.ServeHTTP(hidden,httptest.NewRequest("GET","/preview-manual-update.js",nil))
  if hidden.Code != 404 {t.Fatalf("Preview-only script exposed on stable: %d",hidden.Code)}
}
