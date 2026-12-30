package main

import (
 "bufio"
 _ "embed"
 "errors"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
 "sync"
 "sync/atomic"
 "time"
)
// cutoutHome is the fixed place of the engine on a PC that has it: engine\ (V5) and gpu\ (NVIDIA runtime).
func cutoutHome() string {home,e:=os.UserHomeDir();if e!=nil{return ""};return filepath.Join(home,"ClipCatch-Cutout")}
// cutoutReady tells whether this PC has an engine: one that ClipCatch installed, or a folder set up by hand.
func cutoutReady(dataDir string) bool {
 if _,_,_,ok:=cutoutInstalled();!ok {if _,_,ok:=cutoutFastRuntime();!ok {return false}}
 return hasCutoutPrimary(resolveCutoutRoot(dataDir,""))
}
// cutoutTab: without an engine the tab offers to install it, where that is possible.
func cutoutTab(dataDir string) bool {return !isTrialBuild()&&(cutoutInstallable()||cutoutReady(dataDir))}
var previewTokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
func validCutoutPreviewURL(raw string) bool {
 u, err := url.Parse(raw)
 if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Path != "/" || u.Fragment != "" { return false }
 p, err := strconv.Atoi(u.Port())
 if err != nil || p < 1 || p > 65535 || u.Port() == "8765" || u.Port() == "18766" || u.Port() == "18767" || u.Port() == "18768" { return false }
 q, err := url.ParseQuery(u.RawQuery)
 return err == nil && len(q) == 1 && len(q["token"]) == 1 && previewTokenRE.MatchString(q.Get("token"))
}
type cutoutPreviewSession struct { mu,opMu sync.Mutex; cmd *exec.Cmd; url,owner string; active,busy,gpu atomic.Bool; spare atomic.Bool /* started ahead of time, no photo in it yet */; stage atomic.Value }
var cutoutPreview cutoutPreviewSession
//go:embed cutout_fast.py
var cutoutFastLauncher string
// These define the install_ functions the launcher calls: they all go to one Python process.
//go:embed cutout_speed.py
var cutoutFasterSteps string
//go:embed cutout_edges.py
var cutoutStraightEdges string
//go:embed cutout_objects.py
var cutoutSecondOpinion string
//go:embed cutout_pale.py
var cutoutPaleParts string
//go:embed cutout_mirror.py
var cutoutMirrorFloor string
//go:embed cutout_large.py
var cutoutLargePhotos string
func cutoutFastProgram() string {return strings.Join([]string{cutoutLargePhotos,cutoutFasterSteps,cutoutStraightEdges,cutoutMirrorFloor,cutoutPaleParts,cutoutSecondOpinion,cutoutFastLauncher},"\n")}
// cutoutFastRuntime returns the NVIDIA runtime of a folder set up by hand: its Python and the half-precision model folder. It comes
// only from the environment or the fixed engine folder, never from a request.
func cutoutFastRuntime() (python, models string, ok bool) {
 dir:=strings.Trim(strings.TrimSpace(os.Getenv("CLIPCATCH_CUTOUT_FAST")),"\"")
 if dir=="" {dir=filepath.Join(cutoutHome(),"gpu")}
 python,okPy:=cutoutPath(dir,".venv-cuda/Scripts/python.exe");models,okModels:=cutoutPath(dir,"models")
 if !okPy||!okModels||!cutoutFile(python) {return "","",false}
 return python,models,true
}
func (s *cutoutPreviewSession) start(root string) (string, error) {
 s.mu.Lock(); defer s.mu.Unlock()
 defer func(){s.active.Store(s.cmd!=nil)}()
 if s.cmd != nil && s.url != "" { return s.url, nil }
 if e:=verifyCutoutSources(root);e!=nil{return "",e}
 if !hasCutoutPrimary(root){return "",errors.New("BEN3 또는 BiRefNet 모델이 없습니다. 기존 테스트 폴더의 cache를 확인해 주세요.")}
 if python,models,gpu,ok:=cutoutInstalled();ok {
  if gpu {if target,e:=s.launch(cutoutFastCommand(python,root,"--half-models",models));e==nil {s.gpu.Store(true);return target,nil}}
  s.gpu.Store(false)
  return s.launch(cutoutFastCommand(python,root,"--cpu"))
 }
 // Executable paths are fixed names inside the verified engine root, never request text.
 py, okPy := cutoutPath(root, ".venv/Scripts/python.exe")
 launch, okLaunch := cutoutPath(root, "launch_v5.py")
 auto, okAuto := cutoutPath(root, "v5_engine/v5_auto.py")
 missing := errors.New("V5 실행 파일 또는 소스가 없습니다. .venv, cache, v5_engine이 있는 기존 테스트 폴더를 사용해 주세요.")
 if !okPy || !okLaunch || !okAuto { return "", missing }
 for _, file := range []string{py, launch, auto} {
  if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() { return "", missing }
 }
 if fastPy,models,ok:=cutoutFastRuntime();ok {
  // Any GPU start failure falls through to the unchanged CPU engine.
  if target,e:=s.launch(cutoutFastCommand(fastPy,root,"--half-models",models));e==nil {s.gpu.Store(true);return target,nil}
 }
 cmd := hiddenCommand(py, "-I", "-X", "utf8", "-B", "-u", launch, "--no-browser"); cmd.Dir = root
 s.gpu.Store(false)
 return s.launch(cmd)
}
func cutoutFastArgs(root string,mode ...string) []string {
 return append([]string{"-I","-X","utf8","-B","-u","-","--engine-root",root,"--parent",strconv.Itoa(os.Getpid())},mode...)
}
func cutoutFastCommand(python,root string,mode ...string) *exec.Cmd {
 cmd:=hiddenCommand(python,cutoutFastArgs(root,mode...)...);cmd.Dir=root
 cmd.Stdin=strings.NewReader(cutoutFastProgram())
 return cmd
}
// launch starts one engine process and waits for its local address. The caller holds s.mu.
func (s *cutoutPreviewSession) launch(cmd *exec.Cmd) (string, error) {
 s.setStage("V5 모델 실행 환경 준비")
 pipe, err := cmd.StdoutPipe(); if err != nil { return "", err }; cmd.Stderr = cmd.Stdout
 if err := cmd.Start(); err != nil { return "", errors.New("V5 실행 실패. v5_startup.log를 확인해 주세요.") }
 s.cmd, s.url = cmd, ""
 ready := make(chan string, 1); exited := make(chan struct{})
 go func() {
  scan := bufio.NewScanner(pipe); scan.Buffer(make([]byte, 64*1024), 1024*1024)
  for scan.Scan() {
   line := scan.Text()
   if strings.HasPrefix(line,"[V4] "){stage:=strings.TrimSpace(strings.TrimPrefix(line,"[V4] "));if len(stage)<240{s.setStage(stage)}}
   if strings.HasPrefix(line,"ModuleNotFoundError:")||strings.HasPrefix(line,"ImportError:")||strings.HasPrefix(line,"FileNotFoundError:"){if len(line)<500{s.setStage(line)}}
   if !strings.HasPrefix(line,"ClipCatch V5:") { continue }
   target := strings.TrimSpace(strings.TrimPrefix(line,"ClipCatch V5:"))
   if validCutoutPreviewURL(target) { select { case ready <- target: default: } }
  }
  _ = cmd.Wait(); close(exited)
  s.mu.Lock(); if s.cmd == cmd { s.cmd, s.url, s.owner = nil, "", "";s.active.Store(false) }; s.mu.Unlock()
 }()
 select {
 case target := <-ready:
  select { case <-exited: s.cmd,s.url=nil,""; return "",errors.New("V5 초기 실행 실패. v5_startup.log를 확인해 주세요."); default: }
  s.url = target; s.setStage("이미지 입력 대기"); return target,nil
 case <-exited:
  s.cmd,s.url=nil,""; return "",errors.New("V5 실행 실패: "+s.getStage()+" (v5_startup.log 확인)")
 case <-time.After(45*time.Second):
  _ = cmd.Process.Kill(); s.cmd,s.url=nil,""; return "",errors.New("V5 시작 시간 초과. v5_startup.log를 확인해 주세요.")
 }
}
func (s *cutoutPreviewSession) stop() {
 s.mu.Lock(); defer s.mu.Unlock(); if s.cmd != nil { _ = s.cmd.Process.Kill() }; s.cmd,s.url,s.owner=nil,"","";s.active.Store(false);s.spare.Store(false);s.setStage("")
}
func validCutoutRoot(root string) bool {
 if !filepath.IsAbs(root) {return false}
 if _,_,_,ok:=cutoutInstalled();!ok&&!cutoutRootFile(root,".venv/Scripts/python.exe") {return false}
 for _,rel:=range []string{"launch_v5.py","v5_engine/cutout_v3.py","v5_engine/cutout_v3_support.py","v5_engine/cutout_v4.py","v5_engine/v5_auto.py","v5_engine/v5_policy.py","v5_engine/cutout_v5.html"}{
  p,ok:=cutoutPath(root,rel);if !ok{return false}
  st,e:=os.Stat(p);if e!=nil||!st.Mode().IsRegular(){return false}
 }
 return true
}
// cutoutPath joins a fixed engine-relative name to root and refuses any result that is not strictly inside root.
func cutoutPath(root, rel string) (string, bool) {
 if root==""||!filepath.IsAbs(root) {return "",false}
 local:=filepath.FromSlash(rel)
 if !filepath.IsLocal(local) {return "",false}
 root=filepath.Clean(root);p:=filepath.Join(root,local)
 if r,e:=filepath.Rel(root,p);e!=nil||r=="."||!filepath.IsLocal(r) {return "",false}
 return p,true
}
func cutoutRootConfig(dataDir string) string {return filepath.Join(dataDir,"cutout-v5-root.txt")}
// cutoutRootCandidates lists the only folders the V5 engine may be used from: the saved setting,
// CLIPCATCH_CUTOUT_ROOT, %USERPROFILE%\ClipCatch-Cutout\engine and %USERPROFILE%\Downloads\ClipCatch_cutout_test (plus other
// ClipCatch_cutout_test* folders in Downloads when scanDownloads is set). None come from a request.
func cutoutRootCandidates(dataDir string, scanDownloads bool) []string {
 var out []string
 add:=func(p string){
  p=strings.Trim(strings.TrimSpace(p),"\"")
  if p==""||!filepath.IsAbs(p) {return}
  p=filepath.Clean(p)
  for _,q:=range out{if strings.EqualFold(q,p){return}}
  out=append(out,p)
 }
 if b,e:=os.ReadFile(cutoutRootConfig(dataDir));e==nil&&len(b)<32768{add(string(b))}
 add(os.Getenv("CLIPCATCH_CUTOUT_ROOT"))
 if home:=cutoutHome();home!=""{add(filepath.Join(home,"engine"))}
 if home,e:=os.UserHomeDir();e==nil{
  downloads:=filepath.Join(home,"Downloads")
  d:=filepath.Join(downloads,"ClipCatch_cutout_test");add(filepath.Join(d,"ClipCatch_cutout_test"));add(d)
  if scanDownloads{if dirs,e:=os.ReadDir(downloads);e==nil{for _,d:=range dirs{if d.IsDir()&&strings.HasPrefix(strings.ToLower(d.Name()),"clipcatch_cutout_test"){p:=filepath.Join(downloads,d.Name());add(p);add(filepath.Join(p,"ClipCatch_cutout_test"))}}}}
 }
 return out
}
// allowedCutoutRoot maps a folder typed in the browser onto a discovered candidate. It returns the
// candidate itself, so request text never reaches the file system or a command line.
func allowedCutoutRoot(dataDir, requested string) string {
 p:=strings.Trim(strings.TrimSpace(requested),"\"")
 if p==""||!filepath.IsAbs(p) {return ""}
 p=filepath.Clean(p)
 for _,c:=range cutoutRootCandidates(dataDir,true){if strings.EqualFold(c,p){return c}}
 return ""
}
func resolveCutoutRoot(dataDir, requested string) string {
 if requested!="" {
  if root:=allowedCutoutRoot(dataDir,requested);validCutoutRoot(root){return root};return ""
 }
 for _,root:=range cutoutRootCandidates(dataDir,false){if validCutoutRoot(root){return root}}
 return ""
}
func saveCutoutRoot(dataDir,root string) error{
 if e:=os.MkdirAll(dataDir,0700);e!=nil{return e}
 return os.WriteFile(cutoutRootConfig(dataDir),[]byte(root+"\n"),0600)
}
