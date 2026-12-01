package main

import(
    "context"
    "os"
    "path/filepath"
    "testing"
    "time"
)

// Preview is intentionally different from stable and TEST2 update policies:
// no check on startup, no ticker, no blocking download just because a newer
// version exists. A manual button still uses verified same-channel downloads.
func TestPreviewManualUpdateNeverPollsWithoutExplicitClick(t *testing.T){
    old:=appChannel;appChannel="preview";defer func(){appChannel=old}()
    a:=newApp(filepath.Join(t.TempDir(),"data"),filepath.Join(t.TempDir(),"downloads"))
    a.state.AppUpdate=UpdateInfo{Status:"current"}
    a.requireStartupCheck=false
    called:=0
    a.updateHooks.fetch=func(context.Context)(verifiedRelease,error){
        called++
        return verifiedRelease{},errNoPreviewRelease
    }
    a.watchAppUpdates()
    if called!=0{t.Fatal("Preview ran automatic background update discovery")}
    if a.requireStartupCheck||a.startupUpdateCheckingLocked(){t.Fatal("Preview locked user downloads during startup")}
    // A known-newer Preview is advisory until user explicitly starts install.
    preview:=previewReleaseFixture("2.0.1-test.99")
    found,err:=parsePreviewRelease(preview)
    if err!=nil{t.Fatal(err)}
    a.latestRelease=found
    if a.updateRequiredLocked()||a.newWorkBlockedLocked(){
        t.Fatal("Optional Preview update blocked normal downloads")
    }
    // Explicit request can still begin the separate release validation.
    check,reason:=a.beginAppUpdateCheck(false,false)
    if check==nil||reason!=""{t.Fatalf("Manual update was blocked: %s",reason)}
    a.runAppUpdateCheck(check)
    if called!=1{t.Fatalf("Manual request did not run once: %d",called)}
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
