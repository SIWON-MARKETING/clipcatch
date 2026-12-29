package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var cutoutFixtureFiles = []string{".venv/Scripts/python.exe", "launch_v5.py", "v5_engine/cutout_v3.py", "v5_engine/cutout_v3_support.py", "v5_engine/cutout_v4.py", "v5_engine/v5_auto.py", "v5_engine/v5_policy.py", "v5_engine/cutout_v5.html"}

// isolateCutoutHome points engine discovery at an empty profile so tests never see a real engine.
func isolateCutoutHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("CLIPCATCH_CUTOUT_ROOT", "")
	return home
}

func writeCutoutFixture(t *testing.T, root string) {
	t.Helper()
	for _, rel := range cutoutFixtureFiles {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestCutoutPreviewPathConfinement(t *testing.T) {
	root := t.TempDir()
	if p, ok := cutoutPath(root, "v5_engine/v5_auto.py"); !ok || p != filepath.Join(root, "v5_engine", "v5_auto.py") {
		t.Fatalf("fixed engine file rejected: %q %v", p, ok)
	}
	bad := []string{"", ".", "..", "../x", "v5_engine/../../x", "/etc/passwd"}
	if runtime.GOOS == "windows" {
		bad = append(bad, `..\x`, `v5_engine\..\..\x`, "C:/x", "C:x", `\\server\share\x`, `\x`)
	}
	for _, rel := range bad {
		if p, ok := cutoutPath(root, rel); ok {
			t.Fatalf("%q escaped the engine root as %q", rel, p)
		}
	}
	if _, ok := cutoutPath("relative", "launch_v5.py"); ok {
		t.Fatal("relative engine root accepted")
	}
	if _, ok := cutoutPath("", "launch_v5.py"); ok {
		t.Fatal("empty engine root accepted")
	}
}

func TestCutoutPreviewRootConfinement(t *testing.T) {
	home := isolateCutoutHome(t)
	profile := t.TempDir()
	engine := filepath.Join(home, "Downloads", "ClipCatch_cutout_test_v2", "ClipCatch_cutout_test")
	writeCutoutFixture(t, engine)
	outside := filepath.Join(home, "Elsewhere")
	writeCutoutFixture(t, outside)
	sep := string(filepath.Separator)

	if got := resolveCutoutBase(profile, ""); got != engine {
		t.Fatalf("Downloads engine not discovered: %q", got)
	}
	// The browser may send the folder quoted, with a trailing separator or different case;
	// the returned path is always the discovered folder itself.
	for _, req := range []string{engine, "\"" + engine + "\"", engine + sep, strings.ToUpper(engine)} {
		if got := resolveCutoutRoot(profile, req); got != engine {
			t.Fatalf("allowed root %q resolved to %q", req, got)
		}
		if got := resolveCutoutBase(profile, req); got != engine {
			t.Fatalf("allowed base %q resolved to %q", req, got)
		}
	}
	for _, req := range []string{outside, engine + sep + ".." + sep + ".." + sep + ".." + sep + "Elsewhere", filepath.Join(home, "Downloads"), "relative", filepath.Join("..", "Elsewhere")} {
		if got := resolveCutoutRoot(profile, req); got != "" {
			t.Fatalf("root outside allowed locations accepted: %q -> %q", req, got)
		}
		if got := resolveCutoutBase(profile, req); got != "" {
			t.Fatalf("base outside allowed locations accepted: %q -> %q", req, got)
		}
	}

	old := appChannel
	appChannel = "stable"
	defer func() { appChannel = old }()
	mux := http.NewServeMux()
	(&App{dataDir: profile}).cutoutPreviewRoutes(mux)
	post := func(path string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1:18768/api/cutout-preview/"+path, bytes.NewReader(body))
		r.Header.Set("Origin", "http://127.0.0.1:18768")
		r.Header.Set("X-ClipCatch-Cutout-Session", "0123456789abcdef0123456789abcdef")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	body, _ := json.Marshal(map[string]string{"root": outside})
	if w := post("start", body); w.Code != 404 || cutoutPreview.active.Load() {
		t.Fatalf("start accepted a folder outside the allowed locations: %d %s", w.Code, w.Body.String())
	}
	if w := post("install?root="+url.QueryEscape(outside), []byte("zip")); w.Code != 404 {
		t.Fatalf("install accepted a folder outside the allowed locations: %d %s", w.Code, w.Body.String())
	}
	if _, e := os.Stat(filepath.Join(profile, "cutout-v5-root.txt")); !os.IsNotExist(e) {
		t.Fatal("rejected folder was saved as the engine root")
	}
}

type cutoutZipEntry struct{ name, body string }

func buildCutoutZip(t *testing.T, entries []cutoutZipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(w, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCutoutPreviewArchiveZipSlip(t *testing.T) {
	hashes := map[string]string{}
	var good []cutoutZipEntry
	for _, rel := range cutoutFixtureFiles[1:] {
		body := "fixture " + rel
		sum := sha256.Sum256([]byte(body))
		hashes[rel] = hex.EncodeToString(sum[:])
		good = append(good, cutoutZipEntry{rel, body})
	}
	good = append(good, cutoutZipEntry{"README_V5.txt", "readme"}, cutoutZipEntry{"input_v5/", ""})
	newRoot := func() string {
		root := filepath.Join(t.TempDir(), "engine")
		p := filepath.Join(root, ".venv", "Scripts", "python.exe")
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
		return root
	}
	install := func(root string, entries []cutoutZipEntry) error {
		raw := buildCutoutZip(t, entries)
		sum := sha256.Sum256(raw)
		return installCutoutArchive(root, raw, hex.EncodeToString(sum[:]), hashes)
	}

	bad := []string{"../evil.txt", "../../evil.txt", "v5_engine/../../evil.txt", "/evil.txt"}
	if runtime.GOOS == "windows" {
		bad = append(bad, `..\evil.txt`, `v5_engine\..\..\evil.txt`, "C:/evil.txt", `\\server\share\evil.txt`)
	}
	for _, name := range bad {
		root := newRoot()
		if e := install(root, append(append([]cutoutZipEntry{}, good...), cutoutZipEntry{name, "evil"})); e == nil {
			t.Fatalf("archive with entry %q accepted", name)
		}
		if _, e := os.Stat(filepath.Join(filepath.Dir(root), "evil.txt")); !os.IsNotExist(e) {
			t.Fatalf("entry %q written outside the engine root", name)
		}
		if _, e := os.Stat(filepath.Join(root, "launch_v5.py")); !os.IsNotExist(e) {
			t.Fatalf("archive with entry %q partly installed", name)
		}
	}

	root := newRoot()
	if e := install(root, good); e != nil {
		t.Fatal(e)
	}
	for _, rel := range cutoutFixtureFiles[1:] {
		b, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if e != nil || string(b) != "fixture "+rel {
			t.Fatalf("%s not installed inside the engine root", rel)
		}
	}
	if _, e := os.Stat(filepath.Join(root, "README_V5.txt")); !os.IsNotExist(e) {
		t.Fatal("unexpected archive entry extracted")
	}
}

// Opt-in, read-only check against the engine on this PC: discovery and source hashes are checked
// in place, and the official ZIP is installed only into a temporary folder.
func TestCutoutPreviewLocalEngine(t *testing.T) {
	if os.Getenv("CLIPCATCH_CUTOUT_LOCAL_ENGINE") != "1" {
		t.Skip("local V5 engine check is opt-in")
	}
	profile := t.TempDir()
	root := resolveCutoutRoot(profile, "")
	if root == "" {
		t.Fatal("local V5 engine not discovered")
	}
	if resolveCutoutRoot(profile, root) != root || resolveCutoutBase(profile, root) != root {
		t.Fatal("discovered engine rejected when requested explicitly")
	}
	if e := verifyCutoutSources(root); e != nil {
		t.Fatal(e)
	}
	if !hasCutoutPrimary(root) {
		t.Fatal("BEN3/BiRefNet model missing")
	}
	t.Logf("engine root: %s", root)
	home, _ := os.UserHomeDir()
	raw, e := os.ReadFile(filepath.Join(home, "Downloads", "ClipCatch_cutout_v5_full.zip"))
	if e != nil {
		t.Log("official V5 ZIP not present; skipped archive install")
		return
	}
	tmp := t.TempDir()
	p := filepath.Join(tmp, ".venv", "Scripts", "python.exe")
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = cutoutArchiveInstall(tmp, raw); e != nil {
		t.Fatalf("official V5 ZIP rejected: %v", e)
	}
}
