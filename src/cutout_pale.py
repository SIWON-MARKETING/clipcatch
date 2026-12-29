"""Keeps white borders and other pale parts that look almost like the background.

The first model sees such parts well, because it knows what a card or a sticker is. The steps after it
compare colours, so they take a white border on a light background for background and tear it off.
Here the torn part comes back from the model. On a plain background the outline of a straight-sided
product is also drawn again from straight lines and round corners. Photos without such parts are not touched.
"""
import cv2
import numpy as np

try:
    _to_photo  # ClipCatch joins these files into one program.
except NameError:
    from cutout_edges import _cross, _line_fit, _to_photo


def _disk(r):
    r = max(1, int(round(r)))
    return cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1))


def _torn(src, ref, alpha):
    """Bright places where the model saw the product and the result does not."""
    return (ref >= 200) & (alpha.astype(np.int16) < ref.astype(np.int16) - 30) & (src.min(2) > 150)


def _trim(c, a, b, scale):
    cut = int(min(9 * scale, .2 * (b - a)))
    return c[np.arange(a + cut, b - cut + 1) % len(c)].astype(np.float64)


def _turn_of(d, e):
    return float(np.arctan2(d[0] * e[1] - d[1] * e[0], d @ e))


def _pale_sides(c, scale, size):
    """Straight sides of a closed outline as [first index, last index]. A side that is partly missing comes in
    pieces, so neighbours that go the same way without a step are joined."""
    n = len(c)
    k = np.sort([int(np.argmin(((c - v) ** 2).sum(1)))
                 for v in cv2.approxPolyDP(c.astype(np.float32), 2.5 * scale, True)[:, 0]])
    runs = []
    for i, a in enumerate(k):
        b = k[(i + 1) % len(k)]
        b = b if b > a else b + n
        if np.linalg.norm(c[b % n] - c[a]) >= max(14 * scale, .02 * size):
            runs.append([int(a), int(b)])
    i = 0
    while len(runs) > 2 and i < len(runs):
        j = (i + 1) % len(runs)
        (a, b), (e, f) = runs[i], runs[j]
        if e < a:
            e, f = e + n, f + n
        bend = _turn_of((c[b % n] - c[a % n]).astype(float), (c[f % n] - c[e % n]).astype(float))
        # A long ragged stretch between two pieces counts only when it runs straight from one to the other.
        gap = c[np.arange(b, e + 1) % n].astype(np.float64)
        way = gap[-1] - gap[0]
        off = np.abs((gap - gap[0]) @ np.array([way[1], -way[0]])).max() / max(1., np.linalg.norm(way))
        near = e - b <= 24 * scale and (b - a) + (f - e) > .8 * (f - a)
        ragged = e - b <= 50 and (b - a) + (f - e) > .7 * (f - a) and off <= 4 and abs(bend) < .12
        if f - a < n and (near or ragged):
            q = _trim(c, a, f, scale)
            o, d = _line_fit(q)
            if abs(bend) < .28 and np.abs((q - o) @ np.array([d[1], -d[0]])).max() <= max(8, 9 * scale):
                runs[i] = [a, f]
                del runs[j]
                i = max(0, (i if j > i else i - 1) - 1)
                continue
        i += 1
    return runs


def _on_frame(c, size):
    """The line just outside the photo when this side is where the photo cuts the product off, else None."""
    for axis in (0, 1):
        for at, line in ((c[:, axis] <= 1, -3.), (c[:, axis] >= size[axis] - 2, size[axis] + 2.)):
            if at.mean() > .9:
                f = c[[0, -1]].astype(np.float64)
                f[:, axis] = line
                return f
    return None


def _pale_outline(c, looks, solid, scale, size):
    """The outline as straight lines and round corners, or None when it is not made of those."""
    n = len(c)
    runs = _pale_sides(c, scale, size)
    if len(runs) < 3 or sum(b - a for a, b in runs) < .75 * n:
        return None
    lines, shift, cut = [], [], []
    for a, b in runs:
        q = _trim(c, a, b, scale)
        f = _on_frame(q, solid.shape[::-1])
        cut.append(f is not None)
        if cut[-1]:
            lines.append((f[0], f[1], (f[1] - f[0]) / np.linalg.norm(f[1] - f[0])))
            shift.append(0.)
            continue
        f = _to_photo(looks[0], solid, q, scale)
        for look, most in ((looks[0], 9), (looks[0], 9), (looks[1], 1.5)):
            steps = np.linspace(0, 1, max(8, int(np.linalg.norm(f[1] - f[0]))))[:, None]
            g = _to_photo(look, solid, f[0] + (f[1] - f[0]) * steps, scale)
            if max(np.linalg.norm(g[0] - f[0]), np.linalg.norm(g[1] - f[1])) <= most * scale:
                f = g
        d = (f[1] - f[0]) / np.linalg.norm(f[1] - f[0])
        lines.append((f[0], f[1], d))
        shift.append(max(0., float(np.median((q - f[0]) @ np.array([-d[1], d[0]])))))
    corners = []
    for i, (a, b) in enumerate(runs):
        j = (i + 1) % len(runs)
        e = runs[j][0]
        e = e if e >= b else e + n
        p, q = lines[i], lines[j]
        x, t = _cross(p, q), _turn_of(p[2], q[2])
        gap = float(np.sqrt(((c - x) ** 2).sum(1)).min()) if x is not None else 99 * scale
        if (cut[i] or cut[j]) and gap < 60 * scale:
            corners.append((x, t, 0., None))
            continue
        if gap > 14 * scale:
            corners.append((None, t, 0., c[np.arange(b, e + 1) % n].astype(np.float64)))
            continue
        # How round the corner was before the sides moved outwards, and that move added again.
        half, move = abs(t) / 2, (shift[i] + shift[j]) / 2
        r = (gap - move / np.cos(half)) / (1 / np.cos(half) - 1) + move if t > .4 else 0.
        corners.append((x, t, max(0., r), None))
    # The corners of a card are alike. One that looks much rounder has lost its border.
    usual = np.median([r for _, _, r, _ in corners if r > 2 * scale] or [0.])
    shape = []
    for i, (x, t, r, between) in enumerate(corners):
        p, q = lines[i], lines[(i + 1) % len(lines)]
        r = min(r, 1.1 * usual)
        back = r * np.tan(abs(t) / 2)
        if x is None:
            shape += [p[1], *between, q[0]]
        elif back < 1.5 * scale:
            shape.append(x)
        else:
            s = x - p[2] * back
            m = s + r * np.array([-p[2][1], p[2][0]])
            w = np.arctan2(*(s - m)[::-1])
            shape += [m + r * np.array([np.cos(w + v * t), np.sin(w + v * t)]) for v in np.linspace(0, 1, 24)]
    return np.array(shape)


def _draw_again(ref, apart, scale):
    """Returns (alpha, where) with the outlines drawn again, or None when none has straight sides."""
    h, w = ref.shape
    size = max(h, w)
    solid = (cv2.GaussianBlur(ref.astype(np.float32) / 255, (0, 0), 1.2 * scale) >= .5).astype(np.uint8)
    looks = []
    for top in (1.3, 2.8):  # Only "background or not" counts, or the print inside the border would win.
        look = np.zeros((h, w, 3), np.float32)
        look[..., 0] = np.minimum(apart, top) * 14 / top
        looks.append(cv2.GaussianBlur(look, (0, 0), .6))
    out, where = ref.copy(), np.zeros((h, w), bool)
    f = 4 if h * w <= 4_000_000 else 2
    for c in cv2.findContours(solid, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_NONE)[0]:
        c = c[:, 0]
        if len(c) < .12 * size:
            continue
        c = c if cv2.contourArea(c.astype(np.float32), True) > 0 else c[::-1]
        shape = _pale_outline(c, looks, solid, scale, size)
        if shape is None:
            continue
        big = np.zeros((h * f, w * f), np.uint8)
        cv2.fillPoly(big, [np.rint(((shape + .5) * f - .5) * 16).astype(np.int32)], 255, cv2.LINE_8, 4)
        new = cv2.resize(big, (w, h), interpolation=cv2.INTER_AREA)
        was = np.zeros((h, w), np.uint8)
        cv2.drawContours(was, [c.reshape(-1, 1, 2)], -1, 1, -1)
        now = new >= 128
        less, more = (was > 0) & ~now, now & (was == 0)
        # Nothing of the product may go, and what is added must differ from the background in the photo.
        if cv2.erode(less.astype(np.uint8), _disk(2 * scale)).any() or more.sum() > .08 * was.sum():
            continue
        if more.any() and (apart[more] > .4).mean() < .6:
            continue
        edge = cv2.morphologyEx(now.astype(np.uint8), cv2.MORPH_GRADIENT, np.ones((3, 3), np.uint8))
        band = cv2.distanceTransform(1 - edge, cv2.DIST_L2, 5) <= 12 * scale
        out[band] = new[band]
        where |= band
        # A gap inside the outline that does not show the background is part of the product.
        n, gaps, stats, _ = cv2.connectedComponentsWithStats((now & (out < 128)).astype(np.uint8), connectivity=8)
        for i in range(1, n):
            gap = gaps == i
            if stats[i, cv2.CC_STAT_AREA] <= .03 * was.sum() and np.median(apart[gap]) > .7:
                gap = (cv2.dilate(gap.astype(np.uint8), _disk(3 * scale)) > 0) & now
                out[gap], where = 255, where | gap
    return (out, where) if where.any() else None


def keep_pale_parts(rgb, ref, alpha, draw=True):
    """ref is the alpha of the model, alpha the result of the later steps. Returns (alpha, where it changed, the
    improved ref, whether outlines were drawn again), or None when no pale part was torn. draw: try to do that."""
    src = np.asarray(rgb.convert('RGB'))
    scale = max(.6, max(ref.shape) / 1024)
    torn = _torn(src, ref, alpha)
    rim = cv2.morphologyEx((ref >= 128).astype(np.uint8), cv2.MORPH_GRADIENT, np.ones((3, 3), np.uint8)) > 0
    # Only a border along a good part of the outline counts. Most photos end here.
    is_border = lambda t: (rim & (cv2.dilate(t.astype(np.uint8), _disk(2 * scale)) > 0)).sum() >= .15 * max(1, rim.sum())
    if not is_border(torn):
        return None
    lab = src.astype(np.float32)  # Changed in place, and one colour at a time below: photos can have 20 megapixels.
    lab /= 255
    lab = cv2.cvtColor(lab, cv2.COLOR_RGB2LAB, dst=lab)
    lab = cv2.GaussianBlur(lab, (0, 0), .7, dst=lab)
    away = cv2.distanceTransform((ref < 128).astype(np.uint8), cv2.DIST_L2, 5)
    # The background next to each place: the average of what is clearly outside the product.
    outside = ((ref <= 5) & (away > 5 * scale)).astype(np.float32)
    k = int(round(16 * scale)) * 2 + 1
    blur = lambda x: cv2.blur(cv2.blur(x, (k, k)), (k, k))
    weight = blur(outside)
    near = weight > 1e-3
    np.maximum(weight, 1e-6, out=weight)
    apart = np.zeros(ref.shape, np.float32)
    for i in range(3):
        behind = blur(lab[..., i] * outside)
        behind /= weight
        if i == 0:
            bright = (lab[..., 0] > 70) & (behind > 70)
        behind -= lab[..., i]
        behind *= behind
        apart += behind
    del lab, behind, weight, outside
    np.sqrt(apart, out=apart)
    pale = near & (apart < 16) & bright

    ring = near & (away > 12 * scale) & (away < 24 * scale)
    noise = float(np.percentile(apart[ring], 80)) if ring.sum() > 200 else 9.

    # A border is a ribbon that differs a little from the background. The thin fringe of real background that
    # the model leaves around dark products is neither wide nor different, and stays away.
    torn = (torn & pale).astype(np.uint8)
    real = (torn > 0) & (apart > max(.7, 1.5 * noise))
    real = cv2.morphologyEx(real.astype(np.uint8), cv2.MORPH_OPEN, _disk(2 * scale))
    n, spots, stats, _ = cv2.connectedComponentsWithStats(torn, connectivity=8)
    area = stats[:, cv2.CC_STAT_AREA]
    thick = np.zeros(n)
    np.maximum.at(thick, spots.ravel(), cv2.distanceTransform(torn, cv2.DIST_L2, 5).ravel())
    keep = (np.bincount(spots.ravel(), real.ravel(), minlength=n) >= .35 * area) & (thick <= 12 * scale)
    keep[0] = False
    torn = keep[spots]
    if not is_border(torn) or torn.sum() > .12 * (ref >= 128).sum():
        return None
    where = (cv2.dilate(torn.astype(np.uint8), _disk(4 * scale)) > 0) & (pale | (ref < 128))
    drawn = _draw_again(ref, np.where(near, apart, 99.).astype(np.float32), scale) if draw and noise < .35 else None
    if drawn is not None:
        ref, where = drawn[0], where | drawn[1]
    out = alpha.copy()
    out[where] = ref[where]
    # The line between the border and the print was torn as well.
    solid = 250 if drawn is None else 100
    inside = (cv2.erode((ref >= solid).astype(np.uint8), _disk(3 * scale)) > 0) & (alpha < 250)
    out[inside] = 255
    return out, where | inside, ref, drawn is not None


def install_pale_parts():
    """Adds the step to the unchanged V5 engine inside this process only."""
    import cutout_v3 as v3
    import cutout_v4 as v4
    import v5_auto as v5
    import v5_policy as policy
    from PIL import Image
    fast_boundary, guarded_edges, output_rgba = policy.fast_boundary, policy.guarded_edges, v5.output_rgba
    primary, run_bire, consensus, run = policy.SessionCache.primary, v5.run_bire, policy.consensus, v5.AutoEngine.run
    old_refine = v3.Editor.refine
    now = {}

    def fresh_run(self, *args, **kw):
        now.clear()
        try:
            return run(self, *args, **kw)
        finally:
            now.clear()

    def first_model(self, rgb):
        now['first'] = primary(self, rgb)
        now['rgb'] = rgb
        return now['first']

    def second_model(rgb):
        now['second'] = run_bire(rgb)
        return now['second']

    def agree(*args):
        out = consensus(*args)
        now['agreed'] = out[0] is not None
        return out

    def before_edges(base, ranker, sams, changed):
        try:
            if 'first' in now and now['rgb'].size == base.size:
                full = lambda m: np.asarray(m.convert('L').resize(base.size, Image.Resampling.BILINEAR))
                if 'second' not in now:
                    ref = full(now['first'])
                elif changed and not now.get('agreed'):  # Taken from MobileSAM, whose edge is rough.
                    ref = np.minimum(full(now['first']), full(now['second']))
                else:
                    ref = np.asarray(base.convert('L')).copy()
                now['ref'], now['where'], now['drawn'] = ref, None, False
                found = keep_pale_parts(now['rgb'], ref, np.asarray(base.convert('L')))
                if found is not None:
                    now['ref'], now['where'], now['drawn'] = found[2], found[1], found[3]
                    base.paste(Image.fromarray(found[0]))
                    getattr(v4.array_mask, 'clear', lambda: None)()
        except Exception as e:
            print(f'Pale parts skipped: {e}', flush=True)
        return fast_boundary(base, ranker, sams, changed)

    def edges(rgb, mask, *args):
        colour, alpha = guarded_edges(rgb, mask, *args)
        try:
            ref, where = now.pop('ref', None), now.pop('where', None)
            if ref is not None and (now['drawn'] or not alpha.info.get('straight')):
                a = np.array(alpha.convert('L'))
                if where is not None:  # Already known from before the matting step.
                    a[where] = ref[where]
                found = keep_pale_parts(rgb, ref, a, draw=where is None)
                if found is not None:
                    a, where = found[0], found[1] if where is None else where | found[1]
                if where is not None:
                    alpha, now['own'] = Image.fromarray(a), where
        except Exception as e:
            print(f'Pale parts skipped: {e}', flush=True)
        return colour, alpha

    def output(original, mask, colours=None):
        own = now.pop('own', None) if colours is not None else None
        done = output_rgba(original, mask, colours)
        if own is None:
            return done
        c = np.array(done)
        c[own, :3] = np.asarray(original.convert('RGB'))[own]
        return Image.fromarray(c)

    def refine(self, band, color):
        out = old_refine(self, band, color)
        try:
            a = np.array(self.result.getchannel('A'))
            found = None if getattr(self, 'straight', False) else keep_pale_parts(
                self.rgb, np.asarray(self.base.convert('L')), a, draw=False)
            if found is not None:
                c = np.array(self.result.convert('RGB'))
                # The outline next to it was right as well, so nothing there gets lost.
                base = np.asarray(self.base.convert('L'))
                close = cv2.dilate(found[1].astype(np.uint8), _disk(12 * max(.6, max(a.shape) / 1024))) > 0
                back = close & (base.astype(np.int16) > found[0].astype(np.int16) + 12)
                found[0][back] = base[back]
                back |= found[1]
                c[back] = np.asarray(self.rgb)[back]
                result = Image.fromarray(c).convert('RGBA')
                result.putalpha(Image.fromarray(np.minimum(found[0], np.asarray(self.original.getchannel('A')))))
                self.result = result
                fresh = self.info(label=out.get('label', ''))
                out.update({k: v for k, v in fresh.items() if k not in ('seconds', 'label')})
        except Exception as e:
            print(f'Pale parts skipped: {e}', flush=True)
        return out

    policy.SessionCache.primary, v5.run_bire, policy.consensus = first_model, second_model, agree
    policy.fast_boundary, policy.guarded_edges, v5.output_rgba = before_edges, edges, output
    v5.AutoEngine.run, v3.Editor.refine = fresh_run, refine
