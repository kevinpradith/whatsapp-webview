"""Generate icon.ico, the application icon, in the repository root.

Usage:
    python3 scripts/gen_icon.py

Reads icon.png (the 1024x1024 source) and writes a multi-size icon so
Windows picks a sharp frame for the taskbar, tray, Start menu and Explorer.

Regenerate rsrc.syso afterwards, otherwise the executable keeps the old
icon: the .syso carries a compiled copy of this file.
"""
import os

from PIL import Image

repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
Image.open(os.path.join(repo_root, 'icon.png')).save(
    os.path.join(repo_root, 'icon.ico'),
    sizes=[(16, 16), (20, 20), (24, 24), (32, 32), (40, 40), (48, 48), (64, 64), (256, 256)],
)
