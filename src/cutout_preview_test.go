package main
import ("net/http";"net/http/httptest";"testing";"os";"path/filepath";"strings";"bytes";"io";"encoding/json";"image";"image/color";"image/png";"net/url";"os/exec";"encoding/base64";"sync")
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
 if compareRuntimeVersions("2.3.0-test.3","2.0.1-test.26")<=0{t.Fatal("preview upgrade order")}
 if runtimeUpdateAssetName()!=previewAssetName||!validReceiptVersion(appVersion){t.Fatal("wrong preview update identity")}
 check,_:=(&App{}).beginAppUpdateCheck(true,true);if check==nil||!check.trial{t.Fatal("preview updater must use prerelease fetch without stable hint")};check.cancel()
}

func TestCutoutPreviewUpdateChannel(t *testing.T) {
 old,ver:=appChannel,appVersion;defer func(){appChannel,appVersion=old,ver}()
 appChannel,appVersion="preview","2.3.0-test.3"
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

func TestCutoutPreviewNativeRoundTrip(t *testing.T) {
 old:=appChannel;appChannel="preview";defer func(){appChannel=old;cutoutPreview.stop()}()
 owner:="0123456789abcdef0123456789abcdef";token:="abcdefghijklmnopqrstuvwxyzABCDEF"
 const src="data:image/png;base64,fixture"
 im:=image.NewNRGBA(image.Rect(0,0,2,2));im.SetNRGBA(1,1,color.NRGBA{R:200,G:50,B:30,A:255})
 var pngBytes bytes.Buffer;if e:=png.Encode(&pngBytes,im);e!=nil{t.Fatal(e)}
 uploaded,automatic,edited:=false,false,false
 worker:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("X-ClipCatch-Token")!=token{t.Error("worker token not forwarded");w.WriteHeader(403);return}
  switch r.URL.Path{
  case "/api/upload":
   data,_:=io.ReadAll(r.Body);if !bytes.Equal(data,pngBytes.Bytes())||r.URL.Query().Get("name")!="test.png"{t.Error("image bytes or name changed")};uploaded=true
   w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]any{"original":src,"width":2,"height":2})
  case "/api/auto":
   if !uploaded{t.Error("auto called before upload")};automatic=true;w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]any{"result":src,"seconds":0.1})
  case "/api/smart_edit":
   if !automatic{t.Error("edit called before auto")};var d struct{Point []float64;Keep bool};json.NewDecoder(r.Body).Decode(&d);if len(d.Point)!=2||d.Keep{t.Error("edit payload changed")};edited=true;w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]any{"result":src})
  case "/api/png":
   if !edited{t.Error("PNG before edit")};w.Header().Set("Content-Type","image/png");w.Write(pngBytes.Bytes())
  default:w.WriteHeader(404)
  }
 }));defer worker.Close()
 u,_:=url.Parse(worker.URL);u.Path="/";u.RawQuery="token="+token
 cutoutPreview.mu.Lock();cutoutPreview.url=u.String();cutoutPreview.owner=owner;cutoutPreview.mu.Unlock();cutoutPreview.active.Store(true)
 mux:=http.NewServeMux();(&App{}).cutoutPreviewRoutes(mux)
 call:=func(method,path string,body []byte,session string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,"http://127.0.0.1:18768/api/cutout-preview/"+path,bytes.NewReader(body))
  r.Header.Set("Origin","http://127.0.0.1:18768");r.Header.Set("X-ClipCatch-Cutout-Session",session)
  w:=httptest.NewRecorder();mux.ServeHTTP(w,r);return w
 }
 if w:=call("POST","upload?name=test.png",pngBytes.Bytes(),"ffffffffffffffffffffffffffffffff");w.Code!=409{t.Fatalf("other owner %d",w.Code)}
 for _,op:=range []struct{path string;body []byte}{{"upload?name=test.png",pngBytes.Bytes()},{"auto",[]byte("{}")},{"smart_edit",[]byte("{\"point\":[0.5,0.5],\"keep\":false}")}}{
  if w:=call("POST",op.path,op.body,owner);w.Code!=200{t.Fatalf("%s got %d %s",op.path,w.Code,w.Body.String())}
 }
 w:=call("GET","png",nil,owner);if w.Code!=200||w.Header().Get("Content-Type")!="image/png"{t.Fatalf("PNG: %d %s",w.Code,w.Body.String())}
 out,e:=png.Decode(w.Body);if e!=nil||out.Bounds()!=im.Bounds(){t.Fatal("invalid PNG")};_,_,_,a:=out.At(0,0).RGBA();if a!=0{t.Fatal("alpha not preserved")}
 if w:=call("POST","../../other",nil,owner);w.Code==200{t.Fatal("unexpected route")}
 if w:=call("POST","close",[]byte("{}"),owner);w.Code!=200||cutoutPreview.active.Load(){t.Fatal("close failed")}
}
func TestCutoutPreviewRejectsWrongArchive(t *testing.T){
 root:=t.TempDir();p:=filepath.Join(root,".venv","Scripts","python.exe");os.MkdirAll(filepath.Dir(p),0700);os.WriteFile(p,[]byte("fixture"),0600)
 if e:=cutoutArchiveInstall(root,[]byte("wrong archive"));e==nil{t.Fatal("unverified archive accepted")}
 if _,e:=os.Stat(filepath.Join(root,"launch_v5.py"));!os.IsNotExist(e){t.Fatal("unexpected write")}
}

func TestCutoutPreviewBrowser(t *testing.T){
 if os.Getenv("CLIPCATCH_CUTOUT_BROWSER_TEST")!="1"{t.Skip("browser fixture opt-in")}
 old:=appChannel;appChannel="preview";defer func(){appChannel=old;cutoutPreview.stop()}()
 owner:="0123456789abcdef0123456789abcdef";token:="abcdefghijklmnopqrstuvwxyzABCDEF"
 original:=image.NewNRGBA(image.Rect(0,0,32,24));result:=image.NewNRGBA(original.Bounds())
 for y:=0;y<24;y++{for x:=0;x<32;x++{
  original.SetNRGBA(x,y,color.NRGBA{R:210,G:90,B:50,A:255})
  if x>=8&&x<28&&y>=4&&y<20{result.SetNRGBA(x,y,color.NRGBA{R:210,G:90,B:50,A:255})}
 }}
 var origPNG,outPNG bytes.Buffer;png.Encode(&origPNG,original);png.Encode(&outPNG,result)
 dataURL:=func(b []byte)string{return "data:image/png;base64,"+base64.StdEncoding.EncodeToString(b)}
 var mu sync.Mutex;calls:=[]string{}
 worker:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("X-ClipCatch-Token")!=token{w.WriteHeader(403);return}
  mu.Lock();calls=append(calls,r.URL.Path);mu.Unlock()
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path{
  case "/api/upload":
   im,e:=png.Decode(r.Body);if e!=nil||im.Bounds()!=original.Bounds(){t.Error("browser upload mismatch");w.WriteHeader(400);return}
   json.NewEncoder(w).Encode(map[string]any{"original":dataURL(origPNG.Bytes()),"width":32,"height":24})
  case "/api/auto":
   json.NewEncoder(w).Encode(map[string]any{"result":dataURL(outPNG.Bytes()),"label":"자동 배경 제거 완료","seconds":0.1})
  case "/api/smart_edit":
   json.NewEncoder(w).Encode(map[string]any{"result":dataURL(outPNG.Bytes()),"label":"선택한 물체 제거 완료"})
  case "/api/undo":
   json.NewEncoder(w).Encode(map[string]any{"result":dataURL(outPNG.Bytes()),"label":"직전 결과 복원"})
  case "/api/png":
   w.Header().Set("Content-Type","image/png");w.Write(outPNG.Bytes())
  default:w.WriteHeader(404)
  }
 }));defer worker.Close()
 u,_:=url.Parse(worker.URL);u.Path="/";u.RawQuery="token="+token
 cutoutPreview.mu.Lock();cutoutPreview.url=u.String();cutoutPreview.owner=owner;cutoutPreview.mu.Unlock();cutoutPreview.active.Store(true)
 a:=&App{dataDir:t.TempDir()}
 mux:=http.NewServeMux();a.cutoutPreviewRoutes(mux)
 mux.HandleFunc("GET /",func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","text/html; charset=utf-8")
  io.WriteString(w,"<!doctype html><meta charset=utf-8><body style='background:#101820'><section id='cutoutPreviewPanel'></section><script src='/cutout-workspace.js'></script><script>sessionStorage.setItem('clipcatch-cutout-session','"+owner+"');window.createCutoutWorkspace(document.getElementById('cutoutPreviewPanel')).activate()</script>")
 })
 app:=httptest.NewServer(mux);defer app.Close()
 output:=os.Getenv("CLIPCATCH_CUTOUT_BROWSER_EVIDENCE");if output==""{output=t.TempDir()}
 cmd:=exec.Command("python","../tests/cutout-native-browser.py",app.URL,output)
 if b,e:=cmd.CombinedOutput();e!=nil{t.Fatalf("browser failed: %v\n%s",e,b)}else{t.Log(string(b))}
 mu.Lock();defer mu.Unlock();want:="/api/upload,/api/auto,/api/smart_edit,/api/undo,/api/png"
 if strings.Join(calls,",")!=want{t.Fatalf("unexpected calls %v",calls)}
}
