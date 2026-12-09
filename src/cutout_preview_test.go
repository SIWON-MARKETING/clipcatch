package main
import ("net/http";"net/http/httptest";"testing")
func TestCutoutPreviewURL(t *testing.T) {
 token:="abcdefghijklmnopqrstuvwxyzABCDEF"
 if !validCutoutPreviewURL("http://127.0.0.1:34567/?token="+token) { t.Fatal("valid V5 URL rejected") }
 for _,s:=range []string{"https://127.0.0.1:34567/?token="+token,"http://example.org:34567/?token="+token,"http://127.0.0.1:8765/?token="+token,"http://127.0.0.1:18767/?token="+token,"http://127.0.0.1:34567/?token=x","http://127.0.0.1:34567/?token="+token+"&x=1","http://127.0.0.1:34567/?token="+token+"#x","http://127.0.0.1:34567/api/png?token="+token} { if validCutoutPreviewURL(s) { t.Fatalf("accepted invalid URL: %s",s) } }
}
func TestCutoutPreviewRouteIsolation(t *testing.T) {
 old:=appChannel; defer func(){appChannel=old}()
 a:=&App{}
 for _,mode:=range []string{"stable","test",cutoutPreviewChannel} {
  appChannel=mode; mux:=http.NewServeMux();a.cutoutPreviewRoutes(mux)
  req:=httptest.NewRequest("POST","http://127.0.0.1:18767/api/cutout-preview/start",nil);w:=httptest.NewRecorder();mux.ServeHTTP(w,req)
  want:=404;if mode==cutoutPreviewChannel{want=403};if w.Code!=want{t.Fatalf("%s got %d want %d",mode,w.Code,want)}
 }
}
func TestCutoutPreviewMissingRuntime(t *testing.T) { var s cutoutPreviewSession;if _,err:=s.start(t.TempDir());err==nil{t.Fatal("missing runtime must fail")} }
func TestCutoutPreviewIdentity(t *testing.T) {
 old,ver:=appChannel,appVersion;defer func(){appChannel,appVersion=old,ver}()
 appChannel,appVersion=cutoutPreviewChannel,cutoutPreviewVersion
 if runtimePort()!="18767" || runtimeDataName()!="ClipCatch-CutoutPreview" || runtimeAppID()!="clipcatch-cutout-preview" {t.Fatal("preview identity not isolated")}
 if err:=validateBuildIdentity(currentBuildIdentity());err!=nil{t.Fatal(err)}
 if check,_:=(&App{}).beginAppUpdateCheck(true,true);check!=nil{t.Fatal("preview updater must not run")}
}
