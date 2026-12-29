"""Opens photos that are too big for the engine by making them smaller first.

The V5 engine refuses photos over 20 megapixels, although cameras and phones often make larger ones. Here such
a photo is shrunk to just under that size while it is opened. JPEG files are read at a half or a quarter of
their size where that is enough, so the full photo never has to fit into memory. The other photos are opened by
the engine itself, exactly as before.
"""
import io
import math

from PIL import Image

LARGEST = 200_000_000  # Pixels. The largest phone photos have just under 200 megapixels.
LARGEST_FILE = 120 * 1024 ** 2  # The same limit as in cutout_native.go and cutout-workspace.js.
# How the EXIF orientation is undone, as in PIL's exif_transpose.
TURN = {2: 'FLIP_LEFT_RIGHT', 3: 'ROTATE_180', 4: 'FLIP_TOP_BOTTOM', 5: 'TRANSPOSE', 6: 'ROTATE_270',
        7: 'TRANSVERSE', 8: 'ROTATE_90'}  # 5 to 8 also swap width and height.


def _usual_colours(im):
    """The colours in sRGB. The finished PNG names no colour profile, so with another one it would look pale."""
    icc = im.info.get('icc_profile')
    if not icc or im.mode not in ('RGB', 'RGBA', 'CMYK'):
        return im
    try:
        from PIL import ImageCms
        profile = ImageCms.ImageCmsProfile(io.BytesIO(icc))
        if 'srgb' in ImageCms.getProfileDescription(profile).lower():
            return im
        return ImageCms.profileToProfile(im, profile, ImageCms.createProfile('sRGB'),
                                         outputMode='RGBA' if im.mode == 'RGBA' else 'RGB',
                                         renderingIntent=ImageCms.Intent.RELATIVE_COLORIMETRIC,
                                         flags=ImageCms.Flags.BLACKPOINTCOMPENSATION)
    except Exception as e:
        print(f'Colour profile ignored: {e}', flush=True)
        return im


def shrink_photo(im, limit):
    """The opened photo im as RGBA with at most `limit` pixels, turned upright. info['shrunk_from'] tells the
    upright size it had."""
    w, h = im.size
    for part in (8, 4, 2):
        if w * h / part ** 2 >= .85 * limit:
            im.draft(None, (w // part, h // part))  # Only JPEG files can do this, others ignore it.
            break
    im.load()
    turn = im.getexif().get(0x0112)  # Known only now: PIL has already turned a TIFF file itself.
    if im.mode not in ('RGB', 'L', 'CMYK', 'RGBA'):
        im = im.convert('RGBA')
    if im.width * im.height > limit:
        f = math.sqrt(limit / (w * h))
        im = im.resize((max(1, int(w * f)), max(1, int(h * f))), Image.Resampling.LANCZOS)
    im = _usual_colours(im)
    if turn in TURN:
        im = im.transpose(Image.Transpose[TURN[turn]])
        w, h = (h, w) if turn >= 5 else (w, h)
    im = im.convert('RGBA')
    im.info.pop('exif', None)
    im.info['shrunk_from'] = (w, h)
    return im


def install_large_photos():
    """Adds the step to the unchanged V5 engine inside this process only."""
    import cutout_v3 as v3
    decode_image, load = v3.decode_image, v3.Editor.load

    def decode(data):
        try:
            with Image.open(io.BytesIO(data)) as im:
                pixels = im.width * im.height
                if pixels > LARGEST:
                    raise ValueError(f'사진이 너무 큽니다 ({im.width:,} × {im.height:,}). 2억 화소(200MP) 이하로 줄여서 넣어 주세요.')
                if pixels > v3.MAX_PIXELS:
                    return shrink_photo(im, v3.MAX_PIXELS)
        except MemoryError:
            raise ValueError('메모리가 부족해서 큰 사진을 열지 못했습니다. 다른 프로그램을 닫고 다시 넣어 주세요.') from None
        return decode_image(data)

    def load_photo(self, name, data):
        out = load(self, name, data)
        if 'shrunk_from' in self.original.info:
            out['shrunkFrom'] = list(self.original.info['shrunk_from'])
        return out

    # The check above comes before any pixel is read, so PIL's own limit (179 megapixels) is not needed.
    Image.MAX_IMAGE_PIXELS = None
    v3.MAX_BYTES = LARGEST_FILE
    v3.decode_image, v3.Editor.load = decode, load_photo
