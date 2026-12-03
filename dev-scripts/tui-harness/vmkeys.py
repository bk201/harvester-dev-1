"""Send keys to a libvirt VM and take screenshots.

Usage: python3 -I vmkeys.py DOMAIN ACTION...
Actions:
  type:TEXT    type text (letters, digits and common punctuation)
  key:NAME     press a key, e.g. key:ENTER, key:DOWN, key:F12, key:SPACE
  sleep:SEC    wait
  shot:FILE    save a screenshot (PNG)
"""
import subprocess
import sys
import time

if len(sys.argv) < 3:
    sys.exit(__doc__)
domain = sys.argv[1]
SHIFTED = {":": "SEMICOLON", "_": "MINUS", "@": "2", "?": "SLASH", "~": "GRAVE", "+": "EQUAL"}
PLAIN = {".": "DOT", "/": "SLASH", "-": "MINUS", ",": "COMMA", ";": "SEMICOLON", "=": "EQUAL", " ": "SPACE"}


def send(*keys):
    subprocess.run(["virsh", "-c", "qemu:///system", "send-key", domain, *keys], check=True, capture_output=True)
    time.sleep(0.12)


for action in sys.argv[2:]:
    kind, _, arg = action.partition(":")
    if kind == "type":
        for ch in arg:
            if ch.isascii() and ch.isalpha():
                keys = ["KEY_" + ch.upper()] if ch.islower() else ["KEY_LEFTSHIFT", "KEY_" + ch]
            elif ch.isascii() and ch.isdigit():
                keys = ["KEY_" + ch]
            elif ch in SHIFTED:
                keys = ["KEY_LEFTSHIFT", "KEY_" + SHIFTED[ch]]
            elif ch in PLAIN:
                keys = ["KEY_" + PLAIN[ch]]
            else:
                sys.exit(f"vmkeys.py: can't type {ch!r}")
            send(*keys)
    elif kind == "key":
        send("KEY_" + arg)
    elif kind == "sleep":
        time.sleep(float(arg))
    elif kind == "shot":
        time.sleep(0.8)
        subprocess.run(["virsh", "-c", "qemu:///system", "screenshot", domain, arg], check=True, capture_output=True)
    else:
        sys.exit(f"vmkeys.py: unknown action {action!r}")
