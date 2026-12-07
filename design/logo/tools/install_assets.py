"""Copy the kit into the places the product actually uses it.

Web:     web/public/* + the <head> links in web/index.html are handled there.
Desktop: build/appicon.png, build/windows/icon.ico, build/darwin/icons.icns,
         build/ios/icon.png, build/android mipmaps, build/appicon.icon vector.
Mobile:  apps/mobile iOS app icon and launch logo, Android launcher, adaptive and
         splash icons, HarmonyOS layered icon and start window icon.

Run: python design/logo/tools/install_assets.py [web] [desktop] [mobile]   (default: all)
"""

from __future__ import annotations

import json
import shutil
import sys
from io import BytesIO
from pathlib import Path

from PIL import Image

import raster
from kit import FIN_H, FIN_W, INK, KIT, PAPER, fin_path, lockup_stacked, svg, tile_svg

ROOT = KIT.parent
REPO = ROOT.parent.parent
DESKTOP = REPO / "apps" / "desktop" / "build"
WEB = REPO / "web" / "public"
MOBILE = REPO / "apps" / "mobile"


def web() -> None:
    WEB.mkdir(parents=True, exist_ok=True)
    mapping = {
        "../favicon.ico": "favicon.ico",
        "favicon.svg": "favicon.svg",
        "favicon-16.png": "favicon-16.png",
        "favicon-32.png": "favicon-32.png",
        "apple-touch-icon.png": "apple-touch-icon.png",
        "icon-192.png": "icon-192.png",
        "icon-512.png": "icon-512.png",
        "icon-maskable-512.png": "icon-maskable-512.png",
        "../site.webmanifest": "site.webmanifest",
    }
    for src, dst in mapping.items():
        shutil.copyfile((KIT / "web" / src).resolve(), WEB / dst)
        print(f"web/public/{dst}")


def desktop() -> None:
    # Wails uses appicon.png as the source for generated platform icons
    (DESKTOP / "appicon.png").write_bytes((KIT / "png" / "app-icon-1024.png").read_bytes())
    (DESKTOP / "windows" / "icon.ico").write_bytes((KIT / "favicon.ico").read_bytes())
    (DESKTOP / "darwin" / "icons.icns").write_bytes((KIT / "app.icns").read_bytes())
    (DESKTOP / "ios" / "icon.png").write_bytes((KIT / "png" / "app-icon-1024.png").read_bytes())

    for density, size in (("mdpi", 48), ("hdpi", 72), ("xhdpi", 96), ("xxhdpi", 144), ("xxxhdpi", 192)):
        res = DESKTOP / "android" / "app" / "src" / "main" / "res" / f"mipmap-{density}"
        if res.exists():
            for name in ("ic_launcher.png", "ic_launcher_round.png"):
                (res / name).write_bytes(raster_bytes(tile_svg(), size))
    for path in [DESKTOP / "appicon.png", DESKTOP / "windows" / "icon.ico", DESKTOP / "darwin" / "icons.icns"]:
        print(f"apps/desktop/{path.relative_to(DESKTOP).as_posix()}")

    # macOS 26 Icon Composer template: keep the viewBox, swap the silhouette
    vector = DESKTOP / "appicon.icon" / "Assets" / "wails_icon_vector.svg"
    if vector.exists():
        w, h = 583, 533
        s = 0.86 * h / FIN_H
        tx = (w - FIN_W * s) / 2 - 48 * s
        ty = (h - FIN_H * s) / 2 - 40 * s
        vector.write_text(
            '<?xml version="1.0" encoding="UTF-8" standalone="no"?>\n'
            f'<svg width="100%" height="100%" viewBox="0 0 {w} {h}" version="1.1" '
            'xmlns="http://www.w3.org/2000/svg">\n'
            f'  <g transform="translate({tx:.3f},{ty:.3f}) scale({s:.5f})">\n'
            f'    <path d="{fin_path()}"/>\n  </g>\n</svg>\n',
            encoding="utf-8",
        )
        print("apps/desktop/build/appicon.icon/Assets/wails_icon_vector.svg")


def raster_bytes(svg_text: str, size: int) -> bytes:
    return png_bytes(raster.render_svg(svg_text, size))


def png_bytes(img: Image.Image) -> bytes:
    buf = BytesIO()
    img.save(buf, format="PNG")
    return buf.getvalue()


def rgb(hex_colour: str) -> tuple[int, int, int]:
    return tuple(int(hex_colour[i:i + 2], 16) for i in (0, 2, 4))  # type: ignore[return-value]


def foreground_svg() -> str:
    """Fin alone on a transparent 108-unit canvas (Android adaptive, HarmonyOS layered).

    The launcher shows about the middle 72 units, so the fin gets the same share of that
    as it has of the tile: a masked icon and a legacy tile look the same on the home screen.
    """
    scale = 0.82 * 72 / 108
    dy = -3.0 * 72 / 108
    tx = 128 - 128 * scale
    ty = 128 + dy - 128 * scale
    body = f'<g transform="translate({tx:g},{ty:g}) scale({scale:g})"><path fill="#{PAPER}" d="{fin_path()}"/></g>'
    return svg(256, 256, body, "Tandemesh")


def splash_brand(size: int) -> bytes:
    """Stacked lockup in paper, centred on a transparent square, for launch screens.

    At 80 % of the width the side margins still exceed the guideline's clear space
    (half the symbol height).
    """
    lockup = raster.render_svg(lockup_stacked(PAPER), round(size * 0.8))
    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    canvas.paste(lockup, ((size - lockup.width) // 2, (size - lockup.height) // 2), lockup)
    return png_bytes(canvas)


def write(path: Path, data: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    print(path.relative_to(REPO).as_posix())


def mobile() -> None:
    # iOS masks the icon itself and rejects transparency: full-bleed and opaque.
    assets = MOBILE / "ios" / "TandemeshMobile" / "Images.xcassets"
    icon = raster.render_svg(tile_svg(bleed=True), 1024, bg=rgb(INK)).convert("RGB")
    write(assets / "AppIcon.appiconset" / "AppIcon.png", png_bytes(icon))
    # 173 pt in LaunchScreen.storyboard, shipped as the 3x image.
    write(assets / "LaunchLogo.imageset" / "LaunchLogo.png", splash_brand(520))

    res = MOBILE / "android" / "app" / "src" / "main" / "res"
    for density, size in (("mdpi", 48), ("hdpi", 72), ("xhdpi", 96), ("xxhdpi", 144), ("xxxhdpi", 192)):
        for name in ("ic_launcher.png", "ic_launcher_round.png"):
            write(res / f"mipmap-{density}" / name, raster_bytes(tile_svg(), size))
    # Adaptive icon foreground and Android 12 splash icon: 108 dp at xxxhdpi.
    write(res / "drawable-xxxhdpi" / "splash_icon.png", raster_bytes(foreground_svg(), 432))
    write(res / "drawable-nodpi" / "splash_brand.png", splash_brand(520))

    harmony = MOBILE / "harmony"
    layered = json.dumps(
        {"layered-image": {"background": "$media:background", "foreground": "$media:foreground"}}, indent=2
    ) + "\n"
    background = png_bytes(Image.new("RGB", (1024, 1024), rgb(INK)))
    foreground = raster_bytes(foreground_svg(), 1024)
    for media in (
        harmony / "AppScope" / "resources" / "base" / "media",
        harmony / "entry" / "src" / "main" / "resources" / "base" / "media",
    ):
        write(media / "background.png", background)
        write(media / "foreground.png", foreground)
        write(media / "layered_image.json", layered.encode("utf-8"))
    write(harmony / "entry" / "src" / "main" / "resources" / "base" / "media" / "startIcon.png", splash_brand(288))


def head_links() -> None:
    index = REPO / "web" / "index.html"
    html = index.read_text(encoding="utf-8")
    if 'rel="icon"' in html:
        print("web/index.html already wired")
        return
    block = (
        '    <link rel="icon" href="/favicon.ico" sizes="32x32" />\n'
        '    <link rel="icon" type="image/svg+xml" href="/favicon.svg" />\n'
        '    <link rel="apple-touch-icon" href="/apple-touch-icon.png" />\n'
        '    <link rel="manifest" href="/site.webmanifest" />\n'
        '    <meta name="theme-color" content="#0B0C0E" />\n'
    )
    html = html.replace('    <title>Tandemesh</title>\n', block + '    <title>Tandemesh</title>\n')
    index.write_text(html, encoding="utf-8")
    print("web/index.html head updated")


if __name__ == "__main__":
    targets = set(sys.argv[1:]) or {"web", "desktop", "mobile"}
    if "web" in targets:
        web()
        head_links()
    if "desktop" in targets:
        desktop()
    if "mobile" in targets:
        mobile()
