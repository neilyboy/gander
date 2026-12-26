#!/usr/bin/env python3
"""Build a Gander "Slate" home screen for QLauncher.

Every option of the Scene studio preview maps to one argument:
  --scene  ridge|valley|shore|boreal|sienna|orbit   (any 16:9 picture in scenes/)
  --tone   dark|light|color
  --shape  circle|tile
  --size   s|m|l
  --names  on|off
The output is a plain QLauncher settings backup: layout, artwork and a silent
looping wallpaper. It holds no account, network or device information.
"""
import argparse, json, math, re, subprocess, time, zipfile
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

HERE = Path(__file__).resolve().parent
FONT = '/usr/share/fonts/truetype/roboto/unhinted/RobotoTTF/Roboto-Regular.ttf'
W, H, FPS, LOOP = 1920, 1080, 30, 88

# Launcher keys of the apps Gander can place on a home row.
APPS = {
    'tumbletv': ('Live TV', 'app:tv.vanilla.live/tv.vanilla.live.MainActivity'),
    'tiviate': ('Live TV', 'app:app.tiviate/app.tiviate.MainActivity'),
    'silo': ('Silo', 'app:org.siloserver.silo/org.siloserver.silo.tv.MainTvActivity'),
    'electriceel': ('YouTube', 'app:org.cygnusx1.electriceel.stable/com.liskovsoft.smartyoutubetv2.tv.ui.main.SplashActivity'),
}

# fg: text and glyphs. tile/edge: resting tile. ftile/ficon: selected tile.
# veil: colour and (top, middle, bottom) opacity laid over the scenery.
TONES = {
    'dark': dict(fg=(241, 242, 244), tile=(15, 16, 19, 158), edge=(255, 255, 255, 20), ftile=(241, 242, 244, 255),
                 ficon=(16, 18, 21), gray=True, gain=.6, contrast=1.18, sat=0, veil=((10, 11, 13), (.38, .2, .72), .42)),
    'light': dict(fg=(27, 29, 32), tile=(255, 255, 255, 150), edge=(0, 0, 0, 14), ftile=(27, 29, 32, 255),
                  ficon=(255, 255, 255), gray=True, gain=1.2, contrast=.8, sat=0, veil=((255, 255, 255), (.5, .42, .72), .42)),
    'color': dict(fg=(255, 255, 255), tile=(255, 255, 255, 46), edge=(255, 255, 255, 42), ftile=(255, 255, 255, 238),
                  ficon=(20, 22, 26), gray=False, gain=.84, contrast=1, sat=.82, veil=((8, 10, 14), (.3, .08, .6), .4)),
}
SIZES = {'s': 165, 'm': 204, 'l': 250}          # preview tile width on a 1920 screen
RATIOS = [16 / 9, 3 / 2, 4 / 3, 1, 2 / 3, 1 / 1.441]  # QLauncher card ratios, by setting index
GROW, GAP, LABEL, FONT_PX = 1.07, 15, 30, 22


def argb(r, g, b, a=255):
    """Signed ARGB with an even blue channel: QLauncher re-tints odd colours."""
    v = (a << 24) | (r << 16) | (g << 8) | (b & ~1)
    return v - (1 << 32) if v >= 1 << 31 else v


def wallpaper(scene, tone, out):
    """Render the drifting scenery. Only this step needs OpenCV and NumPy."""
    import cv2
    import numpy as np
    t = TONES[tone]
    src = cv2.resize(cv2.imread(str(HERE / 'scenes' / (scene + '.jpg'))), (W, H), interpolation=cv2.INTER_LANCZOS4).astype(np.float32) / 255
    if t['gray']:
        src = cv2.cvtColor(src, cv2.COLOR_BGR2GRAY)[:, :, None]
    else:
        g = cv2.cvtColor(src, cv2.COLOR_BGR2GRAY)[:, :, None]
        src = g + (src - g) * t['sat']
    src = np.clip((src * t['gain'] - .5) * t['contrast'] + .5, 0, 1)
    src = (src * 255).astype(np.uint8)
    color, (top, mid, bottom), knee = t['veil']
    y = np.linspace(0, 1, H, dtype=np.float32)
    alpha = np.where(y < knee, top + (mid - top) * y / knee, mid + (bottom - mid) * (y - knee) / (1 - knee))[:, None, None]
    veil = np.array(color[::-1], np.float32)[None, None, :] if not t['gray'] else np.float32(sum(color) / 3)
    # A fixed fine grain keeps the dark sky from banding on a TV panel.
    grain = np.random.default_rng(7).normal(0, 1.1, (H, W, 1)).astype(np.float32)
    add = veil * alpha + grain
    keep = 1 - alpha
    enc = subprocess.Popen(['ffmpeg', '-loglevel', 'error', '-y', '-f', 'rawvideo', '-s', f'{W}x{H}', '-pix_fmt',
                            'gray' if t['gray'] else 'bgr24', '-r', str(FPS), '-i', '-', '-an', '-c:v', 'libx264', '-preset', 'medium',
                            '-crf', '21', '-pix_fmt', 'yuv420p', '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-color_range', 'tv', '-g', str(FPS * 2), '-movflags', '+faststart', str(out)], stdin=subprocess.PIPE)
    n = FPS * LOOP
    for i in range(n):
        e = (1 - math.cos(math.tau * i / n)) / 2          # eases out and back, so the loop has no seam
        s = 1.01 + .07 * e
        m = np.float32([[s, 0, W / 2 * (1 - s) - .012 * W * s * e], [0, s, H / 2 * (1 - s) - .006 * H * s * e]])
        f = cv2.warpAffine(src, m, (W, H), flags=cv2.INTER_CUBIC, borderMode=cv2.BORDER_REFLECT)
        if f.ndim == 2:
            f = f[:, :, None]
        enc.stdin.write(np.clip(f.astype(np.float32) * keep + add, 0, 255).astype(np.uint8).tobytes())
    enc.stdin.close()
    assert enc.wait() == 0


def layout(shape, size, names):
    """Pick the launcher card that fits the artwork with the least spare room."""
    tw = SIZES[size] * (.76 if shape == 'circle' else 1)
    th = tw if shape == 'circle' else tw * 3 / 4
    need_w, need_h = tw * GROW, th * GROW + (GAP + LABEL if names else 0)
    best = None
    for ratio_index, r in enumerate(RATIOS):
        for step in range(5, 16):
            ch = math.floor(180 * step / 10 / 2) * 2
            cw = ch * r
            if cw + .5 < need_w or ch + .5 < need_h:
                continue
            score = (cw - need_w) * 3 + (ch - need_h)
            if best is None or score < best[0]:
                best = (score, ratio_index, step / 10, cw, ch)
    _, ratio_index, card_size, cw, ch = best
    spacing = max(1, min(16, round((25 - (cw - tw)) / 2)))
    return dict(tw=tw, th=th, cw=cw, ch=ch, ratio=ratio_index, size=card_size, spacing=spacing)


def monogram(title, px=256):
    """Initials for an app without its own glyph, e.g. "Prime Video" -> PV."""
    words = [w for w in re.split(r'[^A-Za-z0-9]+', title) if w]
    text = ''.join(w[0] for w in words[:2]).upper() or '?'
    if title.rstrip().endswith('+') and len(text) < 2:
        text += '+'
    medium = FONT.replace('Regular', 'Medium')
    font = ImageFont.truetype(medium if Path(medium).exists() else FONT, round(px * (.78 if len(text) == 1 else .56)))
    im = Image.new('L', (px, px), 0)
    ImageDraw.Draw(im).text((px / 2, px / 2), text, font=font, anchor='mm', fill=255)
    return im


def icon(app, title, tone, shape, names, g, out, k=2):
    """Animated artwork: frame one is the resting tile, the last is the selected one."""
    t = TONES[tone]
    cw, ch, tw, th = (round(v * k) for v in (g['cw'], g['ch'], g['tw'], g['th']))
    glyph_file = HERE / 'glyphs' / (app + '.png')
    glyph = Image.open(glyph_file).getchannel('A') if glyph_file.exists() else monogram(title)
    font = ImageFont.truetype(FONT, FONT_PX * k)
    while names and font.getlength(title) > cw - 4 * k and font.size > 12 * k:
        font = ImageFont.truetype(FONT, font.size - 1)
    mix = lambda a, b, p: tuple(round(x + (y - x) * p) for x, y in zip(a, b))
    frames = []
    for p in (0, .3, .6, .82, .94, 1):
        im = Image.new('RGBA', (cw, ch), (0, 0, 0, 0))
        s = 1 + (GROW - 1) * p
        w, h = tw * s, th * s
        cx, cy = cw / 2, th * GROW / 2
        box = (cx - w / 2, cy - h / 2, cx + w / 2, cy + h / 2)
        layer = Image.new('RGBA', (cw * 2, ch * 2), (0, 0, 0, 0))        # drawn at double size for clean edges
        d = ImageDraw.Draw(layer)
        big = tuple(v * 2 for v in box)
        radius = h if shape == 'circle' else .1 * tw * s * 2
        d.rounded_rectangle(big, radius, fill=mix(t['tile'], t['ftile'], p), outline=mix(t['edge'], t['edge'][:3] + (0,), p), width=2)
        im.alpha_composite(layer.resize((cw, ch), Image.Resampling.LANCZOS))
        gs = round(tw * (.42 if shape == 'circle' else .34) * s)
        mark = Image.new('RGBA', (gs, gs), mix(t['fg'], t['ficon'], p) + (255,))
        mark.putalpha(glyph.resize((gs, gs), Image.Resampling.LANCZOS))
        im.alpha_composite(mark, (round(cx - gs / 2), round(cy - gs / 2)))
        if names:
            text = Image.new('RGBA', (cw, ch), (0, 0, 0, 0))
            ImageDraw.Draw(text).text((cx, th * GROW + (GAP + LABEL / 2) * k), title, font=font, anchor='mm', fill=t['fg'] + (round(255 * (.62 + .38 * p)),))
            im.alpha_composite(text)
        frames.append(im)
    # The selected frame is held for an hour, so it stays put however the player ends a loop.
    frames[0].save(out, save_all=True, append_images=frames[1:], duration=[30] * 5 + [3600000], loop=1, lossless=True, method=6)


def build(scene, tone, shape, size, names, apps, out, video=None, clock_left=True):
    t, g = TONES[tone], layout(shape, size, names)
    work = Path(out).resolve().parent / 'slate-work'
    work.mkdir(parents=True, exist_ok=True)
    video = Path(video) if video else work / f'{scene}-{tone}.mp4'
    if not video.exists():
        wallpaper(scene, tone, video)
    grid = g['ch'] + 4 * g['spacing']
    top = (H - 62 - g['ch'] - 2 * g['spacing']) / H        # card bottom sits 62 px above the edge
    settings = {
        'appearance.accent': argb(*t['fg']), 'clock.show': True, 'clock.size': 24, 'clock.left': clock_left, 'general.check_updates': False, 'clock.format_line2': '--EEE, MMM d--', 'clock.color': argb(*t['fg']),
        'status_bar.icon_color': argb(*t['fg']), 'status_bar.show_connectivity': True, 'status_bar.icon_size': .7,
        'categories.show_title': False, 'categories.show_icon': False, 'categories.start_margin': .04, 'categories.end_margin': .96,
        'categories.top_margin': round(min(top, (H - grid - 35) / H), 2), 'categories.tint_custom_icons': False,
        'cards.show_title': False, 'cards.size': g['size'], 'cards.spacing': g['spacing'], 'cards.rounded_corners': 0.0,
        'cards.tv_ratio': g['ratio'], 'cards.mobile_ratio': g['ratio'], 'cards.background': argb(0, 0, 0, 1), 'cards.ripple': False,
        'cards.loop_limit': 1, 'focus.scale': 1, 'focus.effect': 0, 'focus.animation': 0, 'focus.color_override': 0,
        'wallpaper.provider': '78edbc3e-7e0e-49b6-8bf0-3787ee67b1c8', 'wallpaper.shadow_opacity': 0.0, 'wallpaper.video_volume': 0.0,
        'idle.timeout': 3.0, 'idle.opacity': .65, 'idle.keep_clock': True, 'internal.default_category_id': 23,
    }
    with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED) as z:
        j = lambda n, d: z.writestr(n + '.json', json.dumps(d))
        j('manifest', dict(format='qlauncher-backup', formatVersion=1, kind='settings', name='Slate', author='Gander', createdAt=int(time.time() * 1000)))
        j('settings', settings)
        j('categories', dict(lastUserId=23, categories=[dict(id=23, type=0, title='Gander', items=[APPS[a][1] for a in apps], hasMovingSelection=True, isAppTitleHidden=True)]))
        j('apps', dict(items={APPS[a][1]: dict(title=APPS[a][0], iconUri=f'file://qlauncher-files:/icons/{a}.webp') for a in apps}))
        for a in apps:
            art = work / f'{a}.webp'
            icon(a, APPS[a][0], tone, shape, names, g, art)
            z.write(art, f'assets/icons/{a}.webp')
        z.write(video, f'assets/theme/wallpapers/{scene}.mp4', zipfile.ZIP_STORED)
    return g, settings


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--scene', default='ridge')
    p.add_argument('--tone', default='dark', choices=TONES)
    p.add_argument('--shape', default='circle', choices=['circle', 'tile'])
    p.add_argument('--size', default='s', choices=SIZES)
    p.add_argument('--names', default='on', choices=['on', 'off'])
    p.add_argument('--apps', default='tumbletv,silo,electriceel')
    p.add_argument('--out', default='Slate.qlbackup')
    p.add_argument('--video', help='use this already rendered wallpaper instead of rendering one')
    p.add_argument('--titles', default='', help='custom names, as id=Name pairs separated by commas')
    p.add_argument('--clock', default='left', choices=['left', 'right'])
    p.add_argument('--extra', action='append', default=[], metavar='ID|NAME|PACKAGE/ACTIVITY',
                   help='place another app on the row; it gets glyphs/ID.png or its initials')
    p.add_argument('--wallpaper-only', action='store_true', help='render the wallpaper to --out and stop')
    a = p.parse_args()
    if a.wallpaper_only:
        wallpaper(a.scene, a.tone, a.out)
        raise SystemExit
    for extra in a.extra:
        key, title, component = (extra.split('|') + ['', ''])[:3]
        if key and '/' in component:
            pkg, _, cls = component.partition('/')
            APPS[key] = (title.strip()[:32] or key, f"app:{pkg}/{pkg + cls if cls.startswith('.') else cls}")
    for pair in filter(None, a.titles.split(',')):
        key, _, title = pair.partition('=')
        if key in APPS and title.strip():
            APPS[key] = (title.strip()[:32], APPS[key][1])
    g, s = build(a.scene, a.tone, a.shape, a.size, a.names == 'on', a.apps.split(','), a.out, a.video, a.clock == 'left')
    print(json.dumps(dict(card=[round(g['cw']), g['ch']], ratio=g['ratio'], size=g['size'], spacing=g['spacing'], top=s['categories.top_margin'])))
