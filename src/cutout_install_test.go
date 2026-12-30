package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixturePart(name string, data []byte, link string) cutoutPart {
	sum := sha256.Sum256(data)
	return cutoutPart{name, "", int64(len(data)), hex.EncodeToString(sum[:]), link}
}
func newCutoutSetup() *cutoutSetupSession { return &cutoutSetupSession{got: map[string]int64{}} }

// Every part is pinned, comes over https from a known publisher, and belongs to a place in the engine.
func TestCutoutInstallParts(t *testing.T) {
	hosts, names, models := map[string]bool{"files.pythonhosted.org": true, "github.com": true, "huggingface.co": true, "www.python.org": true}, map[string]bool{}, map[string]bool{}
	for _, rel := range cutoutModelPaths {
		models[filepath.Base(rel)] = true
	}
	for _, p := range cutoutParts {
		u, e := url.Parse(p.url)
		if e != nil || u.Scheme != "https" || !hosts[u.Host] || filepath.Base(u.Path) != p.name || !shaRE.MatchString(p.sha) || p.size <= 0 || names[p.name] {
			t.Errorf("bad part %+v", p)
		}
		if p.use != "" && p.use != "gpu" && p.use != "cpu" {
			t.Errorf("unknown use %q", p.use)
		}
		names[p.name] = true
		if strings.HasSuffix(p.name, ".onnx") != models[p.name] {
			t.Errorf("no place for %s", p.name)
		}
	}
	for m := range models {
		if !names[m] {
			t.Errorf("model %s is never installed", m)
		}
	}
	if sources, e := cutoutArchivePayloads(cutoutV5Archive, cutoutSourceHashes); e != nil || len(sources) != len(cutoutSourceHashes) {
		t.Fatal("embedded V5 sources: ", e)
	}
	for name := range cutoutLightModels {
		if !strings.Contains(cutoutConvertProgram, "'"+name+"'") || !strings.Contains(cutoutFastLauncher, "'"+name+"'") {
			t.Errorf("light model %s is not made or not used", name)
		}
	}
}

func TestCutoutInstallDownload(t *testing.T) {
	old := cutoutRetryWait
	cutoutRetryWait = time.Millisecond
	defer func() { cutoutRetryWait = old }()
	data := bytes.Repeat([]byte("clipcatch"), 300000)
	var ranges []string
	mode := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		switch {
		case mode == "cut" && len(ranges) < 3: // The connection breaks twice.
			from := 0
			fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
			w.Header().Set("Content-Length", fmt.Sprint(len(data)-from))
			if from > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(data)-1, len(data)))
				w.WriteHeader(206)
			}
			w.Write(data[from : from+800000])
		case mode == "whole": // A server that does not know ranges.
			w.Write(data)
		case mode == "wrong":
			w.Write(append([]byte("x"), data[1:]...))
		case mode == "gone":
			w.WriteHeader(404)
		default:
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		}
	}))
	defer srv.Close()
	run := func(m string, start int) (string, string, error) {
		home := t.TempDir()
		os.MkdirAll(filepath.Join(home, "download"), 0700)
		if start > 0 {
			os.WriteFile(filepath.Join(home, "download", "part.whl"), data[:start], 0600)
		}
		mode, ranges = m, nil
		s := newCutoutSetup()
		file, e := s.fetch(context.Background(), home, fixturePart("part.whl", data, srv.URL))
		if e == nil {
			if got, _ := os.ReadFile(file); !bytes.Equal(got, data) {
				t.Fatalf("%s: wrong content", m)
			}
			if s.got["part.whl"] != int64(len(data)) {
				t.Fatalf("%s: progress %d", m, s.got["part.whl"])
			}
		}
		return file, strings.Join(ranges, ","), e
	}
	for _, c := range []struct {
		mode  string
		start int
		want  string
	}{{"", 0, ""}, {"", 1000, "bytes=1000-"}, {"cut", 0, ",bytes=800000-,bytes=1600000-"}, {"whole", 1000, "bytes=1000-"}, {"", len(data), ""}} {
		if _, got, e := run(c.mode, c.start); e != nil || got != c.want {
			t.Errorf("%q from %d: %q %v", c.mode, c.start, got, e)
		}
	}
	for _, m := range []string{"wrong", "gone"} {
		if file, _, e := run(m, 0); e == nil || file != "" {
			t.Errorf("%s accepted", m)
		} else if m == "wrong" && len(ranges) != 2 {
			t.Errorf("wrong file fetched %d times", len(ranges))
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	home := t.TempDir()
	if _, e := newCutoutSetup().fetch(ctx, home, fixturePart("part.whl", data, srv.URL)); !errors.Is(e, context.Canceled) {
		t.Errorf("stopped download: %v", e)
	}
}

func TestCutoutInstallUnpack(t *testing.T) {
	archive := func(entries ...cutoutZipEntry) string {
		p := filepath.Join(t.TempDir(), "a.zip")
		os.WriteFile(p, buildCutoutZip(t, entries), 0600)
		return p
	}
	run := filepath.Join(t.TempDir(), "runtime")
	unpack := func(name string, entries ...cutoutZipEntry) error {
		return unpackCutoutPart(context.Background(), archive(entries...), name, run)
	}
	for _, e := range []error{
		unpack(cutoutMSVC, cutoutZipEntry{"m.data/data/Scripts/vcruntime140.dll", "new"}, cutoutZipEntry{"m.data/data/msvcp140.dll", "skip"}),
		unpack(cutoutPythonZip, cutoutZipEntry{"python.exe", "py"}, cutoutZipEntry{"vcruntime140.dll", "old"}),
		unpack("numpy.whl", cutoutZipEntry{"numpy/__init__.py", "np"}, cutoutZipEntry{"numpy/core/", ""}),
	} {
		if e != nil {
			t.Fatal(e)
		}
	}
	for rel, want := range map[string]string{"python.exe": "py", "vcruntime140.dll": "new", "msvcp140.dll": "", "Lib/site-packages/numpy/__init__.py": "np"} {
		if b, _ := os.ReadFile(filepath.Join(run, filepath.FromSlash(rel))); string(b) != want {
			t.Errorf("%s = %q", rel, b)
		}
	}
	if unpack("evil.whl", cutoutZipEntry{"../../../evil.txt", "evil"}) == nil {
		t.Error("archive with an escaping entry accepted")
	}
	if _, e := os.Stat(filepath.Join(filepath.Dir(run), "evil.txt")); !os.IsNotExist(e) {
		t.Error("entry written outside the engine")
	}
}

func TestCutoutInstallCard(t *testing.T) {
	for in, want := range map[string]cutoutCard{
		"":                          {},
		"NVIDIA-SMI has failed\r\n": {},
		"NVIDIA GeForce RTX 3080, 8.6, 610.88, 10240\r\n":                                              {"NVIDIA GeForce RTX 3080", "610.88", true, false},
		"NVIDIA GeForce RTX 3060, 8.6, 566.14, 12288\r\n":                                              {"NVIDIA GeForce RTX 3060", "566.14", true, true},
		"NVIDIA GeForce GTX 1080, 6.1, 580.10, 8192\r\n":                                               {"NVIDIA GeForce GTX 1080", "580.10", false, false},
		"NVIDIA GeForce RTX 3050, 8.6, 610.88, 4096\r\n":                                               {"NVIDIA GeForce RTX 3050", "610.88", false, false},
		"NVIDIA GeForce GT 1030, 6.1, 610.88, 2048\r\nNVIDIA GeForce RTX 4070, 8.9, 610.88, 12282\r\n": {"NVIDIA GeForce RTX 4070", "610.88", true, false},
	} {
		if got := parseCutoutCard(in); got != want {
			t.Errorf("%q: %+v", in, got)
		}
	}
}

// Only a finished installation of the present version counts, and an installation keeps the program open.
func TestCutoutInstallReceipt(t *testing.T) {
	home := filepath.Join(isolateCutoutHome(t), "ClipCatch-Cutout")
	t.Setenv("CLIPCATCH_CUTOUT_FAST", "")
	profile := t.TempDir()
	writeCutoutFixture(t, filepath.Join(home, "engine"))
	os.RemoveAll(filepath.Join(home, "engine", ".venv"))
	for _, rel := range []string{"engine/cache/v2/ben3.onnx", "runtime/python.exe"} {
		p := filepath.Join(home, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0700)
		os.WriteFile(p, []byte("fixture"), 0600)
	}
	for _, c := range []struct {
		r    cutoutReceipt
		want bool
	}{{cutoutReceipt{}, false}, {cutoutReceipt{Version: cutoutEngineVersion}, false}, {cutoutReceipt{Version: cutoutEngineVersion - 1, Ready: true}, false}, {cutoutReceipt{Version: cutoutEngineVersion, Ready: true, GPU: true}, true}} {
		if e := c.r.save(); e != nil {
			t.Fatal(e)
		}
		if _, _, gpu, ok := cutoutInstalled(); ok != c.want || ok && !gpu || cutoutReady(profile) != c.want {
			t.Errorf("%+v: installed %v ready %v", c.r, ok, cutoutReady(profile))
		}
	}
	// The page asks for the state while the installation writes it.
	done := make(chan bool)
	go func() {
		for i := 0; i < 300; i++ {
			readCutoutReceipt()
		}
		close(done)
	}()
	for i := 0; i < 50; i++ {
		if e := (cutoutReceipt{Version: cutoutEngineVersion, Ready: true, GPU: true}).save(); e != nil {
			t.Fatal(e)
		}
	}
	<-done
	if resolveCutoutRoot(profile, "") != filepath.Join(home, "engine") {
		t.Error("installed engine not found")
	}
	a := &App{}
	if a.pendingTasksLocked() != 0 {
		t.Fatal("work before the installation")
	}
	cutoutSetup.mu.Lock()
	cutoutSetup.cancel = func() {}
	cutoutSetup.mu.Unlock()
	defer func() { cutoutSetup.cancel = nil }()
	if a.pendingTasksLocked() != 1 || cutoutSetup.begin(false, false) {
		t.Error("a running installation must count as work and not start twice")
	}
	mux := http.NewServeMux()
	a.cutoutPreviewRoutes(mux)
	for _, path := range []string{"setup", "setup-stop"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1:8765/api/cutout-preview/"+path, nil))
		if w.Code != 403 {
			t.Errorf("%s without a local origin: %d", path, w.Code)
		}
	}
}
