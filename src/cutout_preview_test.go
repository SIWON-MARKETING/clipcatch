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
 for _,mode:=range []string{"stable","test"} {
  appChannel=mode; mux:=http.NewServeMux();a.cutoutPreviewRoutes(mux)
  req:=httptest.NewRequest("POST","http://127.0.0.1:18768/api/cutout-preview/start",nil);w:=httptest.NewRecorder();mux.ServeHTTP(w,req)
  want:=404;if mode=="stable"{want=403};if w.Code!=want{t.Fatalf("%s got %d want %d",mode,w.Code,want)}
 }
}
func TestCutoutPreviewMissingRuntime(t *testing.T) { var s cutoutPreviewSession;if _,err:=s.start(t.TempDir());err==nil{t.Fatal("missing runtime must fail")} }
func TestCutoutPreviewRootPersistence(t *testing.T){
 isolateCutoutHome(t)
 root,profile:=t.TempDir(),t.TempDir()
 writeCutoutFixture(t,root)
 if resolveCutoutRoot(profile,root)!=""{t.Fatal("folder outside the allowed engine locations accepted")}
 t.Setenv("CLIPCATCH_CUTOUT_ROOT",root)
 if resolveCutoutRoot(profile,root)!=root{t.Fatal("explicit root rejected")}
 if e:=saveCutoutRoot(profile,root);e!=nil{t.Fatal(e)}
 t.Setenv("CLIPCATCH_CUTOUT_ROOT","")
 if resolveCutoutRoot(profile,"")!=root{t.Fatal("root not reused")}
 if resolveCutoutRoot(profile,root)!=root{t.Fatal("saved root rejected")}
 if resolveCutoutRoot(profile,"relative")!=""{t.Fatal("invalid explicit root accepted")}
}
func TestCutoutPreviewWorkProtection(t *testing.T) {
 old:=appChannel;defer func(){appChannel=old;cutoutPreview.active.Store(false)}()
 appChannel="preview";cutoutPreview.active.Store(true);if (&App{}).pendingTasksLocked()!=1{t.Fatal("editor must prevent update")}
 cutoutPreview.active.Store(false);if (&App{}).pendingTasksLocked()!=0{t.Fatal("closed editor must permit update")}
}

// An engine that was only warmed up must not block another window or keep the program open.
func TestCutoutPreviewSpareEngine(t *testing.T) {
 old:=appChannel;appChannel="preview";defer func(){appChannel=old;cutoutPreview.stop()}()
 first,second:="0123456789abcdef0123456789abcdef","ffffffffffffffffffffffffffffffff";target:="http://127.0.0.1:50000/?token=abcdefghijklmnopqrstuvwxyzABCDEF"
 cutoutPreview.mu.Lock();cutoutPreview.url=target;cutoutPreview.owner=first;cutoutPreview.mu.Unlock();cutoutPreview.active.Store(true);cutoutPreview.spare.Store(true)
 mux:=http.NewServeMux();a:=&App{};a.cutoutPreviewRoutes(mux)
 start:=func(session,body string)int{
  r:=httptest.NewRequest("POST","http://127.0.0.1:18768/api/cutout-preview/start",strings.NewReader(body))
  r.Header.Set("Origin","http://127.0.0.1:18768");r.Header.Set("X-ClipCatch-Cutout-Session",session)
  w:=httptest.NewRecorder();mux.ServeHTTP(w,r);return w.Code
 }
 if a.pendingTasksLocked()!=0{t.Fatal("a warmed-up engine must not count as work")}
 if c:=start(second,"{}");c!=200||cutoutPreview.target(second)!=target{t.Fatalf("spare engine not handed over: %d",c)}
 if a.pendingTasksLocked()!=1{t.Fatal("an engine with a photo must count as work")}
 if c:=start(first,"{}");c!=409||cutoutPreview.target(second)!=target{t.Fatalf("engine in use was taken: %d",c)}
 if c:=start(second,`{"warm":true}`);c!=200||cutoutPreview.spare.Load(){t.Fatalf("own engine: %d",c)}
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
 defer cutoutPreview.stop()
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

// A PC where the engine cannot be installed only gets the tab when it already has one.
func TestCutoutTab(t *testing.T){
 home:=isolateCutoutHome(t);t.Setenv("CLIPCATCH_CUTOUT_FAST","")
 a:=&App{dataDir:t.TempDir()};a.routes()
 page:=func()string{w:=httptest.NewRecorder();a.mux.ServeHTTP(w,httptest.NewRequest("GET","http://127.0.0.1:8765/",nil));if w.Code!=200{t.Fatalf("page %d",w.Code)};return w.Body.String()}
 shown:=func()bool{return strings.Contains(page(),"__CLIPCATCH_CUTOUT__=true")}
 if shown()!=cutoutInstallable()||cutoutReady(a.dataDir){t.Fatal("tab without an engine")}
 engine:=filepath.Join(home,"ClipCatch-Cutout","engine");writeCutoutFixture(t,engine)
 if cutoutReady(a.dataDir){t.Fatal("ready without models and NVIDIA runtime")}
 for _,p:=range []string{filepath.Join(engine,"cache","v2","ben3.onnx"),filepath.Join(home,"ClipCatch-Cutout","gpu",".venv-cuda","Scripts","python.exe")}{
  if e:=os.MkdirAll(filepath.Dir(p),0700);e!=nil{t.Fatal(e)};if e:=os.WriteFile(p,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 }
 if !cutoutReady(a.dataDir)||!shown()||!strings.Contains(page(),"/cutout-workspace.js"){t.Fatal("no tab although the engine is complete")}
 old:=appChannel;appChannel="test";defer func(){appChannel=old}()
 if cutoutTab(a.dataDir){t.Fatal("tab in TEST2")}
}
func TestCutoutFastRuntime(t *testing.T){
 isolateCutoutHome(t)
 for _,v:=range []string{"","relative",t.TempDir()}{t.Setenv("CLIPCATCH_CUTOUT_FAST",v);if _,_,ok:=cutoutFastRuntime();ok{t.Fatalf("incomplete GPU runtime accepted: %q",v)}}
 dir:=t.TempDir();py:=filepath.Join(dir,".venv-cuda","Scripts","python.exe");os.MkdirAll(filepath.Dir(py),0700);os.WriteFile(py,[]byte("fixture"),0600)
 t.Setenv("CLIPCATCH_CUTOUT_FAST",dir)
 got,models,ok:=cutoutFastRuntime();if !ok||got!=py||models!=filepath.Join(dir,"models"){t.Fatalf("GPU runtime not found: %q %q %v",got,models,ok)}
 if !strings.Contains(cutoutFastLauncher,"import launch_v5"){t.Fatal("GPU launcher not embedded")}
 for name,source:=range map[string]string{"install_large_photos":cutoutLargePhotos,"install_faster_steps":cutoutFasterSteps,"install_straight_edges":cutoutStraightEdges,"install_mirror_floor":cutoutMirrorFloor,"install_pale_parts":cutoutPaleParts,"install_second_opinion":cutoutSecondOpinion}{
  if !strings.Contains(source,"def "+name+"():")||!strings.Contains(cutoutFastLauncher,"'"+name+"'")||strings.Count(cutoutFastProgram(),"def "+name+"():")!=1{t.Fatalf("step not embedded: %s",name)}
 }
}
