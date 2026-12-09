package main

import (
 "bufio"
 "errors"
 "net/http"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
 "sync"
 "sync/atomic"
 "encoding/json"
 "time"
)
const cutoutPreviewChannel = "preview"
const cutoutPreviewVersion = "2.3.0-test.2"
const cutoutPreviewPort = "18768"
const cutoutPreviewData = "ClipCatch-Preview-V2"
func isPreviewBuild() bool {return appChannel==cutoutPreviewChannel}
func isCutoutPreview() bool { return isPreviewBuild() }
var previewTokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
func validCutoutPreviewURL(raw string) bool {
 u, err := url.Parse(raw)
 if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Path != "/" || u.Fragment != "" { return false }
 p, err := strconv.Atoi(u.Port())
 if err != nil || p < 1 || p > 65535 || u.Port() == "8765" || u.Port() == "18766" || u.Port() == "18767" || u.Port() == cutoutPreviewPort { return false }
 q, err := url.ParseQuery(u.RawQuery)
 return err == nil && len(q) == 1 && len(q["token"]) == 1 && previewTokenRE.MatchString(q.Get("token"))
}
type cutoutPreviewSession struct { mu sync.Mutex; cmd *exec.Cmd; url string; active atomic.Bool }
var cutoutPreview cutoutPreviewSession
func (s *cutoutPreviewSession) start(root string) (string, error) {
 s.mu.Lock(); defer s.mu.Unlock()
 defer func(){s.active.Store(s.cmd!=nil)}()
 if s.cmd != nil && s.url != "" { return s.url, nil }
 if !validCutoutRoot(root) { return "", errors.New("V5 테스트 폴더를 찾지 못했습니다. 기존 V5 ZIP을 푼 폴더(.venv 및 v5_engine 포함)를 선택해 주세요.") }
 py := filepath.Join(root, ".venv", "Scripts", "python.exe")
 launch := filepath.Join(root, "launch_v5.py")
 for _, file := range []string{py, launch, filepath.Join(root,"v5_engine","v5_auto.py")} {
  if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() { return "", errors.New("V5 실행 파일 또는 소스가 없습니다. .venv, cache, v5_engine이 있는 기존 테스트 폴더를 사용해 주세요.") }
 }
 cmd := hiddenCommand(py, "-u", launch, "--no-browser"); cmd.Dir = root
 pipe, err := cmd.StdoutPipe(); if err != nil { return "", err }; cmd.Stderr = cmd.Stdout
 if err = cmd.Start(); err != nil { return "", errors.New("V5 실행 실패. v5_startup.log를 확인해 주세요.") }
 s.cmd, s.url = cmd, ""
 ready := make(chan string, 1); exited := make(chan struct{})
 go func() {
  scan := bufio.NewScanner(pipe); scan.Buffer(make([]byte, 64*1024), 1024*1024)
  for scan.Scan() {
   line := scan.Text(); if !strings.HasPrefix(line,"ClipCatch V5:") { continue }
   target := strings.TrimSpace(strings.TrimPrefix(line,"ClipCatch V5:"))
   if validCutoutPreviewURL(target) { select { case ready <- target: default: } }
  }
  _ = cmd.Wait(); close(exited)
  s.mu.Lock(); if s.cmd == cmd { s.cmd, s.url = nil, "";s.active.Store(false) }; s.mu.Unlock()
 }()
 select {
 case target := <-ready:
  select { case <-exited: s.cmd,s.url=nil,""; return "",errors.New("V5 초기 실행 실패. v5_startup.log를 확인해 주세요."); default: }
  s.url = target; return target,nil
 case <-exited:
  s.cmd,s.url=nil,""; return "",errors.New("V5 실행 종료. v5_startup.log를 확인해 주세요.")
 case <-time.After(45*time.Second):
  _ = cmd.Process.Kill(); s.cmd,s.url=nil,""; return "",errors.New("V5 시작 시간 초과. v5_startup.log를 확인해 주세요.")
 }
}
func (s *cutoutPreviewSession) stop() {
 s.mu.Lock(); defer s.mu.Unlock(); if s.cmd != nil { _ = s.cmd.Process.Kill() }; s.cmd,s.url=nil,"";s.active.Store(false)
}
func validCutoutRoot(root string) bool {
 if !filepath.IsAbs(root) {return false}
 for _,rel:=range []string{".venv/Scripts/python.exe","launch_v5.py","v5_engine/cutout_v3.py","v5_engine/cutout_v3_support.py","v5_engine/cutout_v4.py","v5_engine/v5_auto.py","v5_engine/v5_policy.py","v5_engine/cutout_v5.html"}{
  st,e:=os.Stat(filepath.Join(root,filepath.FromSlash(rel)));if e!=nil||!st.Mode().IsRegular(){return false}
 }
 return true
}
func cutoutRootConfig(dataDir string) string {return filepath.Join(dataDir,"cutout-v5-root.txt")}
func resolveCutoutRoot(dataDir, requested string) string {
 if requested!="" {
  candidate:=filepath.Clean(strings.Trim(strings.TrimSpace(requested),"\""))
  if validCutoutRoot(candidate){return candidate};return ""
 }
 var candidates []string
 if b,e:=os.ReadFile(cutoutRootConfig(dataDir));e==nil&&len(b)<32768{candidates=append(candidates,strings.TrimSpace(string(b)))}
 candidates=append(candidates,os.Getenv("CLIPCATCH_CUTOUT_ROOT"))
 if home,e:=os.UserHomeDir();e==nil{
  d:=filepath.Join(home,"Downloads","ClipCatch_cutout_test")
  candidates=append(candidates,filepath.Join(d,"ClipCatch_cutout_test"),d)
 }
 for _,root:=range candidates{if validCutoutRoot(root){return filepath.Clean(root)}}
 return ""
}
func saveCutoutRoot(dataDir,root string) error{
 if e:=os.MkdirAll(dataDir,0700);e!=nil{return e}
 return os.WriteFile(cutoutRootConfig(dataDir),[]byte(root+"\n"),0600)
}
func (a *App) cutoutPreviewRoutes(mux *http.ServeMux) {
 if !isCutoutPreview() { return }
 mux.HandleFunc("POST /api/cutout-preview/start",func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Origin") != "http://"+r.Host { writeError(w,403,"Invalid origin"); return }
  var in struct{Root string `json:"root"`}
  r.Body=http.MaxBytesReader(w,r.Body,32768)
  if e:=json.NewDecoder(r.Body).Decode(&in);e!=nil{writeError(w,400,"V5 폴더 요청 오류");return}
  root:=resolveCutoutRoot(a.dataDir,in.Root)
  if root==""{writeError(w,404,"기존 V5 테스트 폴더를 찾지 못했습니다. .venv와 v5_engine이 있는 폴더 경로를 입력해 주세요.");return}
  a.mu.Lock()
  if a.newWorkBlockedLocked(){a.mu.Unlock();writeError(w,409,"업데이트 또는 종료 중에는 누끼 편집기를 시작할 수 없습니다.");return}
  if cutoutPreview.active.Load() && in.Root!=""{a.mu.Unlock();writeError(w,409,"기존 편집기를 닫은 후 폴더를 변경해 주세요.");return}
  cutoutPreview.active.Store(true)
  a.mu.Unlock()
  target,err := cutoutPreview.start(root)
  if err != nil { writeError(w,503,err.Error()); return }
  if err=saveCutoutRoot(a.dataDir,root);err!=nil{cutoutPreview.stop();writeError(w,500,"V5 폴더 설정 저장 실패");return}
  writeJSON(w,200,map[string]string{"url":target})
 })
 mux.HandleFunc("POST /api/cutout-preview/close",func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Origin")!="http://"+r.Host{writeError(w,403,"Invalid origin");return}
  cutoutPreview.stop();writeJSON(w,200,map[string]bool{"ok":true})
 })
}
