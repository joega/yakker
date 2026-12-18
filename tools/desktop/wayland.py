"""Gio v0.10.3 misses EGL refresh on client-requested Wayland resizes."""
from pathlib import Path
import sys

source = Path(sys.argv[1]) / "app/os_wayland.go"
code = source.read_text()
for token, addition in [
    ("configured        bool", "configured        bool\n\tresizePending bool"),
    ("w.config.Size = cnf.Size", "w.resizePending = true\n\t\t\tw.config.Size = cnf.Size"),
    # Clear before dispatch, since the application can resize again in-frame.
    ("w.ProcessEvent(frameEvent{", """sync = sync || w.resizePending
    w.resizePending = false
    w.ProcessEvent(frameEvent{"""),
]:
    if code.count(token) != 1:
        raise RuntimeError("Review Gio Wayland workaround after toolkit upgrade")
    code = code.replace(token, addition)
Path("gio/app/os_wayland.go").write_text(code)
