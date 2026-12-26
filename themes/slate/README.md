# Slate home screen

`slate.py` builds a QLauncher settings backup from the choices offered in the Scene studio preview.

```
python3 slate.py --scene ridge --tone dark --shape circle --size s --names on --out Slate.qlbackup
```

| Option | Values | Default |
| --- | --- | --- |
| `--scene` | `ridge`, `valley`, `shore`, `boreal`, `sienna`, `orbit`, or any 16:9 JPEG added to `scenes/` | `ridge` |
| `--tone` | `dark`, `light`, `color` | `dark` |
| `--shape` | `circle`, `tile` | `circle` |
| `--size` | `s`, `m`, `l` | `s` |
| `--names` | `on`, `off` | `on` |
| `--apps` | comma-separated keys from `APPS` in `slate.py`, in row order | `tumbletv,silo,electriceel` |

What it produces:

- A silent 88-second looping wallpaper: the scene drifts slowly out and back, with the tone and a soft veil baked in.
- One animated icon per app. The first frame is the resting tile; the launcher plays the rest when the tile is selected, ending on the inverted tile. Names are drawn into the artwork so every tile keeps its name.
- Layout settings that fit the launcher's card to the artwork, a small clock with a half-size date line, and no zoom or glow on focus.

`clock.left` puts the clock at the top left. It needs the launcher build from the `gander/clock-left` branch of https://github.com/neilyboy/qlauncher; the stock launcher ignores the setting and keeps the clock on the right.

Requires Python 3 with Pillow, NumPy and OpenCV, `ffmpeg`, and the Roboto font. The output holds no account, network or device information.

Glyphs are from Material Design Icons (see `glyphs/LICENSE`). The scenes are generated images.

## Used by Box setup

Gander's Box setup screen runs `slate.py` for you. The drifting wallpapers are
large, so they are not in the repository: Gander downloads the one it needs
from the `slate-wallpapers-1` release the first time and keeps it under
`themes/slate/` in its data folder. Apps without a drawn glyph get their
initials.
