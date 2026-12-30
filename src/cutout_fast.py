"""Launcher for the unchanged V5 cutout engine: on an NVIDIA graphics card, or with --cpu on the processor.

ClipCatch embeds this file and feeds it to the GPU Python runtime on stdin. The V5
sources and models are never modified: only onnxruntime.InferenceSession is replaced
inside this process. On the graphics card every model stays loaded.
Exit code 3 means "no usable NVIDIA GPU"; ClipCatch then starts the engine on the processor.
"""
import argparse, os, sys, threading, time
from pathlib import Path

NO_GPU = 3
# Lighter files of the same models, best first; the engine's own file is used when none is there.
# fp16: half precision, which gives the same cutout. BEN3 does not, so it stays in full precision.
# rows, heads: the largest steps run in smaller parts, so they need much less graphics memory. Without that, other
# programs on the card (a design tool, a browser) made a model run out of memory and take ten times as long.
LIGHT = {'ben3': ['ben3_heads.onnx'], 'vit': ['vit_fp16.onnx'], 'bire': ['bire_fp16_rows.onnx', 'bire_fp16.onnx']}
# Most graphics memory a file may take, in MB. Measured need: 1700-2000.
MEMORY = {'ben3_heads.onnx': 2200, 'vit_fp16.onnx': 2200, 'bire_fp16_rows.onnx': 2300}
MODELS = {
    'dec': 'cache/v3/sam_mask_decoder_multi.onnx',
    'ben3': 'cache/v2/ben3.onnx',
    'enc': 'cache/v3/mobile_sam_image_encoder.onnx',
    'vit': 'cache/v2/vitmatte-small-distinctions-646.onnx',
    'bire': 'cache/birefnet/BiRefNet-matting-epoch_100.onnx',
}


def kind(path):
    name = Path(path).name
    return next((k for k, rel in MODELS.items() if Path(rel).name == name), None)


class Sessions:
    """Creates each model once, on the GPU, and hands the same session back afterwards."""

    def __init__(self, ort, np, light_dir):
        self.ort, self.np, self.light_dir = ort, np, light_dir
        self.real = ort.InferenceSession
        self.cache, self.locks = {}, {k: threading.Lock() for k in MODELS}

    def options(self):
        # Same options as the V5 engine.
        o = self.ort.SessionOptions()
        o.intra_op_num_threads = max(1, min(4, (os.cpu_count() or 4) - 1))
        o.inter_op_num_threads = 1
        o.execution_mode = self.ort.ExecutionMode.ORT_SEQUENTIAL
        o.enable_cpu_mem_arena = False
        o.enable_mem_pattern = False
        return o

    def gpu(self, path, k, limit=True):
        opt = {'cudnn_conv_algo_search': 'HEURISTIC'}
        if limit and Path(path).name in MEMORY:
            opt['gpu_mem_limit'] = str(MEMORY[Path(path).name] << 20)
        if k == 'ben3':
            opt['use_tf32'] = '0'  # Reduced precision changed the selected object in one test photo.
        s = self.real(str(path), sess_options=self.options(),
                      providers=[('CUDAExecutionProvider', opt), 'CPUExecutionProvider'])
        if s.get_providers()[0] != 'CUDAExecutionProvider':
            raise RuntimeError('CUDA provider unavailable')
        return s

    def create(self, path, k, limit=True):
        for light in (self.light_dir / name for name in LIGHT.get(k, ())):
            if not light.is_file():
                continue
            try:
                return self.gpu(light, k, limit)
            except Exception as e:
                print(f'{light.name} skipped: {e}', flush=True)
        return self.gpu(path, k)

    def get(self, path, sess_options=None, providers=None, **kw):
        k = kind(path)
        if k is None:
            return self.real(path, sess_options=sess_options, providers=providers, **kw)
        with self.locks[k]:
            if k not in self.cache:
                try:
                    s = self.create(path, k)
                except Exception as e:
                    print(f'GPU {k} unavailable, using CPU: {e}', flush=True)
                    return self.real(path, sess_options=sess_options, providers=providers, **kw)
                self.cache[k] = Shared(self, s, str(path), k)
            return self.cache[k]

    def warm(self, root):
        start = time.perf_counter()
        for k, rel in MODELS.items():
            path = root / rel
            if not path.is_file():
                continue
            try:
                s = self.get(path)
                if k in ('ben3', 'vit', 'bire') and isinstance(s, Shared):
                    i = s.get_inputs()[0]
                    dtype = self.np.float16 if 'float16' in i.type else self.np.float32
                    s.run(None, {i.name: self.np.zeros([d if isinstance(d, int) else 1 for d in i.shape], dtype)})
                elif k == 'enc' and isinstance(s, Shared):
                    s.run(None, {s.get_inputs()[0].name: self.np.zeros((1024, 1024, 3), self.np.float32)})
            except Exception as e:
                print(f'GPU warm-up {k}: {e}', flush=True)
        print(f'GPU ready {time.perf_counter() - start:.1f}s', flush=True)


class Shared:
    """Session proxy: frees temporary GPU memory after each run. A failed run is repeated without the memory
    limit, and after that on the CPU."""

    def __init__(self, owner, session, path, k):
        self.owner, self.session, self.path, self.k = owner, session, path, k
        self.lock = threading.Lock()

    def __getattr__(self, name):
        return getattr(self.session, name)

    def run(self, outputs, feeds, run_options=None):
        if run_options is None:
            run_options = self.owner.ort.RunOptions()
            run_options.add_run_config_entry('memory.enable_memory_arena_shrinkage', 'gpu:0')
        with self.lock:
            try:
                return self.session.run(outputs, feeds, run_options)
            except Exception as e:
                print(f'GPU {self.k} run failed, retrying: {e}', flush=True)
            try:
                self.session = self.owner.create(self.path, self.k, limit=False)
                return self.session.run(outputs, feeds, run_options)
            except Exception as e:
                print(f'GPU {self.k} failed again, using CPU: {e}', flush=True)
                cpu = self.owner.real(self.path, sess_options=self.owner.options(), providers=['CPUExecutionProvider'])
                return cpu.run(outputs, feeds)


def on_processor(ort):
    """The engine's own sessions, but on every real core: it asks for four threads only."""
    real = ort.InferenceSession

    def create(path, sess_options=None, **kw):
        if sess_options is not None:
            sess_options.intra_op_num_threads = 0  # onnxruntime then takes one thread for each real core.
        return real(path, sess_options=sess_options, **kw)

    return create


def check_models(root):
    """The engine's own file check, done while the first photo is still being chosen. It remembers the result."""
    import cutout_v3 as v3
    import cutout_v3_support as v2
    import cutout_v4 as v4
    files = [('v2', *x) for x in v2.SPECS.values()] + [('v3', *x) for x in v3.SAM_FILES.values()]
    for folder, name, digest in files + [('birefnet', v4.BIRE_NAME, v4.BIRE_HASH)]:
        try:
            v4.local_model(root / 'cache' / folder / name, digest)
        except Exception as e:
            print(f'Model check {name}: {e}', flush=True)


def close_with(parent):
    """Ends this engine when ClipCatch is gone, also after a crash: it would keep gigabytes of memory."""
    import ctypes
    kernel = ctypes.WinDLL('kernel32', use_last_error=True)
    kernel.OpenProcess.restype = ctypes.c_void_p
    kernel.WaitForSingleObject.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
    handle = kernel.OpenProcess(0x00100000, False, parent)  # SYNCHRONIZE
    if handle and kernel.WaitForSingleObject(handle, 0xFFFFFFFF) == 0:
        os._exit(0)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--engine-root', required=True)
    ap.add_argument('--half-models', default='')
    ap.add_argument('--cpu', action='store_true')
    ap.add_argument('--check', action='store_true')
    ap.add_argument('--parent', type=int)
    a = ap.parse_args()
    if a.parent:
        threading.Thread(target=close_with, args=(a.parent,), daemon=True).start()
    root = Path(a.engine_root).resolve()
    try:
        import numpy as np
        import onnxruntime as ort
        ort.set_default_logger_severity(3)
        if not a.cpu:
            ort.preload_dlls()
            sessions = Sessions(ort, np, Path(a.half_models).resolve())
            sessions.gpu(root / MODELS['dec'], 'dec')  # Smallest model: fails fast without a usable GPU.
            if a.check:  # End of the installation: the very first run takes much longer than any later one.
                sessions.warm(root)
                return 0
    except Exception as e:
        print(f'Engine unavailable: {e}', flush=True)
        return NO_GPU
    ort.InferenceSession = on_processor(ort) if a.cpu else sessions.get
    sys.path.insert(0, str(root))
    import launch_v5
    # From the other cutout_*.py files, which ClipCatch sends in front of this file.
    for install in ('install_large_photos', 'install_faster_steps', 'install_straight_edges', 'install_mirror_floor',
                    'install_pale_parts', 'install_second_opinion'):
        try:
            globals()[install]()
        except Exception as e:
            print(f'{install} unavailable: {e}', flush=True)
    sys.argv = [str(root / 'launch_v5.py'), '--no-browser']
    if not a.cpu:
        threading.Thread(target=sessions.warm, args=(root,), daemon=True).start()
    threading.Thread(target=check_models, args=(root,), daemon=True).start()
    return launch_v5.main()


if __name__ == '__main__':
    sys.exit(main())
