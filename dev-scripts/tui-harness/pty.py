"""Run a TUI binary under a local pty, drive it, render screens, report escape sequences.

Usage: python3 -I pty.py [--linux-vt] BINARY COLS ROWS STEP...
Steps (same syntax as serial.py):
  keys:BYTES  send BYTES (Python escapes, e.g. keys:\\x1b[B, keys:\\x1b[24~ for F12)
  wait:SEC    read output for SEC seconds
  snap:NAME   print the rendered screen and the bytes received since the last snap

The program runs with TERM=linux. By default the terminal answers no queries, like
many serial terminal programs; --linux-vt answers DA1 and cursor position reports
like the Linux console. At the end it prints a summary: time to first output, RSS,
whether the program exited, colour SGR counts and the CSI sequences used.

pyte is not the Linux console: it shows bright backgrounds, underline, italic and
every glyph. Check colours and glyphs on a real console (see README.md).
Requires pyte: python3 -m venv venv && venv/bin/pip install pyte
"""
import collections, fcntl, os, pty, re, select, struct, sys, termios, time

import pyte

# pyte maps HPA to "'" instead of "`"; Bubble Tea uses HPA for column moves.
pyte.Stream.csi["`"] = "cursor_to_column"

args = sys.argv[1:]
linux_vt = args[0] == "--linux-vt"
if linux_vt:
    args = args[1:]
binary, cols, rows, steps = args[0], int(args[1]), int(args[2]), args[3:]

screen = pyte.Screen(cols, rows)
stream = pyte.ByteStream(screen)
t0 = time.monotonic()
pid, fd = pty.fork()
if pid == 0:
    os.execve(binary, [binary], {"PATH": "/usr/bin:/bin", "TERM": "linux", "HOME": "/tmp"})
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))

out = bytearray()
received = 0
first_output = None


def pump(seconds):
    global received, first_output
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        r, _, _ = select.select([fd], [], [], 0.02)
        if not r:
            continue
        try:
            data = os.read(fd, 65536)
        except OSError:
            return
        if first_output is None:
            first_output = time.monotonic() - t0
        out.extend(data)
        received += len(data)
        stream.feed(data)
        if linux_vt:
            if b"\x1b[c" in data or b"\x1b[0c" in data:
                os.write(fd, b"\x1b[?6c")
            if b"\x1b[6n" in data:
                os.write(fd, b"\x1b[1;1R")


def rss_mb():
    try:
        for line in open(f"/proc/{pid}/status"):
            if line.startswith("VmRSS"):
                return round(int(line.split()[1]) / 1024, 1)
    except OSError:
        return None


pump(1.0)
rss = rss_mb()
for step in steps:
    kind, _, arg = step.partition(":")
    if kind == "keys":
        os.write(fd, arg.encode().decode("unicode_escape").encode("latin-1"))
        pump(0.3)
    elif kind == "wait":
        pump(float(arg))
    elif kind == "snap":
        pump(0.3)
        print(f"==== {arg}: {received} bytes since last snap")
        print("\n".join(line.rstrip() for line in screen.display).rstrip())
        received = 0

exited = os.waitpid(pid, os.WNOHANG)[0] != 0
if not exited:
    os.kill(pid, 9)
    os.waitpid(pid, 0)

text = out.decode("utf-8", "replace")
csi = collections.Counter()
for m in re.finditer(r"\x1b\[([\x30-\x3f]*)([\x20-\x2f]*)([\x40-\x7e])", text):
    p, i, f = m.groups()
    csi[(p[:1] if p[:1] in "?<>=" else "") + i + f] += 1
sgr = re.findall(r"\x1b\[([0-9;:]*)m", text)
print("==== summary")
print("first output s:", None if first_output is None else round(first_output, 3))
print("rss MB after 1 s:", rss)
print("exited by itself:", exited)
print("SGR total / 24-bit / 256:", len(sgr), sum("38;2;" in s or "48;2;" in s for s in sgr),
      sum("38;5;" in s or "48;5;" in s for s in sgr))
print("CSI sequences:", dict(csi.most_common()))
print("non-ASCII glyphs:", "".join(sorted({c for c in text if ord(c) > 127})))
