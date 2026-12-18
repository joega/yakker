"""Guarded fixes to the staged Gio v0.10.3 Wayland driver only."""
from pathlib import Path
import subprocess
import sys

source = Path(sys.argv[1]) / "app"
target = Path("gio/app")


def patch(code, token, replacement):
    if code.count(token) != 1:
        raise RuntimeError(f"Review Gio Wayland workaround after toolkit upgrade: {token}")
    return code.replace(token, replacement)


# Gio ships xdg-shell v3 bindings and binds v1. Generate v6-capable
# bindings on the build host, negotiating down on older compositors.
xml = Path("/usr/share/wayland-protocols/stable/xdg-shell/xdg-shell.xml")
if 'name="suspended"' not in xml.read_text():
    raise RuntimeError("Install wayland-protocols with xdg-shell v6 or newer")
for mode, suffix in [("client-header", "h"), ("private-code", "c")]:
    with xml.open("rb") as protocol:
        generated = subprocess.check_output(["wayland-scanner", mode], stdin=protocol)
    if suffix == "c":
        generated = (source / "wayland_xdg_shell.c").read_bytes().split(b"\n", 1)[0] + b"\n\n" + generated
    (target / ("wayland_xdg_shell." + suffix)).write_bytes(generated)

# v4 and v5 added optional hints. Wayland requires callbacks even when
# we don't use the suggested bounds or the window manager capabilities.
native = patch((source / "os_wayland.c").read_text(),
               "const struct xdg_toplevel_listener gio_xdg_toplevel_listener = {",
               """static void gio_bounds(void *data, struct xdg_toplevel *top, int32_t width, int32_t height) {}
static void gio_capabilities(void *data, struct xdg_toplevel *top, struct wl_array *caps) {}

const struct xdg_toplevel_listener gio_xdg_toplevel_listener = {
    .configure_bounds = gio_bounds,
    .wm_capabilities = gio_capabilities,""")
(target / "os_wayland.c").write_text(native)

code = (source / "os_wayland.go").read_text()
for token, addition in [
    ("configured        bool", "configured        bool\n\tresizePending, suspended bool"),
    ("&C.xdg_wm_base_interface, 1)", "&C.xdg_wm_base_interface, min(version, 6))"),
    # Do not submit EGL buffers for suspended workspaces. The next
    # xdg_surface.configure acknowledges the serial and redraws on resume.
    ("if width != 0 && height != 0 {", """w.suspended = false
    for _, state := range unsafe.Slice((*C.uint32_t)(states.data), int(states.size)/4) {
        if state == C.XDG_TOPLEVEL_STATE_SUSPENDED {
            w.suspended = true
            break
        }
    }
    if width != 0 && height != 0 {"""),
    ("if !w.configured {", "if !w.configured || w.suspended {"),
    ("w.config.Size = cnf.Size", "w.resizePending = true\n\t\t\tw.config.Size = cnf.Size"),
    # Clear before dispatch, since the application can resize again in-frame.
    ("w.ProcessEvent(frameEvent{", """sync = sync || w.resizePending
    w.resizePending = false
    w.ProcessEvent(frameEvent{"""),
]:
    code = patch(code, token, addition)
(target / "os_wayland.go").write_text(code)
