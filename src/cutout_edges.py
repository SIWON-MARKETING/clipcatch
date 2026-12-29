"""Straight edges and sharp corners for boxes, cards and other flat-sided products.

The first mask usually finds such products well, but the matting step then rounds the
corners and eats into white edges on light backgrounds, and colour cleanup drags printed
letters into the edge. For outlines that are mostly straight lines and partly fade into a
bright background, this replaces the edge with lines fitted to the photo itself. Every other
outline (people, hair, bottles, round-cornered cards) is returned untouched.
"""
import cv2
import numpy as np

LONG_SIDE = .07  # Of the photo's longer side. Short pieces of a curve look straight, so they do not count.


def _line_fit(p):
    vx, vy, x, y = cv2.fitLine(p.astype(np.float32), cv2.DIST_HUBER, 0, .01, .01).ravel()
    d = np.array([vx, vy], np.float64)
    if d @ (p[-1] - p[0]) < 0:
        d = -d
    return np.array([x, y], np.float64), d


def _segments(c, scale, size):
    """Long straight runs of a closed outline, as [first index, last index] in outline order."""
    n = len(c)
    corners = np.sort([int(np.argmin(((c - v) ** 2).sum(1)))
                       for v in cv2.approxPolyDP(c.astype(np.float32), 2.5 * scale, True)[:, 0]])
    if len(corners) < 3:
        return []
    least = max(20., .022 * size)
    runs = []
    for i, a in enumerate(corners):
        b = corners[(i + 1) % len(corners)]
        b = b if b > a else b + n
        if np.linalg.norm(c[b % n] - c[a]) >= least:
            runs.append([int(a), int(b)])

    def points(a, b):
        cut = int(min(7 * scale, .15 * (b - a)))
        return c[np.arange(a + cut, b - cut + 1) % n].astype(np.float64)

    def off(p):
        o, d = _line_fit(p)
        q = p - o
        return np.percentile(np.abs(q[:, 0] * d[1] - q[:, 1] * d[0]), 90)

    # A small wobble can split one side in two: join neighbours that still fit one line.
    joined = True
    while joined and len(runs) > 1:
        joined = False
        for i in range(len(runs)):
            j = (i + 1) % len(runs)
            if i == j:
                break
            a, b = runs[i]
            e, f = runs[j]
            if e < a:
                e, f = e + n, f + n
            if e - b <= 14 * scale and f - a < n:
                da, db = c[b % n] - c[a % n], c[f % n] - c[e % n]
                cos = float(da @ db) / max(1e-6, np.linalg.norm(da) * np.linalg.norm(db))
                if cos > .996 and off(points(a, f)) <= 1.8 * scale:
                    runs[i] = [a, f]
                    del runs[j]
                    joined = True
                    break
    out = []
    for a, b in runs:
        p = points(a, b)
        o = off(p)
        if o <= 1.8 * scale:
            out.append((a, b, p, b - a if o <= 1.2 * scale and b - a >= LONG_SIDE * size else 0))
    return out


def _main_angles(seg):
    """Directions shared by most of the straight sides, e.g. the two directions of a box."""
    a = np.array([np.arctan2(*_line_fit(p)[1][::-1]) % np.pi for _, _, p, _ in seg])
    n = np.array([len(p) for _, _, p, _ in seg], np.float64)
    gap = np.abs((a[:, None] - a[None] + np.pi / 2) % np.pi - np.pi / 2)
    out = []
    for i in np.argsort(-((gap < .02) * n).sum(1)):
        near = gap[i] < .02
        if near.sum() < 2 or any(abs((a[i] - b + np.pi / 2) % np.pi - np.pi / 2) < .05 for b in out):
            continue
        out.append(a[i] + float(np.average((a[near] - a[i] + np.pi / 2) % np.pi - np.pi / 2, weights=n[near])))
    return out


def _turn(p, angle):
    d = _line_fit(p)[1]
    return abs((np.arctan2(d[1], d[0]) - angle + np.pi / 2) % np.pi - np.pi / 2)


def _is_boxy(own, angles, free):
    """Boxes seen from the front share a few directions, one tilted box has at most six long sides,
    and a tilted group is straight all the way round. Clothes, cans, bottles and people also have
    straight parts but fail all three tests."""
    long = sum(s[3] for s in own) / free
    straight = sum(s[1] - s[0] for s in own) / free
    shared = sum(s[1] - s[0] for s in own if any(_turn(s[2], a) < .035 for a in angles)) / free
    return (shared >= .9 and long >= .6) or (long >= .8 and 3 <= len(own) <= 6) or (straight >= .97 and max(long, shared) >= .93)


def _four_sides(c, scale, size):
    """One box whose first mask is wobbly, as white on light grey often is: the outline still fills
    a four-sided shape almost exactly. Same result form as _segments, or None."""
    n = len(c)
    v = cv2.approxPolyDP(c.astype(np.float32), .02 * cv2.arcLength(c, True), True)[:, 0]
    if len(v) != 4 or not cv2.isContourConvex(v):
        return None
    if min(np.linalg.norm(v[i] - v[i - 1]) for i in range(4)) < LONG_SIDE * size:
        return None
    if abs(cv2.contourArea(c) / max(1., cv2.contourArea(v)) - 1) > .02:
        return None
    k = np.sort([int(np.argmin(((c - q) ** 2).sum(1))) for q in v])
    out = []
    for i in range(4):
        a, b = int(k[i]), int(k[(i + 1) % 4])
        b = b if b > a else b + n
        cut = int(min(12 * scale, .15 * (b - a)))
        p = c[np.arange(a + cut, b - cut + 1) % n].astype(np.float64)
        o, d = _line_fit(p)
        q = p - o
        if np.percentile(np.abs(q[:, 0] * d[1] - q[:, 1] * d[0]), 90) > 3.5 * scale:
            return None
        out.append((a, b, p, b - a))
    return out


def _to_photo(lab, inside, p, scale, angles=()):
    """Moves a fitted line onto the strongest continuous edge of the photo close to it."""
    o, d = _line_fit(p)
    nrm = np.array([d[1], -d[0]])
    mid = p[len(p) // 2]
    probe = [np.round(mid + s * 4 * scale * nrm).astype(int) for s in (1, -1)]
    h, w = inside.shape
    val = [inside[min(h - 1, max(0, q[1])), min(w - 1, max(0, q[0]))] for q in probe]
    if val[0] > val[1]:
        nrm = -nrm  # Always points out of the product.
    t = (p - o) @ d
    t0, t1 = t.min(), t.max()
    reach, step = 5 * scale, .25
    offs = np.arange(-reach, reach + step / 2, step)
    along = np.arange(t0, t1, 1.)
    grid = o + along[:, None, None] * d + offs[None, :, None] * nrm
    prof = cv2.remap(lab, grid[..., 0].astype(np.float32), grid[..., 1].astype(np.float32),
                     cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE)
    chunks = np.array_split(np.arange(len(along)), max(2, len(along) // 14))
    mean = np.stack([prof[k].mean(0) for k in chunks])
    k = max(2, int(round(1. / step)))
    grad = np.zeros(mean.shape[:2])
    grad[:, k:-k] = np.linalg.norm(mean[:, 2 * k:] - mean[:, :-2 * k], axis=2)
    grad = np.minimum(grad, 14.)  # One strongly coloured part must not decide for the whole side.
    u = np.array([(along[x].mean() - t0) / max(1., t1 - t0) for x in chunks])
    ends = np.arange(0, len(offs), 2)
    rows = np.arange(len(chunks))
    pos = np.rint(ends[:, None, None] * (1 - u) + ends[None, :, None] * u).astype(int)
    score = grad[rows, pos].mean(2)
    # The outline crosses pixel centres, so the real edge starts half a pixel outside.
    score = score - .035 * (np.abs(offs[ends][:, None] - .5) + np.abs(offs[ends][None] - .5)) / scale
    i, j = np.unravel_index(int(score.argmax()), score.shape)
    a, b = offs[ends[i]], offs[ends[j]]
    # White on light grey leaves the tilt open: use the direction of the other sides if it fits as well.
    for angle in angles:
        q = np.array([np.cos(angle), np.sin(angle)])
        q = q if q @ d > 0 else -q
        lean = float(q @ nrm) / max(.1, float(q @ d)) * (t1 - t0)
        if abs(lean) > 5 * scale or abs(q @ nrm) > .03:
            continue
        g = np.rint((ends[:, None] + (lean / step) * u[None])).astype(int)
        ok = (g >= 0) & (g < len(offs))
        s2 = np.where(ok, grad[rows, np.clip(g, 0, len(offs) - 1)], 0).mean(1)
        s2 = s2 - .035 * (np.abs(offs[ends] - .5) + np.abs(offs[ends] + lean - .5)) / scale
        m = int(s2.argmax())
        if s2[m] >= .85 * score[i, j]:
            a, b = offs[ends[m]], offs[ends[m]] + lean
            break
    if score[i, j] < max(.8, 1.35 * float(np.median(grad))) or abs(a - b) > 4 * scale:
        a = b = .5
    return o + t0 * d + a * nrm, o + t1 * d + b * nrm


def _frame_side(p, w, h):
    """The photo edge a side runs along, just outside the picture. A cropped subject is not a straight side."""
    x, y = p[:, 0], p[:, 1]
    if x.max() <= 1.5 or x.min() >= w - 2.5:
        v = -2. if x.max() <= 1.5 else w + 1.
        return np.array([v, y[0]]), np.array([v, y[-1]])
    if y.max() <= 1.5 or y.min() >= h - 2.5:
        v = -2. if y.max() <= 1.5 else h + 1.
        return np.array([x[0], v]), np.array([x[-1], v])
    return None


def _cross(p, q):
    d, e = p[1] - p[0], q[1] - q[0]
    den = d[0] * e[1] - d[1] * e[0]
    if abs(den) < .17 * np.linalg.norm(d) * np.linalg.norm(e):
        return None
    f = q[0] - p[0]
    return p[0] + d * (f[0] * e[1] - f[1] * e[0]) / den


def _faint_share(lab, solid, own, scale):
    """Share of the straight sides where product and background are almost the same bright tone."""
    h, w = solid.shape
    p = np.concatenate([s[2][::4] for s in own])
    nrm = np.concatenate([np.tile(np.array([d[1], -d[0]]), (len(s[2][::4]), 1)) for s in own for d in [_line_fit(s[2])[1]]])
    side = []
    for k in (4 * scale, -4 * scale):
        q = np.rint(p + k * nrm).astype(int)
        side.append(lab[np.clip(q[:, 1], 0, h - 1), np.clip(q[:, 0], 0, w - 1)])
    return float(((np.linalg.norm(side[0] - side[1], axis=1) < 20) & (side[0][:, 0] > 55) & (side[1][:, 0] > 55)).mean())


def _is_round(lab, grown, c, x, p, q, scale):
    """Whether the photo clearly shows background at the corner x where sides p and q meet.
    Cards, tins and phones have such round corners. White on light grey is never that clear.
    grown is the product mask, one pixel wider."""
    gap = float(np.sqrt(((c - x) ** 2).sum(1)).min())
    if gap <= 3.2 * scale:
        return False
    d, e = (p[1] - p[0]) / np.linalg.norm(p[1] - p[0]), (q[1] - q[0]) / np.linalg.norm(q[1] - q[0])
    out = (d - e) / max(1e-6, np.linalg.norm(d - e))
    reach = 3 * gap + 4
    h, w = grown.shape
    tri = np.rint(np.array([x, x - d * reach, x + e * reach])).astype(np.int32)
    x0, y0 = np.clip(tri.min(0), 0, (w - 1, h - 1))
    x1, y1 = np.clip(tri.max(0) + 1, 1, (w, h))
    around = np.s_[y0:y1, x0:x1]  # Only the part of the photo around the corner.
    wedge = np.zeros((y1 - y0, x1 - x0), np.uint8)
    cv2.fillPoly(wedge, [tri - np.array([x0, y0], np.int32)], 1)
    wedge[grown[around] > 0] = 0
    if wedge.sum() < 6:
        return False

    def look(points):
        i = np.rint(points).astype(int)
        ok = (i[:, 0] >= 0) & (i[:, 0] < w) & (i[:, 1] >= 0) & (i[:, 1] < h)
        return np.median(lab[i[ok, 1], i[ok, 0]], axis=0) if ok.any() else None

    steps = np.arange(3, 8) * scale
    outside = look(np.concatenate([x + out * steps[:, None], x - d * gap + out * steps[:, None], x + e * gap + out * steps[:, None]]))
    inside = look(x - out * (gap + steps[:, None]))
    if outside is None or inside is None:
        return False
    here = np.median(lab[around][wedge > 0], axis=0)
    return np.linalg.norm(inside - outside) >= 12 and np.linalg.norm(here - outside) < np.linalg.norm(here - inside)


def straight_edges(rgb, base):
    """Returns (alpha, band, colours) for flat-sided outlines, or None when there are none."""
    src = np.asarray(rgb.convert('RGB'))
    first = np.asarray(base.convert('L'), np.float32) / 255
    h, w = first.shape
    size = max(h, w)
    scale = max(1., size / 1024)
    solid = (cv2.GaussianBlur(first, (0, 0), .8 * scale) >= .5).astype(np.uint8)
    lab = cv2.cvtColor(src.astype(np.float32) / 255, cv2.COLOR_RGB2LAB)
    lab = cv2.GaussianBlur(lab, (0, 0), .6)
    grown = cv2.dilate(solid, np.ones((3, 3), np.uint8))
    outlines, _ = cv2.findContours(solid, cv2.RETR_CCOMP, cv2.CHAIN_APPROX_NONE)
    shapes, lines = [], []
    for c in outlines:
        c = c[:, 0]
        n = len(c)
        if n < .12 * size:
            continue
        seg = _segments(c, scale, size)
        frame = [_frame_side(p, w, h) for _, _, p, _ in seg]
        own = [s for s, side in zip(seg, frame) if side is None]
        free = int(((c > 1).all(1) & (c[:, 0] < w - 2) & (c[:, 1] < h - 2)).sum())
        if free < .12 * size:
            continue
        angles = _main_angles(own) if own else []
        if len(seg) < 3 or len(own) < 2 or not _is_boxy(own, angles, free):
            seg = _four_sides(c, scale, size)
            if seg is None:
                continue
            frame = [_frame_side(p, w, h) for _, _, p, _ in seg]
            own = [s for s, side in zip(seg, frame) if side is None]
            if len(own) < 2:
                continue
            angles = _main_angles(own)
        if _faint_share(lab, solid, own, scale) < .1:
            continue  # Easy to tell from the background, so matting already does it well.
        # Most boxes are rectangles, so the square direction is worth trying too.
        angles = angles + [t + np.pi / 2 for t in angles]
        fit = [side or _to_photo(lab, solid, s[2], scale, angles) for s, side in zip(seg, frame)]
        shape, rounds = [], 0
        for i, (a, b, _, _) in enumerate(seg):
            j = (i + 1) % len(seg)
            e = seg[j][0]
            e = e if e >= b else e + n
            x = _cross(fit[i], fit[j]) if e - b <= 16 * scale else None
            clear = x is not None and _is_round(lab, grown, c, x, fit[i], fit[j], scale)
            rounds += clear
            if x is not None and not clear and np.sqrt(((c - x) ** 2).sum(1)).min() <= 9 * scale:
                shape.append([x])
            else:  # A round corner or a curved part stays as it was found.
                shape.append([fit[i][1], *c[np.arange(b, e + 1) % n].astype(np.float64), fit[j][0]])
        if rounds >= max(2, .25 * len(seg)):
            continue  # Made with round corners and easy to tell from the background: matting does it better.
        for i in range(len(seg)):
            if frame[i] is None:
                lines.append((np.asarray(shape[i - 1][-1]), np.asarray(shape[i][0])))
        shapes.append(np.array([q for s in shape for q in s]))
    if not shapes:
        return None
    f = 4 if h * w <= 4_000_000 else 2
    big = np.zeros((h * f, w * f), np.uint8)
    fix = lambda p: np.rint(((np.asarray(p) + .5) * f - .5) * 16).astype(np.int32)
    # Even-odd fill keeps holes open and handles several products at once.
    cv2.fillPoly(big, [fix(s) for s in shapes], 255, cv2.LINE_8, 4)
    alpha = cv2.resize(big, (w, h), interpolation=cv2.INTER_AREA)
    mark = np.full((h, w), 255, np.uint8)
    for p, q in lines:
        cv2.line(mark, *[tuple(int(v) for v in np.rint(x * 16)) for x in (p, q)], 0, 1, cv2.LINE_8, 4)
    band = cv2.distanceTransform(mark, cv2.DIST_L2, 5) <= 12 * scale
    a, b = alpha[band] >= 128, first[band] >= .5
    if (a & b).sum() < .90 * max(1, (a | b).sum()):
        return None
    # Refill what matting removed inside the product, e.g. where two boxes meet.
    core = (alpha == 255) & (cv2.erode(first, np.ones((3, 3), np.uint8)) >= .9)
    band |= core
    # Edge pixels are mixed with the background: take their colour from just inside the product.
    inside = (alpha >= 128).astype(np.uint8)
    dist = cv2.distanceTransform(inside, cv2.DIST_L2, 5) - cv2.distanceTransform(1 - inside, cv2.DIST_L2, 5)
    soft = cv2.GaussianBlur(dist, (0, 0), 1.2)
    gy, gx = np.gradient(soft)
    norm = np.maximum(1e-3, np.hypot(gx, gy))
    move = np.clip(2.2 * min(scale, 1.6) + .5 - dist, 0, 6 * scale)
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    colours = cv2.remap(src, (xx + gx / norm * move).astype(np.float32), (yy + gy / norm * move).astype(np.float32),
                        cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE)
    return alpha, band, colours


def drop_slivers(before, after):
    """After a click removed a product: clears the thin line left around it, or None if there is none."""
    scale = max(1., max(after.shape) / 1024)
    gone = ((before >= 128) & (after < 128)).astype(np.uint8)
    n, lab, stats, _ = cv2.connectedComponentsWithStats((after > 0).astype(np.uint8), 8)
    if n < 2 or not gone.any():
        return None
    reach = int(round(3 * scale)) * 2 + 1
    touched = np.bincount(lab[cv2.dilate(gone, np.ones((reach, reach), np.uint8)) > 0], minlength=n)
    thick = np.zeros(n)
    np.maximum.at(thick, lab.ravel(), cv2.distanceTransform((after > 0).astype(np.uint8), cv2.DIST_L2, 5).ravel())
    area = stats[:, cv2.CC_STAT_AREA]
    thin = (touched >= .35 * area) & (thick <= 8 * scale) & (area <= .05 * gone.sum())
    thin[0] = False
    if not thin.any():
        return None
    out = after.copy()
    out[thin[lab]] = 0
    return out


def install_straight_edges():
    """Adds the step to the unchanged V5 engine inside this process only."""
    import cutout_v3 as v3
    import cutout_v4 as v4
    import v5_auto as v5
    import v5_policy as policy
    from PIL import Image
    fast_boundary, guarded_edges, output_rgba = policy.fast_boundary, policy.guarded_edges, v5.output_rgba
    now = {}

    def keep_first(base, *args):
        now.clear()
        now['base'] = base.copy()
        return fast_boundary(base, *args)

    def edges(rgb, mask, *args):
        colour, alpha = guarded_edges(rgb, mask, *args)
        base = now.pop('base', None)
        try:
            found = straight_edges(rgb, base) if base is not None and base.size == rgb.size else None
        except Exception as e:
            print(f'Straight edges skipped: {e}', flush=True)
            found = None
        if found is None:
            return colour, alpha
        new, band, colours = found
        a = np.array(alpha.convert('L'))
        a[band] = new[band]
        now['colours'] = (band, colours)
        alpha = Image.fromarray(a)
        alpha.info['straight'] = True  # The step for pale parts leaves these outlines alone.
        return colour, alpha

    def output(original, mask, colours=None):
        band = now.pop('colours', None) if colours is not None else None
        if band is not None:
            c = np.array(colours.convert('RGB'))
            c[band[0]] = band[1][band[0]]
            colours = Image.fromarray(c)
        return output_rgba(original, mask, colours)

    old_refine, old_smart = v3.Editor.refine, v4.Editor.apply_smart

    def redraw(editor, out, colour, alpha):
        result = Image.fromarray(colour).convert('RGBA')
        result.putalpha(Image.fromarray(alpha))
        editor.result = result
        fresh = editor.info(label=out.get('label', ''))
        out.update({k: v for k, v in fresh.items() if k not in ('seconds', 'label')})

    def refine(self, band, color):
        self.straight = False
        out = old_refine(self, band, color)
        try:
            found = straight_edges(self.rgb, self.base)
            self.straight = found is not None
            if found is not None:
                a, c = np.array(self.result.getchannel('A')), np.array(self.result.convert('RGB'))
                a[found[1]], c[found[1]] = found[0][found[1]], found[2][found[1]]
                redraw(self, out, c, np.minimum(a, np.asarray(self.original.getchannel('A'))))
        except Exception as e:
            print(f'Straight edges skipped: {e}', flush=True)
        return out

    def apply_smart(self, index):
        out = old_smart(self, index)
        try:
            if not self.smart_action:
                a = drop_slivers(np.asarray(self.smart_base[0].getchannel('A')), np.asarray(self.result.getchannel('A')))
                if a is not None:
                    redraw(self, out, np.array(self.result.convert('RGB')), a)
                    self.base = self.result.getchannel('A')
        except Exception as e:
            print(f'Leftover line kept: {e}', flush=True)
        return out

    policy.fast_boundary, policy.guarded_edges, v5.output_rgba = keep_first, edges, output
    v3.Editor.refine, v4.Editor.apply_smart = refine, apply_smart
