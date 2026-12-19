"""Sample the packaged player's owner and its one presentation child."""
import ctypes as c
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
import time
from typing import NamedTuple


class Counters(NamedTuple):
    rss: int
    cpu: float
    private: int
    cycles: int = 0
    kernel: float = 0


if sys.platform == "win32":
    kernel = c.WinDLL("kernel32", use_last_error=True)
    kernel.CreateToolhelp32Snapshot.restype = kernel.OpenProcess.restype = c.c_void_p

    class Process(c.Structure):
        _fields_ = [("size", c.c_uint32), ("usage", c.c_uint32), ("pid", c.c_uint32),
                    ("heap", c.c_size_t), ("module", c.c_uint32), ("threads", c.c_uint32),
                    ("parent", c.c_uint32), ("priority", c.c_int32), ("flags", c.c_uint32),
                    ("name", c.c_wchar * 260)]

    class Memory(c.Structure):
        # PROCESS_MEMORY_COUNTERS_EX
        _fields_ = [("size", c.c_uint32), ("faults", c.c_uint32),
                    ("peak", c.c_size_t), ("working_set", c.c_size_t),
                    ("quotas", c.c_size_t * 4), ("pagefiles", c.c_size_t * 2),
                    ("private", c.c_size_t)]

    def find_gui(process):
        handle = c.c_void_p(kernel.CreateToolhelp32Snapshot(2, 0))  # TH32CS_SNAPPROCESS
        if handle.value == c.c_void_p(-1).value:
            raise c.WinError(c.get_last_error())
        try:
            entry = Process(c.sizeof(Process))
            found = []
            ok = kernel.Process32FirstW(handle, c.byref(entry))
            while ok:
                if (entry.parent == process.pid and
                        entry.name.casefold() == Path(process.args[0]).name.casefold()):
                    found.append(entry.pid)
                ok = kernel.Process32NextW(handle, c.byref(entry))
            if c.get_last_error() != 18:  # ERROR_NO_MORE_FILES
                raise c.WinError(c.get_last_error())
            gui, = found
            return gui
        finally:
            kernel.CloseHandle(handle)

    def counters(pid):
        handle = c.c_void_p(kernel.OpenProcess(0x410, False, pid))  # QUERY_INFORMATION | VM_READ
        if not handle:
            raise c.WinError(c.get_last_error())
        try:
            mem = Memory(c.sizeof(Memory))
            times = [c.c_uint64() for _ in range(4)]
            if not kernel.K32GetProcessMemoryInfo(handle, c.byref(mem), mem.size):
                raise c.WinError(c.get_last_error())
            if not kernel.GetProcessTimes(handle, *(c.byref(t) for t in times)):
                raise c.WinError(c.get_last_error())
            # Process times on Windows are quantized. Compare cycle rates
            # on the same VM as a second signal, never as elapsed seconds.
            cycles = c.c_uint64()
            if not kernel.QueryProcessCycleTime(handle, c.byref(cycles)):
                raise c.WinError(c.get_last_error())
            return Counters(mem.working_set, (times[2].value + times[3].value) / 1e7,
                            mem.private, cycles.value, times[2].value / 1e7)
        finally:
            kernel.CloseHandle(handle)

else:
    def ps(*args):
        return subprocess.check_output(["ps", *args], text=True, timeout=4,
                                       env={**os.environ, "LC_ALL": "C"})

    def find_gui(process):
        rows = ps("-ax", "-o", "pid=", "-o", "ppid=")
        gui, = [int(pid) for pid, ppid in map(str.split, rows.splitlines()) if int(ppid) == process.pid]
        cmd = ps("-ww", "-p", str(gui), "-o", "command=").strip()
        exe, sep, data = cmd.partition(" -gui-child -data ")
        if not sep or not os.path.samefile(exe, process.args[0]) or not os.path.samefile(
                data, process.args[process.args.index("-data") + 1]):
            raise RuntimeError(f"unexpected GUI command for pid {gui}")
        return gui

    if sys.platform == "darwin":
        rusage = c.CDLL("/usr/lib/libproc.dylib", use_errno=True).proc_pid_rusage

        class Usage(c.Structure):
            # Darwin rusage_info_v0. User and system time use mach absolute
            # units, so use BSD ps for elapsed CPU seconds on both Mac architectures.
            _fields_ = [("uuid", c.c_uint8 * 16), ("times", c.c_uint64 * 2),
                        ("wakeups", c.c_uint64 * 2), ("pageins", c.c_uint64),
                        ("wired", c.c_uint64), ("resident", c.c_uint64),
                        ("footprint", c.c_uint64), ("lifetime", c.c_uint64 * 2)]

    def counters(pid):
        rss, elapsed = ps("-p", str(pid), "-o", "rss=", "-o", "time=").split()
        seconds = 0
        for part in elapsed.split(":"):
            seconds = seconds * 60 + float(part)
        private = 0
        if sys.platform == "darwin":
            usage = Usage()
            if rusage(pid, 0, c.byref(usage)) != 0:
                raise OSError(c.get_errno(), "proc_pid_rusage")
            private = usage.footprint
        return Counters(int(rss) * 1024, seconds, private)


def sample(owner, gui):
    return time.monotonic(), counters(owner), counters(gui)


def summarize(rows):
    if len(rows) < 3 or rows[-1][0] - rows[0][0] < 2:
        raise RuntimeError(f"too few settled window samples ({len(rows)})")
    duration = rows[-1][0] - rows[0][0]
    result = {"samples": len(rows), "seconds": round(duration, 3)}
    for name, indices in (("owner", [1]), ("gui", [2]), ("total", [1, 2])):
        rss = median(sum(row[i].rss for i in indices) for row in rows)
        cpu = sum(rows[-1][i].cpu - rows[0][i].cpu for i in indices)
        result[name] = {"rss_mib": round(rss / 2**20, 2),
                        "cpu_pct_one_core": round(100 * cpu / duration, 2)}
        if rows[0][1].cycles:
            cycles = sum(rows[-1][i].cycles - rows[0][i].cycles for i in indices)
            kernel_cpu = sum(rows[-1][i].kernel - rows[0][i].kernel for i in indices)
            result[name].update(mcycles_per_second=round(cycles / duration / 1e6, 3),
                                kernel_pct=round(100 * kernel_cpu / duration, 3),
                                user_pct=round(100 * (cpu - kernel_cpu) / duration, 3))
        if sys.platform in ("win32", "darwin"):
            key = "private_mib" if sys.platform == "win32" else "phys_footprint_mib"
            private = median(sum(row[i].private for i in indices) for row in rows)
            result[name][key] = round(private / 2**20, 2)
    return result
