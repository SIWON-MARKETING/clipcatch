"""Uses the engine's three opinions to drop cut-off pieces of other objects and to close false holes.

When the first model is unsure, the V5 engine also asks a second model and MobileSAM, but it only
lets them settle larger areas. Two mistakes stay behind: a small part of an object next to the
product (a corner of a chocolate bar) and see-through spots inside it (a printed logo). The engine
also makes parts of a pale box half see-through where the second model was only unsure, and the
matting step then blurs the whole edge. Nothing changes when no second model ran, or when the
opinions do not agree.
"""
import cv2
import numpy as np


def _dot(r):
    return cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1))


def finish_objects(rgb, base, models, sams):
    """The engine settles what its models disagree about pixel by pixel, and only where MobileSAM agrees. MobileSAM
    draws such a second object, like a cap in a corner picture, full of gaps, so just half of it comes back.
    An object that one model sees as a whole, apart from the main product, is finished here when the result
    already holds a good part of it, more than one MobileSAM mask covers the rest and the photo shows no edge
    between the two. Returns the corrected alpha, or None."""
    h, w = base.shape
    k = min(1., 1024 / max(h, w))
    size = max(1, round(w * k)), max(1, round(h * k))
    small = lambda x: cv2.resize(x, size, interpolation=cv2.INTER_AREA)
    a, sams, look, out = small(base), [small(s.astype(np.uint8) * 255) >= 128 for s in sams], None, None
    n, lab, stats, _ = cv2.connectedComponentsWithStats((a > 25).astype(np.uint8), connectivity=8)
    if n < 2:
        return None
    main = lab == 1 + int(stats[1:, cv2.CC_STAT_AREA].argmax())
    for model in models:
        m = small(model)
        n, objects, stats, _ = cv2.connectedComponentsWithStats((m >= 128).astype(np.uint8), connectivity=8)
        for i in range(1, n):
            x, y, bw, bh, area = stats[i]
            if area < max(60, .001 * main.sum()):
                continue
            box = np.s_[max(0, y - 8):y + bh + 8, max(0, x - 8):x + bw + 8]
            whole = objects[box] == i
            if (whole & main[box]).sum() > .02 * main.sum():
                continue
            kept, lost = whole & (a[box] >= 128), whole & (m[box] >= 250) & (a[box] < 128)
            if kept.sum() < .25 * area or lost.sum() < .03 * area or sum(s[box][lost].mean() >= .8 for s in sams) < 2:
                continue
            if look is None:
                look = cv2.cvtColor(np.asarray(rgb.convert('RGB').resize(size, 2)).astype(np.float32) / 255, cv2.COLOR_RGB2LAB)
                look = cv2.GaussianBlur(look, (0, 0), 1)
            away, near = cv2.distanceTransformWithLabels((~kept).astype(np.uint8), cv2.DIST_L2, 5, labelType=cv2.DIST_LABEL_PIXEL)
            where = np.zeros(int(near.max()) + 1, np.int64)
            where[near[kept]] = np.flatnonzero(kept)
            at = np.flatnonzero(lost & (away > 3) & (away <= 6))
            if len(at) < 20:
                continue
            to = where[near.ravel()[at]]
            colour, wide = look[box].reshape(-1, 3), kept.shape[1]
            step = np.linalg.norm(colour[at] - colour[to], axis=1)
            # The same distances inside the kept part show how much the pattern of the object itself changes. That
            # counts when the cut is full of teeth, as no real outline is.
            cut = (kept & (cv2.dilate(lost.astype(np.uint8), np.ones((3, 3), np.uint8)) > 0)).sum()
            inside = np.flatnonzero(kept)
            inside = inside[np.linspace(0, len(inside) - 1, len(at)).astype(int)]
            yy, xx = inside // wide + at // wide - to // wide, inside % wide + at % wide - to % wide
            ok = (yy >= 0) & (yy < kept.shape[0]) & (xx >= 0) & (xx < wide)
            yy, xx, inside = yy[ok], xx[ok], inside[ok]
            ok = kept[yy, xx]
            usual = np.linalg.norm(colour[inside[ok]] - colour[yy[ok] * wide + xx[ok]], axis=1)
            usual = float(np.median(usual)) if len(usual) >= 20 and cut > 7 * np.sqrt(area) else 0.
            if np.median(step) > max(2.5, 1.25 * usual) or (step < max(5, 2 * usual)).mean() < .7:
                continue  # An edge: the object ends there, and the model took in something behind it.
            part = np.zeros(a.shape, np.uint8)
            part[box] = cv2.dilate(whole.astype(np.uint8), _dot(3))
            part = cv2.resize(part, (w, h), interpolation=cv2.INTER_NEAREST) > 0
            out = base.copy() if out is None else out
            out[part] = np.maximum(out, model)[part]
    return out


def settle(rgb, base, models, sams):
    """base is the alpha the engine settled on, models the alphas of its two models and sams the MobileSAM
    masks, all at the same size. Returns the corrected alpha, or None when nothing has to change."""
    h, w = base.shape
    scale = max(1., max(h, w) / 1024)
    n, lab, stats, _ = cv2.connectedComponentsWithStats((base > 25).astype(np.uint8), 8)
    if n < 2:
        return None
    area = stats[:, cv2.CC_STAT_AREA].astype(np.int64)
    area[0] = 0
    main = int(area.argmax())
    product = lab == main
    same = [((s & product).sum() / max(1, (s | product).sum()), s) for s in (s >= 128 for s in sams)]
    same = sorted((x for x in same if x[0] >= .75), key=lambda x: -x[0])
    if not same:
        return None
    out = base.copy()

    # Pieces: part of another object that one model sees as a whole, that is mostly missing here and that
    # MobileSAM does not count as the product either.
    pieces = [i for i in range(1, n) if i != main and area[i] <= .25 * area[main]]
    gone = np.zeros(n, bool)
    for model in models if pieces else ():
        m, objects = cv2.connectedComponents((model >= 128).astype(np.uint8), connectivity=8)
        whole = np.bincount(objects.ravel(), minlength=m)
        kept = np.bincount(objects.ravel(), base.ravel() / 255., minlength=m)
        with_product = np.bincount(objects[product], minlength=m)
        for i in pieces:
            x, y, bw, bh = stats[i, :4]
            box = np.s_[y:y + bh, x:x + bw]
            piece = lab[box] == i
            parts = np.bincount(objects[box][piece], minlength=m)
            parts[0] = 0
            o = int(parts.argmax())
            if parts[o] < .5 * area[i] or with_product[o] > .02 * area[main] or kept[o] >= .5 * whole[o]:
                continue
            if not any(s[box][piece].mean() > .1 for _, s in same):
                gone[i] = True
    if gone.any():
        # The faint haze around a piece goes with it, up to the product.
        near = cv2.dilate(product.astype(np.uint8), np.ones((3, 3), np.uint8)) > 0
        m, haze = cv2.connectedComponents(((base > 0) & ~near).astype(np.uint8), connectivity=8)
        out[(np.bincount(haze[gone[lab]], minlength=m) > 0)[haze] & ~near & (base > 0)] = 0

    new = finish_objects(rgb, out, models, [s for _, s in same])
    out = out if new is None else new

    # Holes: solid for one of the models and for MobileSAM, and not at the outline of either.
    r = int(round(4 * scale))
    solid = ((np.maximum(*models) >= 250) & same[0][1]).astype(np.uint8)
    solid = cv2.erode(solid, _dot(r), borderType=cv2.BORDER_CONSTANT, borderValue=1)
    n, spots, stats, _ = cv2.connectedComponentsWithStats(solid & (out < 250).astype(np.uint8), connectivity=8)
    close = stats[:, cv2.CC_STAT_AREA] <= .05 * area[main]
    close[0] = False
    if close.any():
        # A hole has the product around it. A spot out on a table is a scrap of something that was left out.
        away, near = cv2.distanceTransformWithLabels((~close[spots]).astype(np.uint8), cv2.DIST_L2, 5)
        spot_of = np.zeros(int(near.max()) + 1, np.int64)
        spot_of[near[close[spots]]] = spots[close[spots]]
        ring = (away > 0) & (away <= 7 * scale)
        around = spot_of[near[ring]]
        close &= np.bincount(around, out[ring] >= 128, minlength=n) >= .5 * np.maximum(1, np.bincount(around, minlength=n))
        out[close[spots]] = 255
    return None if np.array_equal(out, base) else out


def undo_half_removed(rgb, model, other, merged):
    """model and other are the alphas of the first and the second model, merged what the engine made of them.
    Brings back parts of the product that it took out although the other model did not call them background
    and the photo shows no edge towards the rest of the product, but one towards the background: the same
    surface simply goes on. Returns the corrected alpha, or None."""
    scale = max(1., max(merged.shape) / 1024)
    lost = ((model >= 200) & (merged.astype(np.int16) < model.astype(np.int16) - 30)).astype(np.uint8)
    lost = cv2.morphologyEx(lost, cv2.MORPH_CLOSE, np.ones((3, 3), np.uint8))
    n, lab, stats, _ = cv2.connectedComponentsWithStats(lost, connectivity=8)
    least = .0005 * (model >= 128).sum()
    r, look, out = int(round(5 * scale)), None, None
    for i in range(1, n):
        x, y, w, h, area = stats[i]
        unsure = (other[y:y + h, x:x + w][lab[y:y + h, x:x + w] == i] >= 40).mean()
        if area < least or unsure < .35:
            continue
        if look is None:
            look = cv2.cvtColor(np.asarray(rgb.convert('RGB')).astype(np.float32) / 255, cv2.COLOR_RGB2LAB)
            look = cv2.GaussianBlur(look, (0, 0), 2 * scale)
        box = np.s_[max(0, y - 2 * r):y + h + 2 * r, max(0, x - 2 * r):x + w + 2 * r]
        part = lab[box] == i
        away = cv2.distanceTransform((~part).astype(np.uint8), cv2.DIST_L2, 5)
        gy, gx = np.gradient(cv2.GaussianBlur(away, (0, 0), 1.5))
        ring = (away > r - 1) & (away <= r)

        def steps_into_part(start):
            """Colour change from every start pixel around the part to a pixel inside it."""
            yy, xx = np.nonzero(start & ring)
            size = np.maximum(np.hypot(gx[yy, xx], gy[yy, xx]), 1e-3)
            ty = np.clip(np.rint(yy - gy[yy, xx] / size * 2 * r), 0, part.shape[0] - 1).astype(int)
            tx = np.clip(np.rint(xx - gx[yy, xx] / size * 2 * r), 0, part.shape[1] - 1).astype(int)
            hit = part[ty, tx]
            return np.linalg.norm(look[box][yy, xx] - look[box][ty, tx], axis=1)[hit]

        inside = steps_into_part((merged[box] >= 250) & (model[box] >= 250))
        if len(inside) < max(20 * scale, .8 * np.sqrt(area)):
            continue
        if (inside < 2.5).mean() < (.5 if unsure > .9 else .7):
            continue  # There is an edge: another object, a shadow or a gap.
        outside = steps_into_part(model[box] < 50)
        if len(outside) and np.median(outside) < 1.8:
            continue  # It fades into the background just as well, so nothing says that it is the product.
        out = merged.copy() if out is None else out
        near = away <= 3 * r
        out[box][near] = np.maximum(out[box], model[box])[near]
    return out


def install_second_opinion():
    """Adds the step to the unchanged V5 engine inside this process only."""
    import cutout_v4 as v4
    import v5_auto as v5
    import v5_policy as policy
    from PIL import Image
    fast_boundary, run_bire = policy.fast_boundary, v5.run_bire
    primary, run, consensus = policy.SessionCache.primary, v5.AutoEngine.run, policy.consensus
    now = {}

    def fresh_run(self, *args, **kw):
        now.clear()
        try:
            return run(self, *args, **kw)
        finally:
            now.clear()

    def first_model(self, rgb):
        now['first'], now['rgb'] = primary(self, rgb), rgb
        return now['first']

    def second_model(rgb):
        now['second'] = run_bire(rgb)
        return now['second']

    def agree(rgb, base, other, *args):
        merged, info = consensus(rgb, base, other, *args)
        try:
            if merged is not None and 'first' in now and 'second' in now:
                full = lambda m: np.asarray(m.convert('L').resize(rgb.size, Image.Resampling.BILINEAR))
                new = undo_half_removed(rgb, full(now['first']), full(now['second']), full(merged))
                merged = merged if new is None else Image.fromarray(new)
        except Exception as e:
            print(f'Half removed parts kept: {e}', flush=True)
        return merged, info

    def before_edges(base, ranker, sams, changed):
        try:
            if 'first' in now and 'second' in now and len(ranker.p) > 1:
                full = lambda m: np.asarray(m.convert('L').resize(base.size, Image.Resampling.BILINEAR))
                new = settle(now['rgb'], full(base), [full(now['first']), full(now['second'])],
                             [full(s[1]) for s in sams if s[2] >= .7])
                if new is not None:
                    base.paste(Image.fromarray(new))
                    getattr(v4.array_mask, 'clear', lambda: None)()
        except Exception as e:
            print(f'Second opinion skipped: {e}', flush=True)
        return fast_boundary(base, ranker, sams, changed)

    v5.run_bire, policy.consensus, policy.fast_boundary = second_model, agree, before_edges
    policy.SessionCache.primary, v5.AutoEngine.run = first_model, fresh_run
