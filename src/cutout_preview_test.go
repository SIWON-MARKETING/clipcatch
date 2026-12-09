package main
import ("net/http";"net/http/httptest";"testing";"os";"path/filepath";"strings")
func TestCutoutPreviewURL(t *testing.T) {
 token:="abcdefghijklmnopqrstuvwxyzABCDEF"
 if !validCutoutPreviewURL("http://127.0.0.1:34567/?token="+token) { t.Fatal("valid V5 URL rejected") }
 for _,s:=range []string{"https://127.0.0.1:34567/?token="+token,"http://example.org:34567/?token="+token,"http://127.0.0.1:8765/?token="+token,"http://127.0.0.1:18768/?token="+token,"http://127.0.0.1:34567/?token=x","http://127.0.0.1:34567/?token="+token+"&x=1","http://127.0.0.1:34567/?token="+token+"#x","http://127.0.0.1:34567/api/png?token="+token} { if validCutoutPreviewURL(s) { t.Fatalf("accepted invalid URL: %s",s) } }
}
func TestCutoutPreviewRouteIsolation(t *testing.T) {
 old:=appChannel; defer func(){appChannel=old}()
 a:=&App{}
 for _,mode:=range []string{"stable","test",cutoutPreviewChannel} {
  appChannel=mode; mux:=http.NewServeMux();a.cutoutPreviewRoutes(mux)
  req:=httptest.NewRequest("POST","http://127.0.0.1:18768/api/cutout-preview/start",nil);w:=httptest.NewRecorder();mux.ServeHTTP(w,req)
  want:=404;if mode==cutoutPreviewChannel{want=403};if w.Code!=want{t.Fatalf("%s got %d want %d",mode,w.Code,want)}
 }
}
func TestCutoutPreviewMissingRuntime(t *testing.T) { var s cutoutPreviewSession;if _,err:=s.start(t.TempDir());err==nil{t.Fatal("missing runtime must fail")} }
func TestCutoutPreviewIdentity(t *testing.T) {
 old,ver:=appChannel,appVersion;defer func(){appChannel,appVersion=old,ver}()
 appChannel,appVersion=cutoutPreviewChannel,cutoutPreviewVersion
 if runtimePort()!="18768" || runtimeDataName()!="ClipCatch-Preview-V2" || runtimeAppID()!="clipcatch-preview-v2" {t.Fatal("preview identity not isolated")}
 if err:=validateBuildIdentity(currentBuildIdentity());err!=nil{t.Fatal(err)}
 if compareRuntimeVersions("2.3.0-test.2","2.0.1-test.26")<=0{t.Fatal("preview upgrade order")}
 if runtimeUpdateAssetName()!=previewAssetName||!validReceiptVersion(appVersion){t.Fatal("wrong preview update identity")}
 check,_:=(&App{}).beginAppUpdateCheck(true,true);if check==nil||!check.trial{t.Fatal("preview updater must use prerelease fetch without stable hint")};check.cancel()
}

func TestCutoutPreviewUpdateChannel(t *testing.T) {
 old,ver:=appChannel,appVersion;defer func(){appChannel,appVersion=old,ver}()
 appChannel,appVersion="preview","2.3.0-test.2"
 mk:=func(tag,asset string,pre bool) githubRelease{
  r:=githubRelease{TagName:tag,Prerelease:pre}
  base:="https://github.com/"+clipCatchReleaseRepo+"/releases/download/"+tag+"/"
  for _,n:=range []string{asset,"SHA256SUMS"}{
   r.Assets=append(r.Assets,struct{Name string `json:"name"`; BrowserDownloadURL string `json:"browser_download_url"`; Size int64 `json:"size"`; Digest string `json:"digest"`}{Name:n,BrowserDownloadURL:base+n,Size:2*1024*1024})
  };return r
 }
 rel,e:=selectLatestPreview([]githubRelease{mk("v9.0.0","ClipCatch.exe",false),mk("test2-v9.0.0-test.9",trialAssetName,true),mk("preview-v2.0.1-test.26",previewAssetName,true),mk("preview-v2.3.0-test.3",previewAssetName,true)})
 if e!=nil||rel.Version!="2.3.0-test.3"||!releaseCacheValid(rel){t.Fatalf("wrong Preview feed %v %v",rel,e)}
 if !strings.Contains(installedExePath(),filepath.Join("Programs","ClipCatch-Preview-V2",previewAssetName)){t.Fatal("wrong install target")}
 a:=&App{dataDir:t.TempDir()};a.latestRelease=rel;a.state.AppUpdate.Status="available"
 if e:=a.saveDeferredAppUpdateLocked();e!=nil{t.Fatal(e)}
 if a.readDeferredAppUpdate()!=rel.Version{t.Fatal("preview reservation not persisted")}
 for _,mode:=range []string{"stable","test"}{appChannel=mode;if releaseCacheValid(rel){t.Fatalf("preview release accepted by %s",mode)}}
}
func TestCutoutPreviewRootPersistence(t *testing.T){
 root,profile:=t.TempDir(),t.TempDir()
 for _,rel:=range []string{".venv/Scripts/python.exe","launch_v5.py","v5_engine/cutout_v3.py","v5_engine/cutout_v3_support.py","v5_engine/cutout_v4.py","v5_engine/v5_auto.py","v5_engine/v5_policy.py","v5_engine/cutout_v5.html"}{
  p:=filepath.Join(root,filepath.FromSlash(rel));if e:=os.MkdirAll(filepath.Dir(p),0700);e!=nil{t.Fatal(e)};if e:=os.WriteFile(p,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 }
 if resolveCutoutRoot(profile,root)!=root{t.Fatal("explicit root rejected")}
 if e:=saveCutoutRoot(profile,root);e!=nil{t.Fatal(e)}
 if resolveCutoutRoot(profile,"")!=root{t.Fatal("root not reused")}
 if resolveCutoutRoot(profile,"relative")!=""{t.Fatal("invalid explicit root accepted")}
}
func TestCutoutPreviewWorkProtection(t *testing.T) {
 old:=appChannel;defer func(){appChannel=old;cutoutPreview.active.Store(false)}()
 appChannel="preview";cutoutPreview.active.Store(true);if (&App{}).pendingTasksLocked()!=1{t.Fatal("editor must prevent update")}
 cutoutPreview.active.Store(false);if (&App{}).pendingTasksLocked()!=0{t.Fatal("closed editor must permit update")}
}
