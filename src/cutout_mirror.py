"""Cuts off the mirror image that a glossy floor shows under a product.

The models often take the reflection for a part of the product, because it looks just like it. Here the photo is
folded along a line and the lower part compared with the product above it. Only when print and shapes match
upside down nearly everywhere, and the lower part is weaker right from the line on, everything below that line is
removed. Symmetric products, stacked products and all photos without a reflection are not touched.
"""
import cv2
import numpy as np

ANGLES = (0., -1.2, 1.2, -2.4, 2.4, -3.6, 3.6)  # Photos are not always taken level.


def _grey(rgb, mask, size):
    """Small versions of the photo (grey) and the mask, and how much smaller they are."""
    h, w = mask.shape
    f = min(1., size / max(h, w))
    if f < 1:
        to = (max(1, round(w * f)), max(1, round(h * f)))
        rgb, mask = (cv2.resize(x, to, interpolation=cv2.INTER_AREA) for x in (rgb, mask))
    return cv2.cvtColor(rgb, cv2.COLOR_RGB2GRAY).astype(np.float32), mask, f


def _tilt(grey, mask, angle):
    """Both turned around the middle of the photo, and the matrix for that."""
    h, w = mask.shape
    m = cv2.getRotationMatrix2D((w / 2, h / 2), angle, 1.)
    if not angle:
        return grey, mask, m
    return (cv2.warpAffine(grey, m, (w, h), flags=cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE),
            cv2.warpAffine(mask, m, (w, h), flags=cv2.INTER_LINEAR, borderValue=0), m)


def _objects(mask):
    """Separate parts of the mask; a part and its reflection count as one even with a thin gap between them."""
    solid = (mask >= 128).astype(np.uint8)
    solid = cv2.morphologyEx(solid, cv2.MORPH_CLOSE, np.ones((max(3, round(.02 * mask.shape[0])), 1), np.uint8))
    n, lab, stats, _ = cv2.connectedComponentsWithStats(solid, connectivity=8)
    return lab, stats


def _detail(grey, height, soft):
    """Print and shapes without even areas and upright streaks: those look the same upside down anywhere."""
    d = grey - cv2.GaussianBlur(grey, (0, 0), sigmaX=.01, sigmaY=max(2., .03 * height))
    return cv2.GaussianBlur(d, (0, 0), soft)


def _fold(top, height, s):
    """For the fold at row s / 2: the rows above it, and the rows below that they land on (in reverse order)."""
    a, b = max(top, s - (height - 1)), (s - 1) // 2 + 1
    return np.s_[a:b], np.s_[s - b + 1:s - a + 1], b - a


def _likely_folds(grey, mask, most, step):
    """[(match, row of the fold, box of the object)], a quick look at a very small photo."""
    h, w = grey.shape
    lab, stats = _objects(mask)
    out = []
    for i in np.argsort(-stats[1:, cv2.CC_STAT_AREA])[:most] + 1:
        x, y, bw, bh, area = stats[i]
        if area < .02 * h * w or bh < 40:
            continue
        d = _detail(grey[:, x:x + bw], bh, .6)
        inside = cv2.erode((lab[:, x:x + bw] == i).astype(np.uint8), np.ones((3, 3), np.uint8)).astype(np.float32)
        one, sq, dd = inside * d, inside * d * d, d * d
        match = []
        for s in range(int(2 * (y + .47 * bh)), int(2 * (y + .95 * bh)), step):
            up, down, n = _fold(y, h, s)
            if n < max(8, .06 * bh):
                continue
            noise = 2 * inside[up].sum()
            match.append((s / 2, (one[up] * d[down][::-1]).sum() / np.sqrt(
                (sq[up].sum() + noise) * ((inside[up] * dd[down][::-1]).sum() + noise) + 1e-6)))
        if match:
            row, value = max(match, key=lambda m: m[1])
            out.append((float(value), row, (x, y, bw, bh)))
    return out


def _path(match, bend=.04):
    """The best match per column that is a smooth line from left to right."""
    n, m = match.shape
    best, back = match[:, 0].copy(), np.zeros((n, m), np.int32)
    hops = np.arange(-3, 4)
    for j in range(1, m):
        wide = np.pad(best, 3, constant_values=-1e9)
        options = np.stack([wide[3 + k:n + 3 + k] - bend * abs(k) for k in hops])
        k = options.argmax(0)
        back[:, j] = np.arange(n) + hops[k]
        best = options.max(0) + match[:, j]
    path = np.zeros(m, int)
    path[-1] = best.argmax()
    for j in range(m - 1, 0, -1):
        path[j - 1] = back[path[j], j]
    return path


def _even(x, y, width):
    """One smooth line through the points: a slight curve if that fits, otherwise (the corner of a box) as it is."""
    curve = np.polyfit(x / width, y, 2)
    for _ in range(3):
        off = np.abs(np.polyval(curve, x / width) - y)
        curve = np.polyfit(x / width, y, 2, w=1 / np.maximum(off, .5))
    at = np.arange(width)
    if np.percentile(np.abs(np.polyval(curve, x / width) - y), 85) <= max(1.5, .008 * width):
        return np.polyval(curve, np.clip(at, x[0], x[-1]) / width).astype(np.float32)
    line = np.interp(at, x, y).astype(np.float32)
    return cv2.GaussianBlur(line[None], (0, 0), sigmaX=max(1.5, .02 * width), borderType=cv2.BORDER_REPLICATE)[0]


def _settle_line(d, inside, line, top, xx, yy):
    """A reflection is a little longer or shorter than the product, depending on the camera. With that taken into
    account the line lands where the two really touch. Returns (line, length of the reflection)."""
    h = d.shape[0]
    tall = min(float(line.mean()) - top, h - float(line.mean()))
    if tall < 40:
        return line, 1.
    parts = 10
    offs = np.arange(-max(4, round(.03 * tall)), max(4, round(.03 * tall)) + .1, .5)
    match = np.zeros((parts, len(offs)))
    for i in range(parts):
        a, b = 1 + tall * i / parts, 1 + tall * (i + 1) / parts
        rows = np.s_[max(0, int(line.min() - b)):int(line.max() - a) + 1]
        depth = line[None] - yy[rows]
        use = ((depth >= a) & (depth < b) & (inside[rows] > 0)).astype(np.float32)
        up = d[rows] * use
        for j, o in enumerate(offs):
            low = cv2.remap(d, xx[rows], line[None] + depth + float(o), cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE) * use
            match[i, j] = (up * low).sum() / (np.sqrt((up * up).sum() * (low * low).sum()) + 4 * use.sum() + 1e-3)
    middle = (np.arange(parts) + .5) / parts * tall
    weight = np.linspace(1.6, .6, parts)
    best = None
    for slope in np.arange(-.06, .0601, .005):
        for o in offs:
            v = sum(w * np.interp(o + slope * m, offs, r, left=0, right=0) for w, m, r in zip(weight, middle, match))
            v -= .02 * (abs(slope) * 10 + abs(o) / 4)
            if best is None or v > best[0]:
                best = v, o, slope
    # The lower side moves by o, so the line in the middle moves by half of it.
    return line + float(best[1]) / 2, float(1 + best[2])


def _round_off(line, sure, body):
    """The base of a round product curves up at both sides, where there is no print to compare. There the outline
    has a small notch between product and reflection, so the line goes up to it."""
    h, w = body.shape
    rows = np.where(body.any(1))[0]
    for side in (0, 1):
        b = body[:, ::-1] if side else body
        l = line[::-1] if side else line
        s = int(np.argmax(sure[::-1] if side else sure))
        edge = np.full(h, np.nan)
        edge[rows] = b[rows].argmax(1)
        a, z = int(l[s] - .22 * w), int(l[s] + .06 * w)
        far = int(.1 * w) + 1
        if a - far < rows[0] or z + far > h or np.isnan(edge[a - far:z + far]).any():
            continue
        near = edge[a:z]
        deep = near.max()
        at = a + int(round(np.mean(np.where(near >= deep - .5)[0])))
        x = int(deep)
        if min(deep - edge[a - far:at].min(), deep - edge[at:z + far].min()) < max(1.5, .008 * w) or x >= s:
            continue
        s = max(s, min(x + int(1.2 * abs(l[s] - at)), w // 2))  # Never a sudden step.
        k = np.arange(x, s)
        l[k] = at + (l[s] - at) * np.sqrt(np.clip(1 - ((s - k) / (s - x)) ** 2, 0, 1))
        l[:x] = at
    return line


def _look_closely(grey, mask, fold, box):
    """Finds the exact line, folds the photo along it and measures. Returns None or a dict."""
    h, w = grey.shape
    lab, stats = _objects(mask)
    x, y, bw, bh = (int(v) for v in box)
    count = np.bincount(lab[max(0, y):max(1, int(fold)), max(0, x):x + bw].ravel(), minlength=len(stats))
    count[0] = 0
    i = int(count.argmax())
    x, y, bw, bh, area = stats[i]
    body, g = lab[:, x:x + bw] == i, grey[:, x:x + bw]
    real = body & (mask[:, x:x + bw] >= 128)  # Without the filled gaps.
    if not count[i] or bw < 40:
        return None
    d = _detail(g, bh, 1.)
    inside = cv2.erode(body.astype(np.uint8), np.ones((5, 5), np.uint8)).astype(np.float32)
    one, sq, dd = inside * d, inside * d * d, d * d
    reach = max(6., .05 * bw)
    folds = np.arange(int(2 * (fold - reach)), int(2 * (fold + reach)) + 1)
    sums = np.zeros((len(folds), 4, bw), np.float32)
    for k, s in enumerate(folds):
        up, down, n = _fold(y, h, s)
        if n > 0:
            sums[k] = ((one[up] * d[down][::-1]).sum(0), sq[up].sum(0), (inside[up] * dd[down][::-1]).sum(0),
                       inside[up].sum(0))
    sums = cv2.GaussianBlur(sums.reshape(-1, bw), (0, 0), sigmaX=max(2., .03 * bw), sigmaY=.01).reshape(sums.shape)
    match = sums[:, 0] / (np.sqrt(np.maximum(sums[:, 1] * sums[:, 2], 0)) + 4 * sums[:, 3] + 1e-3)
    at = np.arange(max(1, bw // 160) // 2, bw, max(1, bw // 160))
    path = _path(match[:, at])
    sure = match[path, at] > .5
    if sure.mean() < .3:
        return None
    line = _even(at[sure], folds[path][sure] / 2., bw)
    yy, xx = np.mgrid[0:h, 0:bw].astype(np.float32)
    line, slope = _settle_line(d, inside, line, y, xx, yy)

    # The photo below the line, folded up onto the product.
    to = line[None] + (line[None] - yy) * slope
    low = cv2.remap(g, xx, to, cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE)
    both = (to <= h - 1) & (yy < line[None] - 2) & (inside > 0)
    weight = both.astype(np.float32)
    tall = max(2., .03 * bh)
    usual = np.maximum(cv2.GaussianBlur(weight, (0, 0), sigmaX=.01, sigmaY=tall), 1e-3)
    plain = lambda a: cv2.GaussianBlur((a - cv2.GaussianBlur(a * weight, (0, 0), sigmaX=.01, sigmaY=tall) / usual) * weight, (0, 0), 1.)
    a, b = plain(g), plain(low)
    light = lambda v: np.log((v / 255) ** 2.2 + .003)
    strong_a, strong_b = plain(light(g)), plain(light(low))
    size = max(8, int(.07 * max(bw, min(bh, 1.5 * bw))))
    across = bw // size + 1
    tile = (yy[both] // size).astype(int) * across + (xx[both] // size).astype(int)
    add = lambda v: np.bincount(tile, v[both], minlength=(h // size + 1) * across)
    n, aa, bb, ab = add(np.ones_like(a)), add(a * a), add(b * b), add(a * b)
    print_ = (n > .4 * size * size) & (aa > 9 * n)
    alike = print_ & (ab > .5 * np.sqrt((aa + n) * (bb + n)))
    first = both & (yy > line[None] - .35 * (line[None] - y))
    share = lambda where: float(np.sqrt((strong_b[where] ** 2).sum() / max(1e-6, (strong_a[where] ** 2).sum())))
    below = body & (yy > line[None] + 1)
    mirrored = cv2.remap(body.astype(np.uint8), xx, to, cv2.INTER_NEAREST, borderValue=0)
    mirrored = cv2.dilate(mirrored, np.ones((9, 9), np.uint8)) > 0
    step = both & (yy > line[None] - .2 * (line[None] - y))
    line = _round_off(line, np.interp(np.arange(bw), at, sure) > .5, real)
    line = line + 1.5  # A little of the reflection may stay, nothing of the product may go.
    below = body & (yy > line[None])
    return {
        'match': float(ab.sum() / np.sqrt(aa.sum() * bb.sum() + 1e-6)),
        'tiles': int(print_.sum()), 'alike': float(alike.sum() / max(1, print_.sum())),
        'rows': len(np.unique(np.where(alike)[0] // across)),
        'contrast': share(both), 'contrast_near': share(first) if print_[np.unique(tile[first[both]])].sum() >= 4 else 1.,
        'step': float(abs(np.median(light(low[step]) - light(g[step])))) if step.any() else 0.,
        'explained': float((below & mirrored).sum() / max(1, below.sum())), 'removed': float(below.sum() / area),
        'slope': slope, 'x': x, 'line': line, 'below': below}


def _is_reflection(m):
    """A symmetric product matches just as well, but its lower half is as strong as the upper one, or gets weaker
    only with the distance from the middle. A reflection is weaker from the first centimetre on."""
    same = m['match'] >= .75 and m['alike'] >= .8 and m['tiles'] >= 16 and m['rows'] >= 4
    weaker = m['contrast_near'] <= .75 or (m['contrast'] <= .9 and m['step'] >= .15)
    return same and weaker and m['explained'] >= .95 and m['removed'] >= .04


def find_reflections(rgb, mask, log=None):
    """Returns [(matrix to the levelled photo, first column, line, region)] at the size of the photo, or []."""
    src = np.ascontiguousarray(np.asarray(rgb.convert('RGB') if hasattr(rgb, 'convert') else rgb))
    grey, small, f = _grey(src, mask, 320)
    best = {}
    for angle in ANGLES:
        g, m, _ = _tilt(grey, small, angle)
        for value, row, box in _likely_folds(g, m, *((1, 2) if angle else (3, 1))):
            key = round((box[0] + box[2] / 2) / 24), round(box[2] / 24)
            if value >= .45 and value > best.get(key, (0,))[0] + (.03 if angle else 0):
                best[key] = value, row, box, angle
    if not best:
        return []
    grey, middle, f2 = _grey(src, mask, 1024)
    up, out = f2 / f, []
    for value, row, box, angle in best.values():
        for more in (0., .6, -.6):  # Half a degree matters for fine print, so look again if it nearly fits.
            g, m, turn = _tilt(grey, middle, angle + more)
            r = _look_closely(g, m, row * up, [v * up for v in box])
            if r is None or _is_reflection(r) or not .4 <= r['alike'] < .8 or r['match'] < .6:
                break
        if log is not None and r is not None:
            log.append({'coarse': round(value, 2), 'angle': angle, **{k: v for k, v in r.items() if k not in ('line', 'below')}})
        if r is not None and _is_reflection(r):
            out.append((turn, f2, r['x'], r['line'], r['below']))
    return out


def _depth(found, shape):
    """How far each pixel of the photo is below the line (negative: above it), and whether it belongs there."""
    turn, f, x0, line, below = found
    h, w = shape
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    xs, ys = (xx + .5) * f - .5, (yy + .5) * f - .5
    xr = turn[0, 0] * xs + turn[0, 1] * ys + turn[0, 2]
    yr = turn[1, 0] * xs + turn[1, 1] * ys + turn[1, 2]
    at = np.interp(xr - x0, np.arange(len(line)), line)
    r = max(4, round(.03 * len(line)))
    wide = cv2.dilate(np.pad(below.astype(np.uint8), r), cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1)))
    part = cv2.remap(wide, (xr - x0 + r).astype(np.float32), (yr + r).astype(np.float32), cv2.INTER_NEAREST, borderValue=0)
    return ((yr - at) / f).astype(np.float32), part > 0


def _without(alpha, depth, part):
    """The alpha with everything below the line gone, with a soft last pixel."""
    keep = np.clip(.5 - depth, 0, 1)
    return np.where(part & (keep < 1), alpha * keep + .5, alpha).astype(np.uint8)


def cut_reflections(rgb, mask):
    """Returns (new mask, [(depth, part, solid)]) or None. solid is where the product ends in a clean edge."""
    lines = [_depth(found, mask.shape) for found in find_reflections(rgb, mask)]
    if not lines:
        return None
    r = max(2, round(8 * max(mask.shape) / 1024))
    core = cv2.erode((mask >= 250).astype(np.uint8), cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1))) > 0
    out, cuts = mask, []
    for depth, part in lines:
        out = _without(out, depth, part)
        cuts.append((depth, part, core & (np.abs(depth) <= 2 * r)))
    return out, cuts


def _finish(alpha, cuts):
    """The same cut in the result of the matting step, which cannot see where a product ends in its own mirror image.
    Returns (alpha, where the product was filled up to the line)."""
    filled = np.zeros(alpha.shape, bool)
    for depth, part, solid in cuts:
        alpha = _without(np.where(solid, 255, alpha), depth, part | solid)
        filled |= solid
    return alpha, filled


def install_mirror_floor():
    """Adds the step to the unchanged V5 engine inside this process only."""
    import cutout_v3 as v3
    import cutout_v4 as v4
    import v5_auto as v5
    import v5_policy as policy
    from PIL import Image
    fast_boundary, output_rgba, run = policy.fast_boundary, v5.output_rgba, v5.AutoEngine.run
    primary, old_refine = policy.SessionCache.primary, v3.Editor.refine
    now = {}

    def fresh_run(self, *args, **kw):
        now.clear()
        try:
            return run(self, *args, **kw)
        finally:
            now.clear()

    def first_model(self, rgb):
        now['rgb'] = rgb
        return primary(self, rgb)

    def before_edges(base, ranker, sams, changed):
        try:
            if 'rgb' in now and now['rgb'].size == base.size:
                found = cut_reflections(now['rgb'], np.asarray(base.convert('L')))
                if found is not None:
                    base.paste(Image.fromarray(found[0]))
                    base.info['reflections'] = now['cuts'] = found[1]
                    getattr(v4.array_mask, 'clear', lambda: None)()
        except Exception as e:
            print(f'Reflection kept: {e}', flush=True)
        return fast_boundary(base, ranker, sams, changed)

    def output(original, mask, colours=None):
        cuts = now.pop('cuts', None) if colours is not None else None
        if cuts is not None:
            a, filled = _finish(np.array(mask.convert('L')), cuts)
            c = np.array(colours.convert('RGB'))
            c[filled] = np.asarray(original.convert('RGB'))[filled]
            mask, colours = Image.fromarray(a), Image.fromarray(c)
        return output_rgba(original, mask, colours)

    def refine(self, band, color):
        out = old_refine(self, band, color)
        try:
            first = getattr(self, 'auto_choices', None)
            cuts = first[0][2].info.get('reflections') if first else None
            base = np.asarray(self.base.convert('L'))
            # Not when the reflection was brought back on purpose.
            if cuts and not any((base[part & (depth > 3)] >= 128).any() for depth, part, _ in cuts):
                a, filled = _finish(np.array(self.result.getchannel('A')), cuts)
                c = np.array(self.result.convert('RGB'))
                c[filled] = np.asarray(self.rgb)[filled]
                result = Image.fromarray(c).convert('RGBA')
                result.putalpha(Image.fromarray(np.minimum(a, np.asarray(self.original.getchannel('A')))))
                self.result = result
                fresh = self.info(label=out.get('label', ''))
                out.update({k: v for k, v in fresh.items() if k not in ('seconds', 'label')})
        except Exception as e:
            print(f'Reflection kept: {e}', flush=True)
        return out

    policy.SessionCache.primary, policy.fast_boundary, v5.output_rgba = first_model, before_edges, output
    v5.AutoEngine.run, v3.Editor.refine = fresh_run, refine
