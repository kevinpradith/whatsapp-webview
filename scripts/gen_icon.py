"""Generate icon.ico, the application icon, in the repository root.

Usage:
    python3 scripts/gen_icon.py

Reads icon.png, pads it to a transparent square if needed, and writes a multi-size icon so
Windows picks a sharp frame for the taskbar, tray, Start menu and Explorer.

Regenerate rsrc.syso afterwards, otherwise the executable keeps the old
icon: the .syso carries a compiled copy of this file.
"""
import os

from PIL import Image

repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
src = Image.open(os.path.join(repo_root, 'icon.png')).convert('RGBA')
side = max(src.size)
square = Image.new('RGBA', (side, side))
square.paste(src, ((side - src.width) // 2, (side - src.height) // 2))
square.save(
    os.path.join(repo_root, 'icon.ico'),
    sizes=[(16, 16), (20, 20), (24, 24), (32, 32), (40, 40), (48, 48), (64, 64), (256, 256)],
)
