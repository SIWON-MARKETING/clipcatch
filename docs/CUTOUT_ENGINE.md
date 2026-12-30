# Background removal engine

The `배경 제거` tab needs an engine that is too large for the executable. ClipCatch installs it on request into
`%USERPROFILE%\ClipCatch-Cutout` (`src/cutout_install.go`). Every file is downloaded by the user's PC directly from its
publisher and must match the pinned size and SHA-256. This repository and its releases do not contain the models or
the NVIDIA and Microsoft files. Photos never leave the PC.

| Part | Source | Licence |
|---|---|---|
| Python 3.12.10 (embeddable) | python.org | PSF |
| BiRefNet matting | github.com/ZhengPeng7/BiRefNet, release v1 | MIT |
| BEN3 (built on Meta DINOv3) | github.com/danielgatis/rembg, release v0.0.0; model by PramaLLC | MIT |
| ViTMatte small | github.com/danielgatis/rembg, release v0.0.0; model by hustvl | Apache-2.0 |
| MobileSAM | huggingface.co/Acly/MobileSAM | MIT (export), Apache-2.0 (model) |
| onnxruntime, onnxconverter-common | PyPI | MIT |
| numpy, Pillow, OpenCV, onnx, ml_dtypes, protobuf, flatbuffers, packaging, typing_extensions | PyPI | BSD, MIT-CMU, Apache-2.0, PSF |
| CUDA and cuDNN libraries (graphics card only) | PyPI, published by NVIDIA | NVIDIA proprietary (CUDA and cuDNN licence agreements) |
| Visual C++ runtime | PyPI `msvc-runtime` | Microsoft proprietary (redistributable) |

- `src/cutout_v5.zip` holds our own unchanged V5 engine sources. Its hash and the hash of every file are checked.
- With a usable NVIDIA card `src/cutout_convert.py` makes three lighter model files on the PC. Their hashes are pinned too.
  CUDA 13 needs a Turing card or newer (compute capability 7.5) and driver 580 or newer; the largest model needs a
  card with 6 GB. Any other PC runs the same steps on the processor.
- `CLIPCATCH_CUTOUT_CPU=1` ignores the graphics card. `CLIPCATCH_CUTOUT_ROOT` and `CLIPCATCH_CUTOUT_FAST` still select a
  folder set up by hand.
- When the list of parts changes, raise `cutoutEngineVersion`; unchanged parts are not downloaded again.
- Logs: `clipcatch.log` (installation) and `ClipCatch-Cutout\engine\v5_startup.log` (engine).
