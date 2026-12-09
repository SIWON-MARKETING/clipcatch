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
 "time"
)
const cutoutPreviewChannel = "cutout-preview"
const cutoutPreviewVersion = "2.3.0-test.1"
const cutoutPreviewPort = "18767"
const cutoutPreviewData = "ClipCatch-CutoutPreview"
func isCutoutPreview() bool { return appChannel == cutoutPreviewChannel }
var previewTokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
func validCutoutPreviewURL(raw string) bool {
 u, err := url.Parse(raw)
 if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Path != "/" || u.Fragment != "" { return false }
 p, err := strconv.Atoi(u.Port())
 if err != nil || p < 1 || p > 65535 || u.Port() == "8765" || u.Port() == "18766" || u.Port() == cutoutPreviewPort { return false }
 q, err := url.ParseQuery(u.RawQuery)
 return err == nil && len(q) == 1 && len(q["token"]) == 1 && previewTokenRE.MatchString(q.Get("token"))
}
type cutoutPreviewSession struct { mu sync.Mutex; cmd *exec.Cmd; url string }
var cutoutPreview cutoutPreviewSession
func (s *cutoutPreviewSession) start(root string) (string, error) {
 s.mu.Lock(); defer s.mu.Unlock()
 if s.cmd != nil && s.url != "" { return s.url, nil }
 if !filepath.IsAbs(root) { return "", errors.New("V5 테스트 폴더가 설정되지 않았습니다. 제공된 Preview 실행 파일을 이용해 주세요.") }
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
  s.mu.Lock(); if s.cmd == cmd { s.cmd, s.url = nil, "" }; s.mu.Unlock()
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
 s.mu.Lock(); defer s.mu.Unlock(); if s.cmd != nil { _ = s.cmd.Process.Kill() }; s.cmd,s.url=nil,""
}
func (a *App) cutoutPreviewRoutes(mux *http.ServeMux) {
 if !isCutoutPreview() { return }
 mux.HandleFunc("POST /api/cutout-preview/start",func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Origin") != "http://"+r.Host { writeError(w,403,"Invalid origin"); return }
  target,err := cutoutPreview.start(os.Getenv("CLIPCATCH_CUTOUT_ROOT"))
  if err != nil { writeError(w,503,err.Error()); return }
  writeJSON(w,200,map[string]string{"url":target})
 })
}
