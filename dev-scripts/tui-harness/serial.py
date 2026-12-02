"""Attach to a libvirt VM's serial console, run steps, and render what arrives.

Usage: python3 -I serial.py DOMAIN SSH_TARGET COLS ROWS STEP...
SSH_TARGET is split like a shell would, so it can carry ssh options,
e.g. '-F state/ssh_config iso-node1'.
Steps:
  ssh:CMD     run CMD on SSH_TARGET (e.g. start a program on /dev/ttyS0)
  keys:BYTES  send BYTES (Python escapes, e.g. keys:\\x1b[B) to the serial port
  wait:SEC    read output for SEC seconds
  snap:NAME   print the rendered screen and the bytes received since the last snap

The emulator (pyte) never answers terminal queries, like many serial
terminal programs. Requires pyte on the host: pip install --user pyte.
"""
import os, pty, select, shlex, subprocess, sys, time

import pyte

# pyte maps HPA to "'" instead of "`"; Bubble Tea uses HPA for column moves.
pyte.Stream.csi["`"] = "cursor_to_column"

domain, target, cols, rows = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
screen = pyte.Screen(cols, rows)
stream = pyte.ByteStream(screen)

pid, fd = pty.fork()
if pid == 0:
    os.execvp("virsh", ["virsh", "-c", "qemu:///system", "console", domain, "--force"])

received = 0


def pump(seconds):
    global received
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        r, _, _ = select.select([fd], [], [], 0.02)
        if r:
            try:
                data = os.read(fd, 65536)
            except OSError:
                return
            received += len(data)
            stream.feed(data)


pump(1.0)
received = 0
for step in sys.argv[5:]:
    kind, _, arg = step.partition(":")
    if kind == "ssh":
        subprocess.run(["ssh", "-o", "BatchMode=yes", "-o", "LogLevel=ERROR", *shlex.split(target), arg], check=False)
    elif kind == "keys":
        os.write(fd, arg.encode().decode("unicode_escape").encode("latin-1"))
        pump(0.3)
    elif kind == "wait":
        pump(float(arg))
    elif kind == "snap":
        pump(0.3)
        secs = received * 10 / 115200
        print(f"==== {arg}: {received} bytes since last snap (~{secs:.2f} s at 115200 baud)")
        print("\n".join(line.rstrip() for line in screen.display).rstrip())
        received = 0
os.write(fd, b"\x1d")  # Ctrl+] detaches virsh console
pump(0.5)
