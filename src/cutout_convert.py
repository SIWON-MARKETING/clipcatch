"""Makes the lighter model files for the graphics card from the official models, once during installation.

ClipCatch feeds this file to the installed Python on stdin: engine folder and output folder are the arguments. The
result is the same byte for byte on every PC; ClipCatch checks it. Which file is for what: LIGHT in cutout_fast.py.
"""
import sys
import warnings
from pathlib import Path

import numpy as np
import onnx
from onnx import TensorProto, helper as h, numpy_helper as nh, shape_inference


def constant(out, name, values):
    out.append(h.make_node('Constant', [], [name], name, value=nh.from_array(np.array(values, np.int64), name)))
    return name


def users(graph):
    use = {}
    for n in graph.node:
        for x in n.input:
            use.setdefault(x, []).append(n)
    return use


def split_heads(m, step=3):
    """The whole-picture attention steps run three heads at a time instead of all twelve at once. The heads do not
    depend on each other, so the result stays the same with much less temporary data."""
    g = m.graph
    for n in g.node:  # No shape in this model holds a zero, so this changes nothing in the result.
        for a in n.attribute:
            if n.op_type == 'Reshape' and a.name == 'allowzero':
                a.i = 0
    shape = {v.name: [d.dim_value for d in v.type.tensor_type.shape.dim]
             for v in shape_inference.infer_shapes(m, data_prop=True).graph.value_info}
    by, use = {o: n for n in g.node for o in n.output}, users(g)
    replaced, drop = {}, set()

    def big_first(n):
        a, b = n.input
        return (a, b) if len(shape.get(a) or []) == 4 else (b, a)

    for s in [n for n in g.node if n.op_type == 'Softmax']:
        d = shape.get(s.output[0]) or []
        if len(d) != 4 or d[1] * d[2] * d[3] < 100e6:
            continue
        p, o = by[s.input[0]], use[s.output[0]]
        assert p.op_type == 'MatMul' and len(o) == 1 and o[0].op_type == 'MatMul'
        assert o[0].input[0] == s.output[0] and len(use[p.output[0]]) == 1
        o = o[0]
        q, t = by[p.input[0]], by[p.input[1]]
        assert q.op_type == t.op_type == 'Mul' and all(len(use[x.output[0]]) == 1 for x in (q, t))
        new, outs, P = [], [], s.name + '_h'
        ax = constant(new, P + 'ax', [1])
        for i in range(0, d[1], step):
            a, b = constant(new, f'{P}a{i}', [i]), constant(new, f'{P}b{i}', [min(i + step, d[1])])
            r = f'{P}{i}_'
            for w, x in (('q', q), ('t', t)):
                v, c = big_first(x)
                new += [h.make_node('Slice', [v, a, b, ax], [r + w + 's'], r + w + 'sn'),
                        h.make_node('Mul', [r + w + 's', c], [r + w], r + w + 'n')]
            new += [h.make_node('MatMul', [r + 'q', r + 't'], [r + 'm'], r + 'mn'),
                    h.make_node('Softmax', [r + 'm'], [r + 'p'], r + 'pn', axis=-1),
                    h.make_node('Slice', [o.input[1], a, b, ax], [r + 'v'], r + 'vn'),
                    h.make_node('MatMul', [r + 'p', r + 'v'], [r + 'o'], r + 'on')]
            outs.append(r + 'o')
        new.append(h.make_node('Concat', outs, list(o.output), P + 'cat', axis=1))
        replaced[id(o)] = new
        drop |= {id(x) for x in (s, p, q, t)}
    nodes = []
    for n in g.node:
        if id(n) not in drop:
            nodes.extend(replaced.get(id(n), [n]))
    del g.node[:]
    g.node.extend(nodes)
    del g.value_info[:]
    return m


def split_kernels(m):
    """The 7x7 deformable convolutions of the two largest decoder stages run one kernel row at a time (7 x 1/7 of
    the data) instead of all 49 kernel positions at once. The result stays the same."""
    g = m.graph
    init = {x.name: x for x in g.initializer}
    const = {n.output[0]: n for n in g.node if n.op_type == 'Constant'}
    by, use = {n.output[0]: n for n in g.node}, users(g)
    drop, new = set(), []

    def value(x):
        return nh.to_array(init[x]) if x in init else nh.to_array(const[x].attribute[0].t)

    for s in [n for n in g.node if n.op_type == 'Sum' and len(n.input) == 4]:
        P = s.name.rsplit('/', 1)[0] + '/lean_'
        mod = use[s.output[0]]
        assert len(mod) == 1 and mod[0].op_type == 'Mul'
        mod = mod[0]
        r1 = use[mod.output[0]][0]
        tr = use[r1.output[0]][0]
        r2 = use[tr.output[0]][0]
        cv = use[r2.output[0]][0]
        assert (r1.op_type, tr.op_type, r2.op_type, cv.op_type) == ('Reshape', 'Transpose', 'Reshape', 'Conv')
        B, C, kh, kw, H, W = value(r1.input[1]).tolist()
        if kh != 7 or H < 128:
            continue
        assert kw == 7 and list(h.get_attribute_value(tr.attribute[0])) == [0, 1, 4, 2, 5, 3] and len(cv.input) == 2
        parts = []
        for mu in s.input:
            mu = by[mu]
            w, v = mu.input
            assert mu.op_type == 'Mul' and value(by[v].input[1]).tolist() == [B, 1, C, 49, H, W]
            t = by[by[v].input[0]]
            gn = by[t.input[0]]
            assert t.op_type == 'Transpose' and gn.op_type == 'GatherND'
            parts.append((w, gn.input[0], gn.input[1], by[v], t, gn, mu))
        weight = value(cv.input[1])
        O = weight.shape[0]
        assert weight.shape == (O, C, 7, 7)
        modw = [x for x in mod.input if x != s.output[0]][0]
        ax3, ax2 = constant(new, P + 'ax3', [3]), constant(new, P + 'ax2', [2])
        shp, flat, acc = constant(new, P + 'shape', [B, 1, C, 7, H, W]), constant(new, P + 'flat', [B, C * 7, H, W]), None
        for i in range(7):
            a, b = constant(new, f'{P}a{i}', [7 * i]), constant(new, f'{P}b{i}', [7 * i + 7])
            fa, fb = constant(new, f'{P}fa{i}', [7 * i * H * W]), constant(new, f'{P}fb{i}', [(7 * i + 7) * H * W])
            tot = None
            for j, (w, data, idx, *_) in enumerate(parts):
                q = f'{P}{i}_{j}_'
                new.extend([h.make_node('Slice', [idx, fa, fb, ax2], [q + 'idx'], q + 's'),
                            h.make_node('GatherND', [data, q + 'idx'], [q + 'g'], q + 'gn', batch_dims=2),
                            h.make_node('Transpose', [q + 'g'], [q + 't'], q + 'tn', perm=[0, 1, 3, 2]),
                            h.make_node('Reshape', [q + 't', shp], [q + 'r'], q + 'rn'),
                            h.make_node('Slice', [w, a, b, ax3], [q + 'w'], q + 'wn'),
                            h.make_node('Mul', [q + 'w', q + 'r'], [q + 'm'], q + 'mn')])
                if tot is None:
                    tot = q + 'm'
                else:
                    new.append(h.make_node('Add', [tot, q + 'm'], [q + 'sum'], q + 'sn'))
                    tot = q + 'sum'
            q = f'{P}{i}_'
            row = np.ascontiguousarray(weight[:, :, i, :].reshape(O, C * 7, 1, 1))
            g.initializer.append(nh.from_array(row, q + 'weight'))
            new.extend([h.make_node('Slice', [modw, a, b, ax3], [q + 'mod'], q + 'ms'),
                        h.make_node('Mul', [tot, q + 'mod'], [q + 'x'], q + 'mm'),
                        h.make_node('Reshape', [q + 'x', flat], [q + 'f'], q + 'fr'),
                        h.make_node('Conv', [q + 'f', q + 'weight'], [q + 'c'], q + 'conv', kernel_shape=[1, 1]),
                        h.make_node('Cast', [q + 'c'], [q + 'c32'], q + 'cast', to=TensorProto.FLOAT)])
            if acc is None:
                acc = q + 'c32'
            else:
                new.append(h.make_node('Add', [acc, q + 'c32'], [q + 'acc'], q + 'an'))
                acc = q + 'acc'
        to = TensorProto.FLOAT16 if weight.dtype == np.float16 else TensorProto.FLOAT
        new.append(h.make_node('Cast', [acc], list(cv.output), P + 'out', to=to))
        for *_, rv, t, gn, mu in parts:
            drop |= {id(rv), id(t), id(gn), id(mu)}
        drop |= {id(x) for x in (s, mod, r1, tr, r2, cv)}
    keep = [n for n in g.node if id(n) not in drop] + new
    made = {o: n for n in keep for o in n.output}
    order, state = [], {}
    for o in [x.name for x in g.output]:
        stack = [made[o]]
        while stack:
            n = stack[-1]
            if state.get(id(n)) == 2:
                stack.pop()
                continue
            todo = [made[x] for x in n.input if x and x in made and state.get(id(made[x])) != 2]
            if todo:
                state[id(n)] = 1
                stack.extend(reversed(todo))
            else:
                state[id(n)] = 2
                order.append(n)
                stack.pop()
    del g.node[:]
    g.node.extend(order)
    used = {x for n in order for x in n.input}
    kept = [x for x in g.initializer if x.name in used]
    del g.initializer[:]
    g.initializer.extend(kept)
    del g.value_info[:]
    return m


def half_vitmatte(m):
    from onnxconverter_common import float16
    block = float16.DEFAULT_OP_BLOCK_LIST + ['LayerNormalization', 'Softmax']
    return float16.convert_float_to_float16(m, keep_io_types=True, op_block_list=block)


def half_birefnet(m):
    from onnxruntime.transformers.float16 import convert_float_to_float16
    return split_kernels(convert_float_to_float16(m, keep_io_types=True, disable_shape_infer=True))


def main():
    warnings.filterwarnings('ignore')
    cache, out = Path(sys.argv[1]) / 'cache', Path(sys.argv[2])
    out.mkdir(parents=True, exist_ok=True)
    for source, name, change in (('v2/vitmatte-small-distinctions-646.onnx', 'vit_fp16.onnx', half_vitmatte),
                                 ('v2/ben3.onnx', 'ben3_heads.onnx', split_heads),
                                 ('birefnet/BiRefNet-matting-epoch_100.onnx', 'bire_fp16_rows.onnx', half_birefnet)):
        part = out / (name + '.part')
        onnx.save(change(onnx.load(cache / source)), part)
        part.replace(out / name)
        print('made', name, flush=True)


if __name__ == '__main__':
    main()
