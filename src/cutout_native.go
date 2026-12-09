package main

import (
 "archive/zip"
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "time"
)
const cutoutArchiveSHA="e77abe46d7c4d0c17a7c7e252a0802260df7ed22a9e9069aa0ac7f6aedcbb206"
var cutoutSourceHashes=map[string]string{
 "launch_v5.py":"54ec3228b96d4513e59e0feb9baa6a96d968df235a89a77e920fba44a4a5a2c0",
 "v5_engine/cutout_v3.py":"3989eb67fcfadffa725200ab41a280e27e270e228d07176b4747df8b7aec0177",
 "v5_engine/cutout_v3_support.py":"490893f2e68142fc918b0cafb08d4c8b79bae510c0662418a6ee4001a801ffd1",
 "v5_engine/cutout_v4.py":"ea91a5f6b26d51f61aee42e1b4fcbd159068ef48bb1da2b77deb23081a53be1e",
 "v5_engine/v5_auto.py":"2d64158892bce4c05ec7d826cc23050a25803b435da2301e8680d98732c0986b",
 "v5_engine/v5_policy.py":"73427c0d08f1b1a5efacc4b0ab3507328f8070e5d5412a965a294ed296d0752b",
 "v5_engine/cutout_v5.html":"61e23e8b27c2efd9c51ab53313640fcbfdd6b7b1173a0f7207943c1af37d2d90",
}
var cutoutModelPaths=[]string{"cache/v2/ben3.onnx","cache/birefnet/BiRefNet-matting-epoch_100.onnx","cache/v3/mobile_sam_image_encoder.onnx","cache/v3/sam_mask_decoder_multi.onnx","cache/v2/vitmatte-small-distinctions-646.onnx"}
var cutoutModelNames=[]string{"BEN3","BiRefNet","MobileSAM encoder","MobileSAM decoder","ViTMatte"}
func cutoutFile(p string)bool{st,e:=os.Stat(p);return e==nil&&st.Mode().IsRegular()&&st.Size()>0}
func validCutoutBase(root string)bool{return filepath.IsAbs(root)&&cutoutFile(filepath.Join(root,".venv","Scripts","python.exe"))}
func resolveCutoutBase(dataDir,requested string)string{
 if requested!=""{p:=filepath.Clean(strings.Trim(strings.TrimSpace(requested),"\""));if validCutoutBase(p){return p};return ""}
 var candidates []string
 if b,e:=os.ReadFile(cutoutRootConfig(dataDir));e==nil&&len(b)<32768{candidates=append(candidates,strings.TrimSpace(string(b)))}
 candidates=append(candidates,os.Getenv("CLIPCATCH_CUTOUT_ROOT"))
 if home,e:=os.UserHomeDir();e==nil{
  downloads:=filepath.Join(home,"Downloads")
  d:=filepath.Join(downloads,"ClipCatch_cutout_test");candidates=append(candidates,filepath.Join(d,"ClipCatch_cutout_test"),d)
  if dirs,e:=os.ReadDir(downloads);e==nil{for _,d:=range dirs{if d.IsDir()&&strings.HasPrefix(strings.ToLower(d.Name()),"clipcatch_cutout_test"){p:=filepath.Join(downloads,d.Name());candidates=append(candidates,p,filepath.Join(p,"ClipCatch_cutout_test"))}}}
 }
 for _,p:=range candidates{if validCutoutBase(p){return filepath.Clean(p)}}
 return ""
}
func verifyCutoutSources(root string)error{
 if !validCutoutRoot(root){return errors.New("V5 엔진 파일이 없습니다. 기존 V5 ZIP을 선택해 주세요.")}
 for rel,want:=range cutoutSourceHashes{got,e:=sha256File(filepath.Join(root,filepath.FromSlash(rel)));if e!=nil||got!=want{return fmt.Errorf("V5 엔진 파일 검증 실패: %s. 기존 원본 V5 ZIP을 확인해 주세요.",rel)}}
 return nil
}
func hasCutoutPrimary(root string)bool{return root!=""&&(cutoutFile(filepath.Join(root,filepath.FromSlash(cutoutModelPaths[0])))||cutoutFile(filepath.Join(root,filepath.FromSlash(cutoutModelPaths[1]))))}
func cutoutModelState(root string)([]string,[]string){
 present,missing:=[]string{},[]string{}
 for i,rel:=range cutoutModelPaths{if root!=""&&cutoutFile(filepath.Join(root,filepath.FromSlash(rel))){present=append(present,cutoutModelNames[i])}else{missing=append(missing,cutoutModelNames[i])}}
 return present,missing
}
func cutoutArchiveInstall(root string,raw []byte)error{
 if !validCutoutBase(root){return errors.New("기존 Python 환경(.venv)이 있는 폴더를 선택해 주세요.")}
 h:=sha256.Sum256(raw);if hex.EncodeToString(h[:])!=cutoutArchiveSHA{return errors.New("ClipCatch_cutout_v5_full.zip 원본과 일치하지 않습니다.")}
 zr,e:=zip.NewReader(bytes.NewReader(raw),int64(len(raw)));if e!=nil{return e}
 payloads:=map[string][]byte{}
 for _,f:=range zr.File{
  want,ok:=cutoutSourceHashes[f.Name];if !ok{continue}
  if _,exists:=payloads[f.Name];exists||!f.Mode().IsRegular()||f.UncompressedSize64>512<<10{return errors.New("잘못된 V5 파일")}
  rd,e:=f.Open();if e!=nil{return e};data,e:=io.ReadAll(io.LimitReader(rd,512<<10));rd.Close();if e!=nil{return e}
  sum:=sha256.Sum256(data);if hex.EncodeToString(sum[:])!=want{return errors.New("V5 파일 검증 실패")}
  payloads[f.Name]=data
 }
 if len(payloads)!=len(cutoutSourceHashes){return errors.New("V5 ZIP 파일 누락")}
 for rel:=range payloads{
  dst:=filepath.Join(root,filepath.FromSlash(rel))
  if _,e:=os.Stat(dst);e==nil{h,e:=sha256File(dst);if e!=nil||h!=cutoutSourceHashes[rel]{return fmt.Errorf("기존 파일이 다릅니다: %s. 덮어쓰지 않았습니다.",rel)}}
 }
 for rel,data:=range payloads{
  dst:=filepath.Join(root,filepath.FromSlash(rel));if cutoutFile(dst){continue}
  if e:=os.MkdirAll(filepath.Dir(dst),0700);e!=nil{return e}
  f,e:=os.OpenFile(dst,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{return e};_,we:=f.Write(data);ce:=f.Close();if we!=nil||ce!=nil{return errors.Join(we,ce)}
 }
 return verifyCutoutSources(root)
}
func (s *cutoutPreviewSession)setStage(v string){s.stage.Store(v)}
func (s *cutoutPreviewSession)getStage()string{v,_:=s.stage.Load().(string);return v}
func (s *cutoutPreviewSession)target(owner string)string{s.mu.Lock();defer s.mu.Unlock();if s.owner!=owner{return ""};return s.url}
func (s *cutoutPreviewSession)setOwner(owner string){s.mu.Lock();defer s.mu.Unlock();s.owner=owner}
func cutoutOwner(r *http.Request)string{id:=r.Header.Get("X-ClipCatch-Cutout-Session");if validWorkspaceID(id){return id};return ""}
func cutoutLocalRequest(w http.ResponseWriter,r *http.Request)bool{
 if (r.Method=="POST"&&r.Header.Get("Origin")!="http://"+r.Host)||cutoutOwner(r)==""{writeError(w,403,"잘못된 로컬 배경 제거 요청입니다.");return false};return true
}
var cutoutClient=&http.Client{Timeout:15*time.Minute,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
func (s *cutoutPreviewSession)proxy(w http.ResponseWriter,r *http.Request,op string){
 if !cutoutLocalRequest(w,r){return}
 if !s.opMu.TryLock(){writeError(w,409,"다른 배경 제거 작업이 진행 중입니다.");return};defer s.opMu.Unlock()
 raw:=s.target(cutoutOwner(r));if !validCutoutPreviewURL(raw){writeError(w,409,"배경 제거 엔진을 다시 연결해 주세요.");return}
 u,_:=url.Parse(raw);token:=u.Query().Get("token");u.Path="/api/"+op;u.RawQuery=""
 var body io.Reader
 if r.Method=="POST"{
  limit:=int64(1<<20);if op=="upload"{limit=60<<20}
  data,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,limit));if e!=nil{writeError(w,413,"이미지 또는 요청 크기가 너무 큽니다.");return}
  if op=="upload"{
   if len(data)==0{writeError(w,400,"이미지를 선택해 주세요.");return}
   name:=filepath.Base(strings.ReplaceAll(r.URL.Query().Get("name"),"\\","/"));if len(name)>512||name=="."||name==""{name="image.png"};u.RawQuery=url.Values{"name":[]string{name}}.Encode()
  }
  body=bytes.NewReader(data)
 }
 // Keep the worker claimed until inference completes, even after a browser disconnect.
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Minute);defer cancel()
 req,e:=http.NewRequestWithContext(ctx,r.Method,u.String(),body);if e!=nil{writeError(w,500,"요청 준비 실패");return}
 req.Header.Set("X-ClipCatch-Token",token);if r.Method=="POST"&&op!="upload"{req.Header.Set("Content-Type","application/json")}
 s.busy.Store(true);defer s.busy.Store(false)
 switch op{case "upload":s.setStage("이미지 읽기");case "auto":s.setStage("자동 배경 제거 준비");case "smart_edit":s.setStage("클릭한 물체 인식");case "png":s.setStage("원본 해상도 PNG 생성");default:s.setStage("이미지 보정")}
 resp,e:=cutoutClient.Do(req);if e!=nil{s.stop();writeError(w,502,"V5 엔진 응답이 끊겼습니다. 다시 연결해 주세요. (v5_startup.log 확인)");return};defer resp.Body.Close()
 typ:=resp.Header.Get("Content-Type");if !strings.HasPrefix(typ,"application/json")&&!(op=="png"&&strings.HasPrefix(typ,"image/png")){writeError(w,502,"예상하지 못한 엔진 응답");return}
 limit:=int64(32<<20);if op=="png"{limit=96<<20}
 data,e:=io.ReadAll(io.LimitReader(resp.Body,limit+1));if e!=nil||int64(len(data))>limit{writeError(w,502,"엔진 결과를 읽을 수 없습니다.");return}
 w.Header().Set("Content-Type",typ);w.Header().Set("Cache-Control","no-store");w.WriteHeader(resp.StatusCode);_,_=w.Write(data)
}
func (a *App)cutoutPreviewRoutes(mux *http.ServeMux){
 if !isCutoutPreview(){return}
 mux.HandleFunc("GET /cutout-workspace.js",func(w http.ResponseWriter,r *http.Request){
  b,e:=pages.ReadFile("web/cutout-workspace.js");if e!=nil{http.NotFound(w,r);return};w.Header().Set("Content-Type","text/javascript; charset=utf-8");_,_=w.Write(b)
 })
 mux.HandleFunc("GET /api/cutout-preview/status",func(w http.ResponseWriter,r *http.Request){
  if !cutoutLocalRequest(w,r){return}
  root:=resolveCutoutRoot(a.dataDir,"");base:=root;if base==""{base=resolveCutoutBase(a.dataDir,"")}
  found,missing:=cutoutModelState(base)
  writeJSON(w,200,map[string]any{"configured":root!="","python":base!="","root":base,"models":found,"missing":missing,"primary":hasCutoutPrimary(base),"active":cutoutPreview.active.Load(),"busy":cutoutPreview.busy.Load(),"stage":cutoutPreview.getStage()})
 })
 mux.HandleFunc("POST /api/cutout-preview/install",func(w http.ResponseWriter,r *http.Request){
  if !cutoutLocalRequest(w,r){return}
  if !cutoutPreview.opMu.TryLock(){writeError(w,409,"진행 중인 작업을 마쳐 주세요.");return};defer cutoutPreview.opMu.Unlock()
  if cutoutPreview.active.Load(){writeError(w,409,"편집기를 닫은 후 설치해 주세요.");return}
  root:=resolveCutoutBase(a.dataDir,r.URL.Query().Get("root"));if root==""{writeError(w,404,".venv가 있는 기존 테스트 폴더 경로를 입력해 주세요.");return}
  raw,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,2<<20));if e!=nil{writeError(w,413,"V5 ZIP 크기 오류");return}
  if e=cutoutArchiveInstall(root,raw);e!=nil{writeError(w,400,e.Error());return};if e=saveCutoutRoot(a.dataDir,root);e!=nil{writeError(w,500,"설치 경로 저장 실패");return}
  writeJSON(w,200,map[string]any{"ok":true,"root":root})
 })
 mux.HandleFunc("POST /api/cutout-preview/start",func(w http.ResponseWriter,r *http.Request){
  if !cutoutLocalRequest(w,r){return}
  if !cutoutPreview.opMu.TryLock(){writeError(w,409,"진행 중인 배경 제거 작업이 있습니다.");return};defer cutoutPreview.opMu.Unlock()
  var in struct{Root string `json:"root"`}
  r.Body=http.MaxBytesReader(w,r.Body,32768);if e:=json.NewDecoder(r.Body).Decode(&in);e!=nil{writeError(w,400,"V5 폴더 요청 오류");return}
  owner:=cutoutOwner(r)
  if cutoutPreview.active.Load(){
   if cutoutPreview.target(owner)!=""{writeJSON(w,200,map[string]bool{"ready":true});return}
   writeError(w,409,"다른 작업창에서 배경 제거가 열려 있습니다. 해당 작업창을 닫아 주세요.");return
  }
  root:=resolveCutoutRoot(a.dataDir,in.Root)
  if root==""{
   root=resolveCutoutBase(a.dataDir,in.Root)
   if root!=""{if home,e:=os.UserHomeDir();e==nil{
    for _,z:=range []string{filepath.Join(root,"ClipCatch_cutout_v5_full.zip"),filepath.Join(home,"Downloads","ClipCatch_cutout_v5_full.zip")}{
     if st,e:=os.Stat(z);e==nil&&st.Mode().IsRegular()&&st.Size()<=2<<20{if data,e:=os.ReadFile(z);e==nil&&cutoutArchiveInstall(root,data)==nil{break}}
    }
   }}
   if !validCutoutRoot(root){writeError(w,404,"기존 V5 엔진이 없습니다. 아래에서 V5 ZIP을 선택해 주세요. Python/모델 폴더는 유지합니다.");return}
  }
  a.mu.Lock();if a.newWorkBlockedLocked(){a.mu.Unlock();writeError(w,409,"업데이트 또는 종료 중에는 배경 제거를 시작할 수 없습니다.");return};cutoutPreview.active.Store(true);a.mu.Unlock()
  _,e:=cutoutPreview.start(root);if e!=nil{writeError(w,503,e.Error());return};cutoutPreview.setOwner(owner)
  if e=saveCutoutRoot(a.dataDir,root);e!=nil{cutoutPreview.stop();writeError(w,500,"V5 폴더 설정 저장 실패");return};writeJSON(w,200,map[string]bool{"ready":true})
 })
 mux.HandleFunc("POST /api/cutout-preview/close",func(w http.ResponseWriter,r *http.Request){
  if !cutoutLocalRequest(w,r){return}
  if !cutoutPreview.opMu.TryLock(){writeError(w,409,"처리가 끝난 후 닫아 주세요.");return};defer cutoutPreview.opMu.Unlock()
  if cutoutPreview.active.Load()&&cutoutPreview.target(cutoutOwner(r))==""{writeError(w,409,"다른 작업창의 편집기는 닫을 수 없습니다.");return}
  cutoutPreview.stop();writeJSON(w,200,map[string]bool{"ok":true})
 })
 for _,op:=range []string{"upload","auto","smart_edit","smart_next","choose","undo","brush","refine"}{
  op:=op;mux.HandleFunc("POST /api/cutout-preview/"+op,func(w http.ResponseWriter,r *http.Request){cutoutPreview.proxy(w,r,op)})
 }
 mux.HandleFunc("GET /api/cutout-preview/png",func(w http.ResponseWriter,r *http.Request){cutoutPreview.proxy(w,r,"png")})
}
