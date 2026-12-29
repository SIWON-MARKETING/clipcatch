"""Faster versions of a few V5 steps that give exactly the same pixels.

The V5 engine works out colours and edges for every pixel of the photo, although only the
narrow outline is used, and shrinks the same mask many times over. These versions compute
only what is used. install_faster_steps replaces them inside this process; no V5 file changes.
"""
import threading
import cv2
import numpy as np
from PIL import Image


def spread_points(allowed, weight, n, avoid=()):
    """cutout_v4.spread_points, computed only where a point may be placed."""
    h, w = allowed.shape
    size, sep, out = max(w, h), max(5, .055 * max(w, h)), []
    yy, xx = np.nonzero(allowed)
    weight = weight[yy, xx]
    fy, fx = yy.astype(np.float32), xx.astype(np.float32)
    space = np.full(len(yy), size, np.float32)
    for x, y in avoid:
        space = np.minimum(space, np.hypot(fx - x, fy - y))
    for _ in range(n):
        if not len(yy):
            break
        score = weight * np.power(space / size, .85)
        i = int(np.argmax(score))
        if score[i] <= .005:
            break
        x, y = xx[i], yy[i]  # Kept as numpy integers: like in the original, distances then get double precision.
        out.append((int(x), int(y)))
        space = np.minimum(space, np.hypot(fx - x, fy - y))
        keep = space > sep
        yy, xx, fy, fx, space, weight = yy[keep], xx[keep], fy[keep], fx[keep], space[keep], weight[keep]
    return out


class MaskCache:
    """cutout_v4.array_mask that remembers the last few shrunk masks. Callers only read them."""

    def __init__(self, original, keep=24):
        self.original, self.keep, self.items, self.lock = original, keep, [], threading.Lock()

    def clear(self):
        with self.lock:
            self.items = []

    def __call__(self, mask, size):
        size = tuple(size)
        with self.lock:
            for m, s, a in self.items:
                if m is mask and s == size:
                    return a
        a = self.original(mask, size)
        a.flags.writeable = False
        with self.lock:
            self.items = self.items[-self.keep:] + [(mask, size, a)]
        return a


def nearest(seed, at):
    """For the pixels `at` (flat positions): distance to the nearest seed pixel and that pixel's position."""
    dist, lab = cv2.distanceTransformWithLabels((~seed).astype(np.uint8), cv2.DIST_L2, 5, labelType=cv2.DIST_LABEL_PIXEL)
    where = np.flatnonzero(seed)
    source = np.zeros(int(lab.max()) + 1, np.int64)
    source[lab.ravel()[where]] = where
    return dist.ravel()[at], source[lab.ravel()[at]]


def make_edge_clean(v2):
    original = v2.edge_clean
    # What the original does to alpha values it does not recalculate.
    plain = np.arange(256, dtype=np.uint8).astype(np.float32) / 255.
    plain[plain < .015] = 0
    plain[plain > .99] = 1
    plain = v2.clip8(plain)

    def edge_clean(rgb, mask, refine_alpha=True):
        if max(rgb.size) > 2200:
            return original(rgb, mask, refine_alpha)
        a = v2.tidy_alpha(mask)
        src = np.asarray(rgb)
        r = max(1, round(max(a.shape) / 400))
        k = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1))
        rf = max(3, r * 3)
        kf = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * rf + 1, 2 * rf + 1))
        fg = cv2.erode((a >= 248).astype(np.uint8), kf, borderType=cv2.BORDER_CONSTANT, borderValue=1) > 0
        bg = cv2.erode((a <= 8).astype(np.uint8), k, borderType=cv2.BORDER_CONSTANT, borderValue=1) > 0
        if not fg.any() or not bg.any():
            return v2.rgba(rgb, a)
        # Every pixel outside this set keeps its colour, and its alpha follows the table above.
        at = np.flatnonzero((a > 3) & ((a < 252) | ~fg))
        new_a, out = plain[a], src.copy()
        if len(at):
            flat = src.reshape(-1, 3)
            colour = lambda i: flat[i].astype(np.float32) / 255.
            aq, im = a.ravel()[at], colour(at)
            df, f = nearest(fg, at)
            db, b = nearest(bg, at)
            F, B = colour(f), colour(b)
            D = F - B
            contrast = np.sum(D * D, axis=1)
            proj = np.clip(np.sum((im - B) * D, axis=1) / np.maximum(contrast, 1e-5), 0, 1)
            residual = np.sqrt(np.sum((im - (B + proj[:, None] * D)) ** 2, axis=1))
            credible = (contrast > .035) & (residual < .14) & (df < max(12, r * 12)) & (db < max(12, r * 12))
            unknown = (aq < 248) & credible
            unknown |= (aq >= 248) & ~fg.ravel()[at] & credible & (proj < .25) & (db < max(8, r * 5))
            af = aq.astype(np.float32) / 255.
            if refine_alpha:
                mix = np.clip((.14 - residual) / .14, 0, 1) * .75
                af[unknown] = af[unknown] * (1 - mix[unknown]) + proj[unknown] * mix[unknown]
            af[af < .015] = 0
            af[af > .99] = 1
            inv = np.clip((im - (1 - af[:, None]) * B) / np.maximum(af[:, None], .12), 0, 1)
            w = np.clip(af / .35, 0, 1)[:, None]
            edges = (af > 0) & (af < .985) & credible
            out.reshape(-1, 3)[at[edges]] = v2.clip8((inv * w + F * (1 - w))[edges])
            new_a.ravel()[at] = v2.clip8(af)
        return v2.rgba(Image.fromarray(out), new_a)

    return edge_clean


def make_guarded_edges(v2, v4, original):
    def guarded_edges(rgb, mask, alpha_cleanup=True):
        if not alpha_cleanup or max(rgb.size) > 2200:
            return original(rgb, mask, alpha_cleanup)
        corrected = v2.edge_clean(rgb, mask, refine_alpha=True)
        a = np.asarray(mask.convert('L'), np.uint8)
        proposal = np.asarray(corrected.getchannel('A'), np.uint8)
        b = a >= 128
        r = max(2, min(10, round(max(rgb.size) / 350)))
        edge = (v4.dt(b) + v4.dt(~b)) <= r
        src = np.asarray(rgb)
        at = np.flatnonzero(edge & (a > 0))
        p, aq = src.reshape(-1, 3)[at].astype(np.int16), a.ravel()[at].astype(np.int16)
        low, high = np.minimum(np.minimum(p[:, 0], p[:, 1]), p[:, 2]), np.maximum(np.maximum(p[:, 0], p[:, 1]), p[:, 2])
        allowed = ~((low > 210) & (high - low < 28))
        moved = np.clip(aq + np.clip(proposal.ravel()[at].astype(np.int16) - aq, -64, 40), 0, 255)
        new = a.copy()
        new.ravel()[at] = np.where(allowed, moved, aq).astype(np.uint8)
        nq = new.ravel()[at]
        at = at[(nq < 250) & (nq > 0)]
        col = src.copy()
        col.reshape(-1, 3)[at] = np.asarray(corrected.convert('RGB')).reshape(-1, 3)[at]
        return Image.fromarray(col).convert('RGBA'), Image.fromarray(new)

    return guarded_edges


def install_faster_steps():
    import io
    import cutout_v3 as v3
    import cutout_v3_support as v2
    import cutout_v4 as v4
    import v5_auto as v5
    import v5_policy as policy

    def bytes_png(im, limit=None):
        """Same pixels, written with less compression: the page is on this computer."""
        if limit:
            im = im.copy()
            im.thumbnail((limit, limit), Image.Resampling.LANCZOS)
        out = io.BytesIO()
        im.save(out, format='PNG', compress_level=1 if limit else 3)
        return out.getvalue()

    masks = MaskCache(v4.array_mask)
    run = v5.AutoEngine.run

    def fresh_run(self, *args, **kw):
        masks.clear()
        try:
            return run(self, *args, **kw)
        finally:
            masks.clear()

    v4.spread_points = spread_points
    v4.array_mask = v5.array_mask = masks
    v2.edge_clean = make_edge_clean(v2)
    policy.guarded_edges = make_guarded_edges(v2, v4, policy.guarded_edges)
    v3.bytes_png = bytes_png
    v5.AutoEngine.run = fresh_run
