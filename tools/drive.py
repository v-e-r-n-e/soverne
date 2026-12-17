"""Original drive illustration for the capacity picker. Run in Blender 5, in a scratch directory."""

import sys
from math import cos, pi, sin
from pathlib import Path

import bpy as B
from mathutils import Vector

B.ops.wm.read_factory_settings(use_empty=True)
args = sys.argv[sys.argv.index("--") + 1 :]
capacity = int(args[0]) if args else 24
quality = int(args[1]) if len(args) > 1 else 1
plates = {1: 1, 8: 2, 24: 4}[capacity]
s = B.context.scene
s.render.engine = "CYCLES"
s.cycles.device = "CPU"
s.cycles.samples = 8 if not quality else 52
s.cycles.use_denoising = True
s.cycles.max_bounces = 5
s.render.resolution_percentage = 100
s.render.resolution_x = 1500 if quality else 800
s.render.resolution_y = 1224 if quality else 652
s.render.film_transparent = True
s.render.image_settings.file_format = "WEBP" if quality else "PNG"
s.render.image_settings.quality = 96
s.render.image_settings.color_mode = "RGBA"
s.render.filepath = str(Path("drive-" + str(capacity) + (".webp" if quality else ".png")).resolve())
s.view_settings.view_transform = "AgX"
s.view_settings.look = "AgX - Medium High Contrast"
w = B.data.worlds.new("Charcoal")
s.world = w
w.use_nodes = True
w.node_tree.nodes["Background"].inputs[0].default_value = (0.21, 0.24, 0.32, 1)
w.node_tree.nodes["Background"].inputs[1].default_value = 0.47


def mat(name, c, rough=0.33, metal=0, glow=0):
    m = B.data.materials.new(name)
    m.use_nodes = True
    n = m.node_tree.nodes["Principled BSDF"]
    n.inputs["Base Color"].default_value = (*c, 1)
    n.inputs["Roughness"].default_value = rough
    n.inputs["Metallic"].default_value = metal
    if glow:
        n.inputs["Emission Color"].default_value = (*c, 1)
        n.inputs["Emission Strength"].default_value = glow
    return m


def satin(name, c, rough=0.3, metal=0.8):
    m = mat(name, c, rough, metal)
    t = m.node_tree
    shader = t.nodes["Principled BSDF"]
    noise = t.nodes.new("ShaderNodeTexNoise")
    noise.inputs["Scale"].default_value = 350
    noise.inputs["Detail"].default_value = 3
    bump = t.nodes.new("ShaderNodeBump")
    bump.inputs["Strength"].default_value = 0.13
    bump.inputs["Distance"].default_value = 0.018
    t.links.new(noise.outputs["Fac"], bump.inputs["Height"])
    t.links.new(bump.outputs[0], shader.inputs["Normal"])
    return m


def media():
    m = mat("Polished data surface", (0.36, 0.39, 0.42), 0.22, 0.76)
    t = m.node_tree

    def node(name):
        return t.nodes.new("ShaderNode" + name)

    g = node("TexCoord")
    xyz = node("SeparateXYZ")
    t.links.new(g.outputs["Object"], xyz.inputs[0])

    def math(op, a, b):
        n = node("Math")
        n.operation = op
        for k, v in enumerate([a, b]):
            if isinstance(v, (float, int)):
                n.inputs[k].default_value = v
            else:
                t.links.new(v, n.inputs[k])
        return n.outputs[0]

    ang = math("ARCTAN2", xyz.outputs["Y"], xyz.outputs["X"])
    q = math("ADD", math("MULTIPLY", ang, 2), -0.54)
    f = math("ADD", math("MULTIPLY", math("SINE", q, 0), 0.5), 0.5)
    r = node("ValToRGB")
    r.color_ramp.interpolation = "EASE"
    r.color_ramp.elements[0].color = (0.014, 0.024, 0.049, 1)
    r.color_ramp.elements[1].color = (0.78, 0.84, 0.96, 1)
    for v, c in [
        (0.35, (0.046, 0.068, 0.11)),
        (0.68, (0.11, 0.15, 0.23)),
        (0.88, (0.4, 0.46, 0.56)),
        (0.945, (0.24, 0.32, 0.49)),
    ]:
        r.color_ramp.elements.new(v).color = (*c, 1)
    t.links.new(f, r.inputs[0])
    wave = node("TexWave")
    wave.wave_type = "RINGS"
    wave.rings_direction = "Z"
    wave.inputs["Scale"].default_value = 74
    t.links.new(g.outputs["Object"], wave.inputs["Vector"])
    sh = t.nodes["Principled BSDF"]
    mix = node("MixRGB")
    mix.blend_type = "MULTIPLY"
    mix.inputs[0].default_value = 0.13
    t.links.new(r.outputs[0], mix.inputs[1])
    t.links.new(wave.outputs[0], mix.inputs[2])
    t.links.new(mix.outputs[0], sh.inputs["Base Color"])
    t.links.new(mix.outputs[0], sh.inputs["Emission Color"])
    sh.inputs["Emission Strength"].default_value = 0.52
    return m


surface = media()
carbon = satin("Black oxide", (0.019, 0.024, 0.034), 0.38, 0.68)
dark = mat("Graphite", (0.01, 0.014, 0.02), 0.28, 0.5)
black = mat("Recess", (0.004, 0.005, 0.008), 0.75)
blue = mat("Activity LED", (0.007, 0.22, 1), 0.19, 0.38, 4.5)
ice = mat("Light guide", (0.16, 0.64, 1), 0.16, 0.3, 5)
ink = mat("Screenprint", (0.73, 0.77, 0.86), 0.44, 0.2, 0.26)
slate = satin("Titanium", (0.079, 0.105, 0.14), 0.32, 0.85)
steel = satin("Machine finish", (0.32, 0.38, 0.47), 0.27, 0.85)
alu = mat("Aluminum", (0.55, 0.61, 0.68), 0.19, 0.94)
chrome = mat("Bright edges", (0.7, 0.82, 0.92), 0.105, 0.99)
electric = mat("Blue anodized", (0.004, 0.11, 0.53), 0.27, 0.65, 0.4)
contact = mat("Brass", (0.73, 0.4, 0.089), 0.31, 0.9)


def finish(o, m, b=0.0, smooth=True):
    o.data.materials.append(m)
    if b > 0:
        mod = o.modifiers.new("Roundover", "BEVEL")
        mod.width = b
        mod.segments = 4 if b > 0.02 else 2
        mod.harden_normals = True
    if smooth:
        for p in o.data.polygons:
            p.use_smooth = True
        o.modifiers.new("Weighted", "WEIGHTED_NORMAL").keep_sharp = True
    return o


def cube(x, y, z, dx, dy, dz, m, b=0, ang=0):
    B.ops.mesh.primitive_cube_add(size=1, location=(x, y, z))
    o = B.context.object
    for v in o.data.vertices:
        v.co = (v.co.x * dx, v.co.y * dy, v.co.z * dz)
    o.rotation_euler.z = ang
    return finish(o, m, b)


def cylinder(x, y, z, r, d, m, b=0.0, n=80):
    B.ops.mesh.primitive_cylinder_add(vertices=n, radius=r, depth=d, location=(x, y, z))
    return finish(B.context.object, m, b)


def poly(pts, z, d, m, b=0.0):
    n = len(pts)
    verts = [(x, y, w) for w in (z - d / 2, z + d / 2) for x, y in pts]
    faces = [tuple(reversed(range(n))), tuple(range(n, 2 * n))] + [
        (i, (i + 1) % n, (i + 1) % n + n, i + n) for i in range(n)
    ]
    mesh = B.data.meshes.new(m.name)
    mesh.from_pydata(verts, [], faces)
    mesh.update()
    o = B.data.objects.new(m.name, mesh)
    s.collection.objects.link(o)
    return finish(o, m, b)


def ring(x, y, z, r, w, d, m, b=0.0, n=220, arc=None):
    start, end = arc or (0, 2 * pi)

    def vtx(t, rad):
        return x + cos(t) * rad, y + sin(t) * rad

    if arc:
        return poly(
            [vtx(start + (end - start) * i / n, r) for i in range(n + 1)]
            + [vtx(start + (end - start) * i / n, r - w) for i in range(n, -1, -1)],
            z,
            d,
            m,
            b,
        )
    vs = [
        (*vtx(2 * pi * i / n, rad), h)
        for rad, h in [(r, z - d / 2), (r, z + d / 2), (r - w, z + d / 2), (r - w, z - d / 2)]
        for i in range(n)
    ]
    faces = [
        (j * n + i, j * n + (i + 1) % n, (j + 1) % 4 * n + (i + 1) % n, (j + 1) % 4 * n + i)
        for i in range(n)
        for j in range(4)
    ]
    mesh = B.data.meshes.new("Annulus")
    mesh.from_pydata(vs, [], faces)
    mesh.update()
    o = B.data.objects.new("Annulus", mesh)
    s.collection.objects.link(o)
    return finish(o, m, b)


def plate(x, y, z, dx, dy, d, r, m, b=0.0):
    pts = []
    for i in range(4):
        a = i * pi / 2
        X = x + (dx / 2 - r) * [1, -1, -1, 1][i]
        Y = y + (dy / 2 - r) * [1, 1, -1, -1][i]
        for k in range(9):
            pts.append((X + r * cos(a + k * pi / 16), Y + r * sin(a + k * pi / 16)))
    return poly(pts, z, d, m, b)


def screw(x, y, z, r, bright=True):
    cylinder(x, y, z, r * 1.28, 0.018, black, 0.006, 48)
    cylinder(x, y, z + 0.011, r, 0.025, steel if bright else slate, 0.009, 48)
    cylinder(x, y, z + 0.024, r * 0.53, 0.005, black, 0.002, 6)
    cylinder(x, y, z + 0.026, r * 0.33, 0.005, dark, 0, 6)


def label(x, y, z, txt, size, mat=ink, ang=0, front=False):
    B.ops.object.text_add(location=(x, y, z))
    o = B.context.object
    data = o.data
    data.body = txt
    data.size = size
    data.font = B.data.fonts.load(
        "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", check_existing=True
    )
    data.align_x = "CENTER"
    data.align_y = "CENTER"
    data.space_character = 1.14
    data.materials.append(mat)
    o.rotation_euler = (pi / 2 if front else 0, 0, ang)


def look(o, t):
    o.rotation_euler = (Vector(t) - o.location).to_track_quat("-Z", "Y").to_euler()


def light(pos, energy, wid, len_, color, aim=(0.0, 0.2, 0.16)):
    B.ops.object.light_add(type="AREA", location=pos)
    l = B.context.object
    l.data.shape = "RECTANGLE"
    l.data.size = wid
    l.data.size_y = len_
    l.data.energy = energy
    l.data.color = color
    look(l, aim)


# Cast housing with a flush-machined lip, reliefs and activity lights.
plate(0, 0, -0.44, 3.9, 5.28, 0.28, 0.17, carbon, 0.038)
plate(0, 0, -0.22, 4.0, 5.38, 0.36, 0.18, carbon, 0.042)
plate(0, 0, -0.045, 4.012, 5.40, 0.078, 0.17, slate, 0.016)
plate(0, 0, -0.01, 3.99, 5.38, 0.03, 0.16, alu, 0.008)
plate(0, 0, 0.013, 3.94, 5.33, 0.034, 0.147, carbon, 0.009)
plate(0, 0, 0.037, 3.81, 5.20, 0.044, 0.142, dark, 0.013)
plate(0, 0, 0.065, 3.73, 5.10, 0.029, 0.15, carbon, 0.008)
for side in [-1, 1]:
    for yy in [-2.16, -0.14, 2.18]:
        cube(side * 1.966, yy, -0.31, 0.072, 0.53, 0.45, slate, 0.024)
        o = cylinder(side * 2.006, yy, -0.33, 0.091, 0.015, black, 0.003, 36)
        o.rotation_euler.y = pi / 2
        o = cylinder(side * 2.016, yy, -0.33, 0.063, 0.016, steel, 0.004, 32)
        o.rotation_euler.y = pi / 2
        o = cylinder(side * 2.026, yy, -0.33, 0.039, 0.012, black, 0, 6)
        o.rotation_euler.y = pi / 2
    for yy in [-2.42, -0.53, 2.43]:
        screw(side * 1.75, yy, 0.083, 0.079)
    for i in range(3):
        cube(side * 1.956, 0.01, -0.42 - 0.052 * i, 0.037, 4.67, 0.032, slate, 0.009)
cube(0, -2.684, -0.226, 3.5, 0.045, 0.282, dark, 0.018)
cube(0, -2.659, -0.467, 3.4, 0.041, 0.137, slate, 0.014)
for x in range(38):
    cube(-1.566 + x * 0.085, -2.681, -0.467, 0.045, 0.012, 0.081, black, 0.005)
for k in range(4):
    cube(
        -1.505 + 0.123 * k, -2.716, -0.223, 0.071, 0.02, 0.05, blue if k < plates else slate, 0.007
    )
    if k < plates:
        cube(-1.505 + 0.123 * k, -2.729, -0.22, 0.055, 0.007, 0.024, ice, 0.003)
label(0.99, -2.714, -0.21, str(capacity) + " TB", 0.19, ink, front=True)
label(-0.18, -2.714, -0.223, "ARCHIVE  /  01", 0.082, steel, front=True)
# Motor well and bearing.
cy = 0.629
for rad, height, thick, m in [
    (1.838, 0.09, 0.035, slate),
    (1.784, 0.114, 0.032, dark),
    (1.75, 0.132, 0.022, black),
]:
    cylinder(0, cy, height, rad, thick, m, 0.007, 244)
ring(0, cy, 0.157, 1.803, 0.022, 0.015, steel, 0.003)
cylinder(0, cy, 0.18, 0.56, 0.11, slate, 0.022, 128)
height = 0.234 + (plates - 1) * 0.182
cylinder(0, cy, height / 2 + 0.07, 0.39, height - 0.10, slate, 0.015, 128)
for j in range(plates):
    h = 0.234 + j * 0.182
    cylinder(0, cy, h, 1.723, 0.073, alu, 0.011, 288)
    ring(0, cy, h - 0.041, 1.705, 0.027, 0.014, blue, 0.003)
    ring(0, cy, h - 0.013, 1.725, 0.012, 0.019, blue, 0.002)
    cylinder(0, cy, h + 0.039, 1.705, 0.014, surface, 0.003, 288)
    ring(0, cy, h + 0.047, 1.684, 0.011, 0.003, chrome)
    ring(0, cy, h + 0.047, 1.657, 0.004, 0.003, chrome)
    for r in [0.656, 0.67, 0.72, 1.46, 1.473, 1.48]:
        ring(0, cy, h + 0.048, r, 0.003, 0.002, slate)
    ring(0, cy, h + 0.049, 0.56, 0.04, 0.006, steel, 0.001)
h = height + 0.048
cylinder(0, cy, h + 0.023, 0.516, 0.046, dark, 0.009, 135)
cylinder(0, cy, h + 0.064, 0.472, 0.088, steel, 0.015, 146)
ring(0, cy, h + 0.106, 0.45, 0.025, 0.018, chrome, 0.003)
ring(0, cy, h + 0.114, 0.274, 0.031, 0.014, carbon, 0.003)
cylinder(0, cy, h + 0.12, 0.224, 0.045, slate, 0.008, 96)
cylinder(0, cy, h + 0.144, 0.19, 0.011, alu, 0.003, 96)
for i in range(6):
    a = i * pi / 3 + 0.25
    screw(0.358 * cos(a), cy + 0.358 * sin(a), h + 0.11, 0.05, False)
screw(0, cy, h + 0.15, 0.068)

# Read/write assembly. A counterweight, arm and voice coil share one pivot.
ax, ay = 1.055, -1.475
ang = 2.358


def pivot(u, v):
    return ax + u * cos(ang) - v * sin(ang), ay + u * sin(ang) + v * cos(ang)


def piece(pts, z, d, m, b):
    return poly([pivot(u, v) for u, v in pts], z, d, m, b)


w = h + 0.142
for a1, a2, outer, wide, z, d, m in [
    (-1.688, 0.095, 0.993, 0.41, 0.182, 0.162, slate),
    (-1.588, 0.01, 0.951, 0.286, w * 0.53, w * 0.72, carbon),
    (-1.586, 0.003, 0.952, 0.314, w - 0.035, 0.075, slate),
    (-1.59, 0.015, 0.921, 0.177, w + 0.019, 0.036, steel),
]:
    ring(ax, ay, z, outer, wide, d, m, 0.011, 62, (a1, a2))
for u in [0.76]:
    for v in [-0.303, 0.303]:
        x, y = pivot(-u, v)
        cylinder(x, y, w / 2 + 0.037, 0.068, w + 0.057, steel, 0.006, 28)
        screw(x, y, w + 0.069, 0.047, False)
for k in range(4):
    piece(
        [
            (-0.2, -0.09),
            (-0.735, -0.275 + 0.029 * k),
            (-0.807, -0.15),
            (-0.807, 0.15),
            (-0.735, 0.275 - 0.029 * k),
            (-0.2, 0.09),
        ],
        w - 0.112 + k * 0.027,
        0.021,
        contact,
        0.008,
    )
for j in range(plates):
    z = 0.234 + j * 0.182 + 0.107
    piece(
        [
            (-0.13, -0.192),
            (0.11, -0.198),
            (1.27, -0.073),
            (1.69, -0.055),
            (1.69, 0.055),
            (1.27, 0.073),
            (0.11, 0.198),
            (-0.13, 0.192),
        ],
        z,
        0.083,
        steel,
        0.014,
    )
    piece(
        [(0.32, -0.119), (0.61, -0.099), (0.69, 0), (0.61, 0.099), (0.32, 0.119)],
        z + 0.043,
        0.004,
        dark,
        0.001,
    )
    for u, rad in [(0.83, 0.068), (1.082, 0.05), (1.268, 0.032)]:
        x, y = pivot(u, 0)
        cylinder(x, y, z + 0.045, rad, 0.006, black, 0.001, 32)
    piece(
        [
            (1.415, -0.035),
            (1.98, -0.058),
            (2.135, -0.018),
            (2.135, 0.018),
            (1.98, 0.058),
            (1.415, 0.035),
        ],
        z - 0.023,
        0.019,
        alu,
        0.004,
    )
    piece(
        [(1.53, -0.012), (2.078, -0.018), (2.078, 0.018), (1.53, 0.012)],
        z - 0.008,
        0.006,
        contact,
        0.002,
    )
    x, y = pivot(2.089, 0)
    cube(x, y, z - 0.036, 0.109, 0.108, 0.031, slate, 0.004, ang)
for rad, z, d, m in [
    (0.29, (w + 0.06) / 2, w - 0.032, slate),
    (0.264, w + 0.014, 0.062, alu),
    (0.198, w + 0.049, 0.035, dark),
    (0.156, w + 0.066, 0.04, steel),
]:
    cylinder(ax, ay, z, rad, d, m, 0.009)
screw(ax, ay, w + 0.086, 0.092, False)
plate(-0.58, -1.916, 0.131, 2.02, 1.069, 0.14, 0.095, slate, 0.03)
plate(-0.58, -1.916, 0.219, 1.924, 0.942, 0.066, 0.074, dark, 0.018)
for k in range(7):
    cube(0.343, -2.177 + 0.09 * k, 0.244, 0.18, 0.034, 0.042, contact, 0.006)
for k in range(10):
    cube(-1.353 + k * 0.039, -2.242, 0.258, 0.023, 0.078 + (k % 2) * 0.029, 0.015, steel, 0.004)
for k in range(3):
    poly(
        [
            (-1.32, -1.991 + 0.086 * k),
            (-1.054, -1.991 + 0.086 * k),
            (-0.93, -1.941 + 0.086 * k),
            (-1.196, -1.941 + 0.086 * k),
        ],
        0.267,
        0.018,
        blue,
        0.003,
    )
label(-0.38, -1.881, 0.265, "SOVEREIGN", 0.171)
label(-0.327, -2.227, 0.265, "VERNE.SH", 0.089, ink)
for x, y in [
    (-1.48, -1.007),
    (-0.83, -1.133),
    (0.385, -1.321),
    (1.553, -0.947),
    (-1.346, 2.244),
    (1.36, 2.245),
]:
    cylinder(x, y, 0.128, 0.139, 0.106, slate, 0.018, 52)
    screw(x, y, 0.182, 0.063)
light((-4.1, -4, 7), 602, 4.3, 2.3, (0.8, 0.911, 1.0))
light((-4.65, 2.27, 4.3), 220, 4.92, 0.82, (0.67, 0.795, 1.0))
light((2.05, 4.6, 3), 575, 4.9, 1.3, (0.22, 0.47, 1.0))
light((5, -1.54, 0.875), 98, 3.9, 0.3, (0.46, 0.64, 0.95))
light((-2.23, -4.5, -0.51), 51, 4, 0.6, (0.075, 0.302, 1.0))
light((0.26, -3.05, 4.86), 167, 0.56, 3.67, (0.89, 0.92, 1.0))
B.ops.object.camera_add(location=(7.99, -10.3, 9.3))
s.camera = cam = B.context.object
cam.data.type = "ORTHO"
cam.data.ortho_scale = 7.13
look(cam, (0, 0, -0.04))
B.ops.render.render(write_still=True)
