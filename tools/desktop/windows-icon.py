"""Create a multi-resolution Windows icon from the desktop SVG."""
from pathlib import Path
import struct
import subprocess
import sys

sizes = (16, 24, 32, 48, 64, 128, 256)
images = [subprocess.check_output(["rsvg-convert", "-w", str(n), "-h", str(n), sys.argv[1]])
          for n in sizes]
offset = 6 + 16 * len(images)
with Path(sys.argv[2]).open("wb") as icon:
    icon.write(struct.pack("<HHH", 0, 1, len(images)))
    for n, data in zip(sizes, images):
        # In the ICO header zero denotes a 256-pixel dimension.
        icon.write(struct.pack("<BBBBHHII", n % 256, n % 256, 0, 0, 1, 32, len(data), offset))
        offset += len(data)
    for data in images:
        icon.write(data)
