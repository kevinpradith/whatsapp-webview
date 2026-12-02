"""Generate icon.ico, the application icon, and icon-unread.ico, the tray icon
shown while chats are unread, in the repository root.

Usage:
    python3 scripts/gen_icon.py

Reads icon.png, pads it to a transparent square if needed, and writes a multi-size icon so
Windows picks a sharp frame for the taskbar, tray, Start menu and Explorer. The unread variant
is the same artwork with a red dot cut into its top right corner.

Regenerate rsrc.syso afterwards, otherwise the executable keeps the old
icon: the .syso carries a compiled copy of this file.
"""
import os

from PIL import Image, ImageDraw

repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
src = Image.open(os.path.join(repo_root, 'icon.png')).convert('RGBA')
side = max(src.size)
square = Image.new('RGBA', (side, side))
square.paste(src, ((side - src.width) // 2, (side - src.height) // 2))
sizes = [(16, 16), (20, 20), (24, 24), (32, 32), (40, 40), (48, 48), (64, 64), (256, 256)]
square.save(os.path.join(repo_root, 'icon.ico'), sizes=sizes)

# The dot is large on purpose: at 16 px it is what is left to see. A transparent
# ring around it keeps it apart from the green artwork underneath.
unread = square.copy()
dot = side * 0.46
ring = side * 0.06
box = (side - dot - ring, 0, side, dot + ring)
mask = Image.new('L', unread.size, 0)
ImageDraw.Draw(mask).ellipse(box, fill=255)
unread.paste((0, 0, 0, 0), mask=mask)
ImageDraw.Draw(unread).ellipse((side - dot, ring, side - ring, dot), fill=(229, 57, 53, 255))
unread.save(os.path.join(repo_root, 'icon-unread.ico'), sizes=sizes)
