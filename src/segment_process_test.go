package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Re-exec the test binary as the downloader, ffprobe, held-pipe child, or test server.
func init() {
	if os.Getenv("CLIPCATCH_SEGMENT_TEST_HELPER") != "1" || len(os.Args) < 2 {
		return
	}
	fixtureDir := os.Getenv("CLIPCATCH_SEGMENT_TEST_DIR")
	mode := os.Getenv("CLIPCATCH_SEGMENT_TEST_MODE")
	check := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
	}
	switch {
	case os.Args[1] == "segment-pipe-server":
		appChannel, appVersion = "stable", "2.1.0"
		a := newApp(filepath.Join(fixtureDir, "data"), filepath.Join(fixtureDir, "saved"))
		a.state.Phase = "ready"
		self, err := os.Executable()
		check(err)
		a.ytDlp = self
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		check(err)
		a.server = &http.Server{Handler: http.HandlerFunc(a.serveHTTP)}
		go a.worker()
		check(os.WriteFile(filepath.Join(fixtureDir, "address"), []byte("http://"+listener.Addr().String()), 0600))
		err = a.server.Serve(listener)
		a.stopWork()
		if err != http.ErrServerClosed {
			check(err)
		}
	case os.Args[1] == "segment-pipe-child":
		// The child only owns the inherited pipes. A test failure still releases it.
		check(os.WriteFile(filepath.Join(fixtureDir, "child"), []byte(strconv.Itoa(os.Getpid())), 0600))
		deadline := time.Now().Add(7 * time.Second)
		for time.Now().Before(deadline) && !nonempty(filepath.Join(fixtureDir, "release")) {
			time.Sleep(10 * time.Millisecond)
		}
		check(os.WriteFile(filepath.Join(fixtureDir, "child-done"), []byte("ok"), 0600))
	case os.Args[1] == "--ignore-config":
		i := slices.Index(os.Args, "-P")
		if i < 0 || i+1 >= len(os.Args) {
			check(fmt.Errorf("downloader fixture received no workspace"))
		}
		input := filepath.Join(os.Args[i+1], "input.mp4")
		check(os.WriteFile(input, []byte("fixture bytes"), 0600))
		encoded, err := json.Marshal(input)
		check(err)
		fmt.Printf("CLIP_FILE_JSON|%s\n", encoded)
		switch mode {
		case "download-failure":
			fmt.Fprintln(os.Stderr, "ERROR: not available")
			os.Exit(1)
		case "fallback-failure":
			if slices.Contains(os.Args, "--download-sections") {
				fmt.Fprintln(os.Stderr, "ERROR: unable to download section (unsupported)")
				os.Exit(1)
			}
			check(os.WriteFile(filepath.Join(fixtureDir, "fallback"), []byte(input), 0600))
		case "held-pipes", "live-tree":
			self, err := os.Executable()
			check(err)
			child := exec.Command(self, "segment-pipe-child")
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			check(child.Start())
			check(child.Process.Release())
			check(os.WriteFile(filepath.Join(fixtureDir, "parent"), []byte(strconv.Itoa(os.Getpid())), 0600))
			if mode == "live-tree" {
				deadline := time.Now().Add(7 * time.Second)
				for time.Now().Before(deadline) && !nonempty(filepath.Join(fixtureDir, "release")) {
					time.Sleep(10 * time.Millisecond)
				}
			}
		}
	case filepath.Base(os.Args[0]) == "taskkill.exe" && os.Args[1] == "/T":
		time.Sleep(750 * time.Millisecond)
		realTaskkill := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
		check(exec.Command(realTaskkill, os.Args[1:]...).Run())
	case strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "ffprobe":
		fmt.Println(`{"format":{"duration":"1.0"},"streams":[{"codec_type":"video"}]}`)
	default:
		return
	}
	os.Exit(0)
}

func segmentFixtureEnv(t *testing.T, mode string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLIPCATCH_SEGMENT_TEST_HELPER", "1")
	t.Setenv("CLIPCATCH_SEGMENT_TEST_DIR", dir)
	t.Setenv("CLIPCATCH_SEGMENT_TEST_MODE", mode)
	return dir
}

func awaitSegmentFixtureFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil && len(data) > 0 {
			return data
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("fixture did not create %s", name)
	return nil
}

func awaitSegmentFixtureParent(t *testing.T, dir string) {
	t.Helper()
	awaitSegmentFixtureFile(t, dir, "child")
	pid, err := strconv.Atoi(string(awaitSegmentFixtureFile(t, dir, "parent")))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		process, err := os.FindProcess(pid)
		if err == nil {
			wait := make(chan struct{})
			go func() { _, _ = process.Wait(); close(wait) }()
			select {
			case <-wait:
			case <-time.After(2 * time.Second):
				t.Fatal("downloader parent is still running")
			}
		}
		return
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if os.IsNotExist(err) || strings.HasPrefix(string(data[strings.LastIndexByte(string(data), ')')+1:]), " Z ") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("downloader parent is still running")
}

func TestSegmentPipeShutdown(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("parent exit observation is implemented for Linux and Windows")
	}
	for _, tc := range []struct{ name, path, body, action string }{
		{"manual-stop", "/api/segment", `{"url":"https://www.youtube.com/watch?v=XXXXXXXXXXX","start_seconds":0,"end_seconds":3,"kind":"clip"}`, "/api/stop"},
		{"manual-cancel", "/api/segment", `{"url":"https://www.youtube.com/watch?v=XXXXXXXXXXX","start_seconds":0,"end_seconds":3,"kind":"clip"}`, "/api/cancel-download"},
		{"bridge-stop", "/api/bridge/v1/job", `{"source_url":"https://www.youtube.com/watch?v=XXXXXXXXXXX","start_seconds":0,"end_seconds":3}`, "/api/stop"},
		{"bridge-cancel", "/api/bridge/v1/job", `{"source_url":"https://www.youtube.com/watch?v=XXXXXXXXXXX","start_seconds":0,"end_seconds":3}`, "/api/cancel-download"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := segmentFixtureEnv(t, "held-pipes")
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(self, "segment-pipe-server")
			var output bytes.Buffer
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			release := func() {
				if err := os.WriteFile(filepath.Join(dir, "release"), []byte("release"), 0600); err != nil {
					t.Error(err)
				}
			}
			serverExited := false
			t.Cleanup(func() {
				release()
				if !serverExited {
					_ = cmd.Process.Kill()
					<-exited
				}
				if nonempty(filepath.Join(dir, "child")) {
					awaitSegmentFixtureFile(t, dir, "child-done")
				}
			})
			base := string(awaitSegmentFixtureFile(t, dir, "address"))
			client := &http.Client{Timeout: 2 * time.Second}
			request := func(path, origin, body string, want int) []byte {
				t.Helper()
				req, err := http.NewRequest("POST", base+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Origin", origin)
				req.Header.Set("Content-Type", "application/json")
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				data, err := io.ReadAll(resp.Body)
				if err != nil || resp.StatusCode != want {
					t.Fatalf("%s: HTTP %d %s %v", path, resp.StatusCode, data, err)
				}
				return data
			}
			origin := base
			bridge := strings.HasPrefix(tc.name, "bridge")
			if bridge {
				origin = "https://n-f6a7nwpnid3wtwnp55otlgtgnmq6kwy253hryni-0lu-script.googleusercontent.com"
			}
			var job struct {
				ID string `json:"job_id"`
			}
			if err := json.Unmarshal(request(tc.path, origin, tc.body, 202), &job); err != nil || job.ID == "" {
				t.Fatalf("missing job ID: %v", err)
			}
			awaitSegmentFixtureParent(t, dir)
			start := time.Now()
			if tc.action == "/api/cancel-download" {
				request(tc.action, base, fmt.Sprintf(`{"id":%q}`, job.ID), 200)
				t.Logf("cancel response after %s", time.Since(start).Round(time.Millisecond))
				root := filepath.Join(dir, "data", "segment-work")
				if bridge {
					deadline := time.Now().Add(1500 * time.Millisecond)
					for time.Now().Before(deadline) {
						entries, err := os.ReadDir(root)
						if err == nil && len(entries) == 0 {
							break
						}
						time.Sleep(5 * time.Millisecond)
					}
					if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
						t.Error("cancelled bridge worker did not release its workspace before the child released the pipes")
					} else {
						t.Logf("cancelled worker released workspace after %s", time.Since(start).Round(time.Millisecond))
					}
				} else {
					entries, err := os.ReadDir(root)
					if err != nil || len(entries) != 1 || !nonempty(filepath.Join(root, entries[0].Name(), "input.mp4")) {
						t.Error("manual cancel lost the input")
					}
				}
				start = time.Now()
			}
			request("/api/stop", base, `{"force":true}`, 200)
			select {
			case err := <-exited:
				serverExited = true
				if err != nil {
					t.Fatalf("server exited with %v: %s", err, output.String())
				}
				t.Logf("listener and server process closed after %s", time.Since(start).Round(time.Millisecond))
			case <-time.After(2 * time.Second):
				t.Fatal("listener and server process did not close while the child held their pipes")
			}
			if nonempty(filepath.Join(dir, "child-done")) {
				t.Fatal("fixture exited before the server, so the pipe was no longer held")
			}
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Errorf("stop took %s", elapsed)
			}
		})
	}
}

func TestBridgeV1WindowsCancelsLiveTree(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows taskkill process tree")
	}
	for _, action := range []string{"cancel", "shutdown"} {
		t.Run(action, func(t *testing.T) {
			a := bridgeTestApp(t)
			dir := segmentFixtureEnv(t, "live-tree")
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			a.ytDlp = self
			if action == "cancel" {
				shim := filepath.Join(dir, "taskkill.exe")
				if err := copyFileSimple(self, shim); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
				if found, err := exec.LookPath("taskkill.exe"); err != nil || found != shim {
					t.Fatalf("cannot resolve the slow taskkill fixture: %q %v", found, err)
				}
			}
			body := bridgeBody(bridgeVideo, 0, 3, "")
			id := bridgeAccept(t, bridgeRequest(a, "POST", bridgeV1JobPath, body)).ID
			workerDone := make(chan struct{})
			var childDone chan struct{}
			var waitErr error
			go func() { a.runReadyJob(id); close(workerDone) }()
			t.Cleanup(func() {
				if err := os.WriteFile(filepath.Join(dir, "release"), []byte("release"), 0600); err != nil {
					t.Error(err)
				}
				a.stopWork()
				<-workerDone
				if childDone != nil {
					select {
					case <-childDone:
					case <-time.After(time.Second):
						t.Error("fixture child did not exit after release")
					}
				}
			})
			awaitSegmentFixtureFile(t, dir, "parent")
			pid, err := strconv.Atoi(string(awaitSegmentFixtureFile(t, dir, "child")))
			if err != nil {
				t.Fatal(err)
			}
			child, err := os.FindProcess(pid)
			if err != nil {
				t.Fatal(err)
			}
			childDone = make(chan struct{})
			go func() { _, waitErr = child.Wait(); close(childDone) }()

			start := time.Now()
			if action == "shutdown" {
				a.stopWork()
			} else if w := bridgeLocalPost(a, "/api/cancel-download", fmt.Sprintf(`{"id":%q}`, id)); w.Code != 200 {
				t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
			}
			select {
			case <-childDone:
				if waitErr != nil {
					t.Fatal(waitErr)
				}
				t.Logf("Windows downloader child exited after %s", time.Since(start).Round(time.Millisecond))
			case <-time.After(2500 * time.Millisecond):
				t.Fatal("Windows downloader child remained after tree termination")
			}
			select {
			case <-workerDone:
			case <-time.After(time.Second):
				t.Fatal("downloader worker did not finish")
			}
		})
	}
}
