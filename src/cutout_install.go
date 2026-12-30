package main

import (
	"archive/zip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Installs the background removal engine on a PC that does not have it. Every file comes straight from its official
// publisher and must match the size and SHA-256 below; see docs/CUTOUT_ENGINE.md for the sources and licences.
// Layout of cutoutHome(): engine\ (V5 and its models), runtime\ (Python), installed.json, download\ (while installing).

// cutoutEngineVersion goes up when the list below changes. A PC with another version is offered the installation again.
const cutoutEngineVersion = 1

type cutoutPart struct {
	name, use string // use: "gpu", "cpu" or "" for both
	size      int64
	sha, url  string
}

const (
	pypi  = "https://files.pythonhosted.org/packages/"
	rembg = "https://github.com/danielgatis/rembg/releases/download/v0.0.0/"
	sam   = "https://huggingface.co/Acly/MobileSAM/resolve/0d3b403339b4674a82493d5e97964dd78089ddc8/"

	cutoutPythonZip = "python-3.12.10-embed-amd64.zip"
	cutoutMSVC      = "msvc_runtime-14.51.36231-cp312-cp312-win_amd64.whl"
)

// Largest first: the installer works on three at a time.
var cutoutParts = []cutoutPart{
	{"BiRefNet-matting-epoch_100.onnx", "", 972667742, "6065d27c615ea27308f5b88598dd8db116eb07436c7a323ca40d13b2866c309e", "https://github.com/ZhengPeng7/BiRefNet/releases/download/v1/BiRefNet-matting-epoch_100.onnx"},
	{"ben3.onnx", "", 434057333, "798ff57f5cd8eef08eb8475f663369644ace44af14e2f3f261146e2322379af2", rembg + "ben3.onnx"},
	{"nvidia_cudnn_cu13-9.29.0.40-py3-none-win_amd64.whl", "gpu", 408467699, "62d58751d449331dd064c94935a8c89b39c8812b27c10b793e1c457f7a87b0c5", pypi + "72/1f/be49a32a69014d8fb1d11542928deb9bb23c187c8164a3b4d091d33986a4/nvidia_cudnn_cu13-9.29.0.40-py3-none-win_amd64.whl"},
	{"nvidia_cublas-13.11.0.59-py3-none-win_amd64.whl", "gpu", 382714188, "d588500dea1bbb55139862456cfb9d869c984ffd408a28f04351a47f19eec3b0", pypi + "a9/c8/1cffcc871945b15f841dc38b0667cc9c47581e355765f6a334e5718bdf5f/nvidia_cublas-13.11.0.59-py3-none-win_amd64.whl"},
	{"nvidia_cufft-12.5.0.65-py3-none-win_amd64.whl", "gpu", 165610015, "4c14de5c90208d5d50c1e2edaa2be6777d9bc7938974a55add94606c0ce20ef7", pypi + "29/cc/bcf51cdb1086e551c63af58ec0cd2d2bdf97c1e7319f7f751ef7cd028375/nvidia_cufft-12.5.0.65-py3-none-win_amd64.whl"},
	{"onnxruntime_gpu-1.32.0-cp312-cp312-win_amd64.whl", "gpu", 157765830, "d8bc5d7668872889d605c1e7253581e021db7dea41a142ad2ab78d6d96f3f289", pypi + "ee/3b/6ce3c2548db5f8f3e639373640fa7f7fcdbcbce7b754971c0b293ab105b5/onnxruntime_gpu-1.32.0-cp312-cp312-win_amd64.whl"},
	{"vitmatte-small-distinctions-646.onnx", "", 114423212, "d232841ac9d9657df3e62f6c92ed425ee25df18d337245cd8b903fc1ba183631", rembg + "vitmatte-small-distinctions-646.onnx"},
	{"nvidia_cuda_nvrtc-13.5.79-py3-none-win_amd64.whl", "gpu", 50215425, "2c0103d6359b7e4cc772545e61cc0e0c7eb2cc5c20065bd6439293f20eea969f", pypi + "9c/ee/fe8d7ad2c5b1622f468679ac61f2d45e046c93e9c53db5a22e8049ce1a02/nvidia_cuda_nvrtc-13.5.79-py3-none-win_amd64.whl"},
	{"opencv_python_headless-5.1.0.95-cp37-abi3-win_amd64.whl", "", 47789463, "2fd11ce2e88feb28869ad5762a31546ce0062e7c55c130c425ccd3918a19e4fa", pypi + "26/d1/a52c8d8e1cecf86725930170dfba1c7c1f59674ac8f131e96583aa41433d/opencv_python_headless-5.1.0.95-cp37-abi3-win_amd64.whl"},
	{"nvidia_nvjitlink-13.5.79-py3-none-win_amd64.whl", "gpu", 42267627, "999db16f69b485ca0ce1c81fbdd28a308137662d8f6585790ab75b49510c83b8", pypi + "8c/e0/386cbba6ed9cf24475c44c4e85275c5e3c07fdc7a398c5dc6468cacadb39/nvidia_nvjitlink-13.5.79-py3-none-win_amd64.whl"},
	{"mobile_sam_image_encoder.onnx", "", 28157093, "580f5fb648ea1062c0aabc26217aed56921985f03f0cbbd852bba81d760cc749", sam + "mobile_sam_image_encoder.onnx"},
	{"onnxruntime-1.32.0-cp312-cp312-win_amd64.whl", "cpu", 16698767, "efe7456952c243a05a53d5b8732953625144642c2f3989094277f6217f0c0c40", pypi + "a9/3e/27039badc39a1b01628b6b40b1ff1bf4a886e6dfb2f311c483606b7c86f7/onnxruntime-1.32.0-cp312-cp312-win_amd64.whl"},
	{"sam_mask_decoder_multi.onnx", "", 16496559, "8976b90a87ba50a6a72217a5ff994f7d25ce16f2229fcc1ed259e1294c622ffe", sam + "sam_mask_decoder_multi.onnx"},
	{"numpy-2.5.5-cp312-cp312-win_amd64.whl", "", 12580189, "919eb420662b0b4ba34889df503f3d5329775b0c1d5f7e5f5af4fba8315b1e30", pypi + "d1/71/b1ce51834c21020d189332979d38ba7350eb6cd7ca8c8ec424a663b0ca6f/numpy-2.5.5-cp312-cp312-win_amd64.whl"},
	{cutoutPythonZip, "", 11133606, "4acbed6dd1c744b0376e3b1cf57ce906f9dc9e95e68824584c8099a63025a3c3", "https://www.python.org/ftp/python/3.12.10/" + cutoutPythonZip},
	{"onnx-1.23.2-cp312-abi3-win_amd64.whl", "gpu", 7872489, "9b382ba898a7c142a0801d03cf04ecabced96c1543c7b643a86f0928143802de", pypi + "38/ce/102fd4a0b2a6d111a9c86745e084c4c68c0ee020eaa359a03a8d43e4646f/onnx-1.23.2-cp312-abi3-win_amd64.whl"},
	{"pillow-13.0.0-cp312-cp312-win_amd64.whl", "", 7272166, "ff3fe9eb621fbb9db4c4be33ab946f6bac5f98ab50ca8d3260503653656c961b", pypi + "ff/cd/73a79ecdc822076002eb24b5e1e4a530b0bb5310fcb6d239abbec877110b/pillow-13.0.0-cp312-cp312-win_amd64.whl"},
	{"nvidia_cuda_runtime-13.5.76-py3-none-win_amd64.whl", "gpu", 2799982, "424d690b162ede9cfca058fb9f48a195d34cd67a424040a75fceb467b5caf9c8", pypi + "37/8c/a1a67a5279c74ee8c81645b7525f20fe9a7470015d5af6c6a0146a9b6977/nvidia_cuda_runtime-13.5.76-py3-none-win_amd64.whl"},
	{cutoutMSVC, "", 2052033, "89f70d1a37bb64164cdb09d02dd82d6b1400e1310be2995b4ed5a9f23efe2222", pypi + "98/33/be9ef68901200813fc174a06758b4ae48ca4eb58fa783280dd879d5fd048/" + cutoutMSVC},
	{"protobuf-7.37.0-cp310-abi3-win_amd64.whl", "", 473735, "ede61b5c93df06bbb412067ea5b07cd150e1eddafe368a4434186947a4ae4522", pypi + "2d/4f/8f5e5c666de369b3eb8d4db6419425c7bbc7dd1ff8cddad21b0030960772/protobuf-7.37.0-cp310-abi3-win_amd64.whl"},
	{"ml_dtypes-0.7.0-cp312-cp312-win_amd64.whl", "gpu", 463335, "0b1d09c91aaa6f38052521d5377cecb1523f50d4aee7783183a955a6544b8ad6", pypi + "60/21/3ca0cb91c528d6250d356e62645d868dc3276cb701cc194a2ae40ca99a83/ml_dtypes-0.7.0-cp312-cp312-win_amd64.whl"},
	{"packaging-26.4-py3-none-any.whl", "", 140049, "81383611a09c1bc0b08b76e0fd5829d7c6824c65b27a6aee339da133f4233ea2", pypi + "ba/7b/5504f91c9c2733f693d7759e50ede5d27119d4da7e5836c46d3b5ff81d56/packaging-26.4-py3-none-any.whl"},
	{"onnxconverter_common-1.16.0-py2.py3-none-any.whl", "gpu", 89511, "df39ee96f17fff119dff10dd245467651b60b9e8a96020eb93402239794852f7", pypi + "4a/67/8dca1868a6e226f8d3f7d666cb6a48b79a60aad5267b16b24627cd8d9eb8/onnxconverter_common-1.16.0-py2.py3-none-any.whl"},
	{"typing_extensions-4.16.0-py3-none-any.whl", "gpu", 45571, "481caa481374e813c1b176ada14e97f1f67a4539ce9cfeb3f350d78d6370c2e8", pypi + "49/d3/b8441a820a491ddfc024b0b0cf0393375b75ea13866d9c66727e54c2fc80/typing_extensions-4.16.0-py3-none-any.whl"},
	{"flatbuffers-26.12.11-py3-none-any.whl", "", 30962, "d66fbef33012bcb895eed8254f91ced8c3d5ef4ed6019ae3fe96195edd53e6b3", pypi + "e6/7f/bcc7654037a71c703a330be75a85a76b0b548c8d0edbfe092a662d268724/flatbuffers-26.12.11-py3-none-any.whl"},
}

// The lighter graphics card models that cutout_convert.py makes on the PC itself.
var cutoutLightModels = map[string]string{
	"ben3_heads.onnx":     "ef16792039bda5d8f28e44e63ac87f08dbf370c1e313045f1cbb4ac37f255fb8",
	"bire_fp16_rows.onnx": "ada54ec59db78be203f060c6e3e507bd954da8c38beb5c0acfe22d2ce882ffd0",
	"vit_fp16.onnx":       "1a8d33cd5e940f715fc2eb2eb0e846042b0b1b2e17801dbfd56258eea5390d02",
}

// The unchanged V5 sources: the archive that cutoutArchiveSHA names.
//
//go:embed cutout_v5.zip
var cutoutV5Archive []byte

//go:embed cutout_convert.py
var cutoutConvertProgram string

// Room on the disk that an installation takes in the end, plus some spare.
const cutoutDiskGPU, cutoutDiskCPU = int64(6 << 30), int64(5 << 29)

type cutoutReceipt struct {
	Version int               `json:"version"`
	Ready   bool              `json:"ready"`
	GPU     bool              `json:"gpu"`
	Parts   map[string]string `json:"parts"` // finished parts and their SHA-256
}

var cutoutReceiptLock sync.Mutex // Windows does not replace a file that is being read.

func readCutoutReceipt() cutoutReceipt {
	cutoutReceiptLock.Lock()
	defer cutoutReceiptLock.Unlock()
	r := cutoutReceipt{}
	if b, e := os.ReadFile(filepath.Join(cutoutHome(), "installed.json")); e == nil && len(b) < 1<<20 {
		_ = json.Unmarshal(b, &r)
	}
	if r.Parts == nil {
		r.Parts = map[string]string{}
	}
	return r
}
func (r cutoutReceipt) save() error {
	b, e := json.MarshalIndent(r, "", " ")
	if e != nil {
		return e
	}
	p := filepath.Join(cutoutHome(), "installed.json")
	cutoutReceiptLock.Lock()
	defer cutoutReceiptLock.Unlock()
	if e = os.WriteFile(p+".part", b, 0600); e != nil {
		return e
	}
	return cutoutRename(p+".part", p)
}

// cutoutRename tries again for a while: antivirus programs hold a new file open for a moment.
func cutoutRename(from, to string) error {
	e := os.Rename(from, to)
	for i := 0; e != nil && i < 40; i++ {
		time.Sleep(250 * time.Millisecond)
		e = os.Rename(from, to)
	}
	return e
}

// cutoutInstalled returns the Python and the lighter models of an engine that ClipCatch installed itself.
func cutoutInstalled() (python, models string, gpu, ok bool) {
	home := cutoutHome()
	if home == "" {
		return
	}
	r := readCutoutReceipt()
	python, models = filepath.Join(home, "runtime", "python.exe"), filepath.Join(home, "runtime", "models")
	return python, models, r.GPU, r.Ready && r.Version == cutoutEngineVersion && cutoutFile(python)
}

// cutoutInstallable: the parts above are for 64-bit Windows only.
func cutoutInstallable() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && cutoutHome() != ""
}

type cutoutCard struct {
	Name   string `json:"name"`
	Driver string `json:"driver"`
	Usable bool   `json:"usable"` // CUDA 13 runs on it, with enough memory for the largest model
	Old    bool   `json:"old"`    // usable once the driver is updated
}

// parseCutoutCard reads "name, compute capability, driver, memory in MB" lines and picks the best card.
func parseCutoutCard(out string) cutoutCard {
	best := cutoutCard{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(line), ", ")
		if len(f) != 4 {
			continue
		}
		capability, e1 := strconv.ParseFloat(f[1], 64)
		major, e2 := strconv.Atoi(strings.SplitN(f[2], ".", 2)[0])
		memory, e3 := strconv.Atoi(f[3])
		c := cutoutCard{Name: f[0], Driver: f[2]}
		c.Usable = e1 == nil && e2 == nil && e3 == nil && capability >= 7.5 && memory >= 5500
		c.Old = c.Usable && major < 580
		if best.Name == "" || c.Usable && !best.Usable {
			best = c
		}
	}
	return best
}

var cutoutCardOnce = sync.OnceValue(func() cutoutCard {
	if os.Getenv("CLIPCATCH_CUTOUT_CPU") == "1" { // For support: leaves the graphics card alone.
		return cutoutCard{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, e := hiddenCommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe"),
		"--query-gpu=name,compute_cap,driver_version,memory.total", "--format=csv,noheader,nounits").Output()
	if e != nil {
		return cutoutCard{}
	}
	return parseCutoutCard(string(out))
})

type cutoutSetupSession struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	step   string
	fail   string
	total  int64
	got    map[string]int64
}

var cutoutSetup cutoutSetupSession

func (s *cutoutSetupSession) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancel != nil
}
func (s *cutoutSetupSession) state() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	done := int64(0)
	for _, n := range s.got {
		done += n
	}
	return map[string]any{"running": s.cancel != nil, "step": s.step, "error": s.fail, "done": done, "total": s.total}
}
func (s *cutoutSetupSession) say(step string) { s.mu.Lock(); s.step = step; s.mu.Unlock() }
func (s *cutoutSetupSession) count(name string, n int64) {
	s.mu.Lock()
	s.got[name] = n
	s.mu.Unlock()
}
func (s *cutoutSetupSession) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// begin starts the installation in the background. again: do not trust what is already unpacked.
func (s *cutoutSetupSession) begin(gpu, again bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.step, s.fail, s.total, s.got = cancel, "설치 준비", "", 0, map[string]int64{}
	for _, p := range cutoutParts {
		if p.use == "" || (p.use == "gpu") == gpu {
			s.total += p.size
		}
	}
	go func() {
		e := s.install(ctx, gpu, again)
		stopped := ctx.Err() != nil
		cancel()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel, s.step = nil, ""
		if stopped {
			s.fail = "설치를 멈췄습니다. 다시 시작하면 받은 곳부터 이어서 받습니다."
		} else if e != nil {
			s.fail = e.Error()
			log.Println("Cutout engine installation:", e)
		}
	}()
	return true
}

func (s *cutoutSetupSession) install(ctx context.Context, gpu, again bool) error {
	home := cutoutHome()
	if e := os.MkdirAll(filepath.Join(home, "download"), 0700); e != nil {
		return cutoutDiskError(e)
	}
	receipt := readCutoutReceipt()
	receipt.Version, receipt.Ready, receipt.GPU = cutoutEngineVersion, false, gpu
	if again {
		receipt.Parts = map[string]string{}
	}
	var parts []cutoutPart
	need := cutoutDiskCPU
	if gpu {
		need = cutoutDiskGPU
	}
	for _, p := range cutoutParts {
		if p.use != "" && (p.use == "gpu") != gpu {
			continue
		}
		if receipt.Parts[p.name] == p.sha {
			need -= p.size
			s.count(p.name, p.size)
			continue
		}
		if m := cutoutModelFile(home, p.name); m != "" && cutoutSize(m) == p.size {
			need -= p.size
		}
		parts = append(parts, p)
	}
	if free, ok := cutoutFreeDisk(home); ok && free < need {
		return fmt.Errorf("디스크 공간이 부족합니다. %.1fGB가 필요한데 %.1fGB만 남아 있습니다. 공간을 비운 뒤 다시 시도해 주세요.", float64(need)/1e9, float64(free)/1e9)
	}
	if e := receipt.save(); e != nil {
		return cutoutDiskError(e)
	}
	s.say("내려받는 중")
	work, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed error
	queue := make(chan cutoutPart, len(parts))
	for _, p := range parts {
		queue <- p
	}
	close(queue)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range queue {
				if work.Err() != nil {
					return
				}
				e := s.place(work, home, p)
				mu.Lock()
				if e == nil {
					receipt.Parts[p.name] = p.sha
					e = receipt.save()
				}
				if e != nil && failed == nil {
					failed = e
					stop()
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if failed != nil {
		return failed
	}
	s.say("엔진 파일 확인 중")
	engine, run := filepath.Join(home, "engine"), filepath.Join(home, "runtime")
	sources, e := cutoutArchivePayloads(cutoutV5Archive, cutoutSourceHashes)
	if e != nil {
		return e
	}
	for rel, data := range sources {
		p, ok := cutoutPath(engine, rel)
		if !ok {
			return errors.New("V5 설치 경로 오류")
		}
		if e = os.MkdirAll(filepath.Dir(p), 0700); e == nil {
			e = os.WriteFile(p, data, 0600)
		}
		if e != nil {
			return cutoutDiskError(e)
		}
	}
	if e = os.WriteFile(filepath.Join(run, "python312._pth"), []byte("python312.zip\r\n.\r\nLib\\site-packages\r\n"), 0600); e != nil {
		return cutoutDiskError(e)
	}
	python, models := filepath.Join(run, "python.exe"), filepath.Join(run, "models")
	// Antivirus programs and missing system files show up here, not at the first photo.
	check := hiddenCommandContext(ctx, python, "-I", "-X", "utf8", "-B", "-c", "import onnxruntime, cv2, numpy, PIL.Image")
	if out, e := check.CombinedOutput(); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("Cutout engine check: %v\n%s", e, out)
		receipt.Parts = map[string]string{} // The next try unpacks everything again.
		_ = receipt.save()
		return errors.New("설치한 엔진이 이 PC에서 실행되지 않습니다. 백신이 막았다면 허용한 뒤 다시 시도해 주세요.")
	}
	if gpu && !cutoutLightReady(models) {
		s.say("그래픽카드용으로 준비하는 중")
		cmd := hiddenCommandContext(ctx, python, "-I", "-X", "utf8", "-B", "-", engine, models)
		cmd.Stdin = strings.NewReader(cutoutConvertProgram)
		out, e := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !cutoutLightReady(models) {
			// The engine also runs with its own files; it only needs more graphics memory.
			log.Printf("Cutout light models: %v\n%s", e, out)
			_ = os.RemoveAll(models)
		}
	}
	if gpu {
		s.say("엔진을 처음 실행하는 중")
		cmd := hiddenCommandContext(ctx, python, cutoutFastArgs(engine, "--half-models", models, "--check")...)
		cmd.Stdin = strings.NewReader(cutoutFastProgram())
		out, e := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Without a usable card, e.g. with an old driver, the engine runs on the processor.
		log.Printf("Cutout graphics card check: %v\n%s", e, out)
	}
	receipt.Ready = true
	if e = receipt.save(); e != nil {
		return cutoutDiskError(e)
	}
	_ = os.RemoveAll(filepath.Join(home, "download"))
	return nil
}

func cutoutLightReady(models string) bool {
	for name, want := range cutoutLightModels {
		if got, e := sha256File(filepath.Join(models, name)); e != nil || got != want {
			return false
		}
	}
	return true
}

func cutoutDiskError(e error) error {
	return fmt.Errorf("엔진 파일을 저장하지 못했습니다. 디스크 공간과 백신 차단 여부를 확인해 주세요. (%v)", e)
}

// cutoutModelFile returns the place of a model in the engine, "" for the other parts.
func cutoutModelFile(home, name string) string {
	for _, rel := range cutoutModelPaths {
		if filepath.Base(rel) == name {
			return filepath.Join(home, "engine", filepath.FromSlash(rel))
		}
	}
	return ""
}

// place downloads one part and puts it where it belongs.
func (s *cutoutSetupSession) place(ctx context.Context, home string, p cutoutPart) error {
	if dst := cutoutModelFile(home, p.name); dst != "" {
		if got, e := sha256File(dst); e == nil && got == p.sha {
			s.count(p.name, p.size)
			return nil
		}
		file, e := s.fetch(ctx, home, p)
		if e != nil {
			return e
		}
		if e = os.MkdirAll(filepath.Dir(dst), 0700); e == nil {
			e = cutoutRename(file, dst)
		}
		if e != nil {
			return cutoutDiskError(e)
		}
		return nil
	}
	file, e := s.fetch(ctx, home, p)
	if e != nil {
		return e
	}
	if e = unpackCutoutPart(ctx, file, p.name, filepath.Join(home, "runtime")); e != nil {
		return e
	}
	_ = os.Remove(file)
	return nil
}

// unpackCutoutPart puts the files of a verified archive below the Python folder.
func unpackCutoutPart(ctx context.Context, file, name, run string) error {
	z, e := zip.OpenReader(file)
	if e != nil {
		return cutoutDiskError(e)
	}
	defer z.Close()
	for _, f := range z.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !safeCutoutEntry(f.Name) {
			return errors.New("엔진 압축 파일에 허용되지 않는 경로가 있습니다.")
		}
		rel := "Lib/site-packages/" + f.Name
		switch name {
		case cutoutPythonZip:
			rel = f.Name
			if strings.HasPrefix(rel, "vcruntime140") {
				continue // The newer one comes with the other Visual C++ files.
			}
		case cutoutMSVC:
			// Next to python.exe, so it also works on a PC without the Visual C++ package.
			if !strings.Contains(f.Name, "/data/Scripts/") {
				continue
			}
			rel = filepath.Base(f.Name)
		}
		if !f.Mode().IsRegular() {
			continue
		}
		dst, ok := cutoutPath(run, rel)
		if !ok {
			return errors.New("엔진 압축 파일에 허용되지 않는 경로가 있습니다.")
		}
		if e = writeCutoutEntry(f, dst); e != nil {
			return cutoutDiskError(e)
		}
	}
	return nil
}
func writeCutoutEntry(f *zip.File, dst string) error {
	if e := os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
		return e
	}
	in, e := f.Open()
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.Create(dst)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	return errors.Join(e, out.Close())
}

var cutoutDownloads = &http.Client{
	Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 40 * time.Second, TLSHandshakeTimeout: 20 * time.Second},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" {
			return errors.New("허용되지 않은 다운로드 주소입니다.")
		}
		return nil
	},
}
var cutoutRetryWait = 2 * time.Second

// fetch downloads p into the download folder, goes on where an earlier try stopped, and checks size and hash.
func (s *cutoutSetupSession) fetch(ctx context.Context, home string, p cutoutPart) (string, error) {
	file := filepath.Join(home, "download", p.name)
	bad := 0
	for idle := 0; ; {
		before := cutoutSize(file)
		if before > p.size {
			before = 0
			_ = os.Remove(file)
		}
		s.count(p.name, before)
		var e error
		if before < p.size {
			e = s.fetchRest(ctx, file, p, before)
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if e == nil && cutoutSize(file) == p.size {
			if got, he := sha256File(file); he == nil && got == p.sha {
				return file, nil
			}
			_ = os.Remove(file)
			if bad++; bad > 1 {
				return "", fmt.Errorf("내려받은 파일이 원본과 다릅니다: %s. 잠시 뒤 다시 시도해 주세요.", p.name)
			}
			continue
		}
		var full *os.PathError
		if errors.As(e, &full) {
			return "", cutoutDiskError(e)
		}
		if cutoutSize(file) > before {
			idle = 0
		}
		if idle++; idle > 5 {
			log.Println("Cutout engine download:", p.name, e)
			return "", errors.New("인터넷 연결이 끊겨 설치를 멈췄습니다. 다시 시도하면 받은 곳부터 이어서 받습니다.")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(idle) * cutoutRetryWait):
		}
	}
}
func cutoutSize(file string) int64 {
	if st, e := os.Stat(file); e == nil {
		return st.Size()
	}
	return 0
}
func (s *cutoutSetupSession) fetchRest(ctx context.Context, file string, p cutoutPart, from int64) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", p.url, nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "ClipCatch/"+appVersion)
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if from > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	resp, e := cutoutDownloads.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 206 && strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", from)):
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	case resp.StatusCode == 200:
		from = 0
	default:
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	out, e := os.OpenFile(file, flags, 0600)
	if e != nil {
		return e
	}
	defer out.Close()
	// A connection that delivers nothing for a minute is given up; fetch then goes on with a new one.
	quiet := time.AfterFunc(time.Minute, cancel)
	defer quiet.Stop()
	buf := make([]byte, 1<<20)
	for {
		n, re := resp.Body.Read(buf)
		if n > 0 {
			quiet.Reset(time.Minute)
			if from += int64(n); from > p.size {
				return errors.New("파일이 예상보다 큽니다.")
			}
			if _, e = out.Write(buf[:n]); e != nil {
				return e
			}
			s.count(p.name, from)
		}
		if re == io.EOF {
			return nil
		}
		if re != nil {
			return re
		}
	}
}

// cutoutOffer describes the installation to the page of a PC without the engine.
func cutoutOffer() map[string]any {
	card, down, disk := cutoutCardOnce(), int64(0), cutoutDiskCPU
	if card.Usable {
		disk = cutoutDiskGPU
	}
	for _, p := range cutoutParts {
		if p.use == "" || (p.use == "gpu") == card.Usable {
			down += p.size
		}
	}
	return map[string]any{"card": card, "download": down, "disk": disk, "memory": cutoutMemory()}
}
func (a *App) cutoutSetupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/cutout-preview/setup", func(w http.ResponseWriter, r *http.Request) {
		if !cutoutLocalRequest(w, r) {
			return
		}
		if !cutoutInstallable() {
			writeError(w, 409, "이 PC에는 배경 제거 엔진을 설치할 수 없습니다.")
			return
		}
		if !cutoutPreview.opMu.TryLock() {
			writeError(w, 409, "진행 중인 배경 제거 작업을 마쳐 주세요.")
			return
		}
		defer cutoutPreview.opMu.Unlock()
		if cutoutPreview.active.Load() {
			writeError(w, 409, "배경 제거 작업을 종료한 뒤 설치해 주세요.")
			return
		}
		card := cutoutCardOnce() // Asks the driver, so not under the lock below.
		a.mu.Lock()
		blocked := a.newWorkBlockedLocked()
		if !blocked {
			// Installing again although it was complete means that something is broken.
			r := readCutoutReceipt()
			cutoutSetup.begin(card.Usable, r.Ready && r.Version == cutoutEngineVersion)
		}
		a.mu.Unlock()
		if blocked {
			writeError(w, 409, "업데이트 또는 종료 중에는 설치를 시작할 수 없습니다.")
			return
		}
		writeJSON(w, 200, cutoutSetup.state())
	})
	mux.HandleFunc("POST /api/cutout-preview/setup-stop", func(w http.ResponseWriter, r *http.Request) {
		if !cutoutLocalRequest(w, r) {
			return
		}
		cutoutSetup.stop()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
