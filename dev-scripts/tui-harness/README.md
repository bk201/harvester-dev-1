# TUI harness

Tools for checking a text UI (such as the Harvester installer) on the terminals it really runs on: the Linux console (`TERM=linux`) and serial consoles.

| Tool | What it does |
|---|---|
| `pty.py` | Runs a binary under a local pty, sends keys, renders screens with `pyte`, and reports first-output time, RSS and the escape sequences used. No VM needed. |
| `serial.py` | Attaches to a libvirt VM's serial console with `virsh console --force`, runs commands over SSH (for example to start a program on `/dev/ttyS0`), sends keys and renders screens. Reports the bytes per step and the time they take at 115200 baud. |
| `ga_exec.py` | Runs a shell command as root in a libvirt VM through the QEMU guest agent (`guest-exec`) and prints its output, for example `python3 -I ga_exec.py hvst-iso-node1 'journalctl -b'`. Works without SSH or networking; needs the agent running in the VM. No extra Python packages. |
| `vmkeys.py` | Types text and presses keys on a libvirt VM's graphical console with `virsh send-key`, and saves screenshots with `virsh screenshot`, for driving a program on the Linux console (VGA). Actions: `type:TEXT`, `key:NAME` (for example `key:ENTER`, `key:F12`), `sleep:SEC`, `shot:FILE`. No extra Python packages. |
| `bt-demo/` | A Bubble Tea v2 demo shaped like the installer (terminal check page, wizard pages, simulated install, dashboard). `./build.sh` builds static `amd64` and `arm64` binaries in a Go container. |

`pty.py` and `serial.py` need `pyte`: `python3 -m venv venv && venv/bin/pip install pyte`, then run them with `venv/bin/python -I`.

Step syntax for both scripts: `keys:BYTES` (Python escapes), `wait:SEC`, `snap:NAME`, and for `serial.py` also `ssh:CMD`.

## Examples

```bash
# Local pty, terminal that answers nothing, 80x25
venv/bin/python -I pty.py bt-demo/dist/bt-demo-amd64 80 25 wait:1 snap:start 'keys:\r' snap:mode 'keys:\x03'

# Serial console of the ISO VM (start the program on ttyS0 over SSH first)
RUN='sudo systemd-run --quiet --unit=bt-serial --collect -p TTYPath=/dev/ttyS0 -p StandardInput=tty-force -p StandardOutput=tty --setenv=TERM=linux /home/rancher/bt-demo-amd64'
venv/bin/python -I serial.py hvst-iso-node1 rancher@<ip> 80 24 "ssh:$RUN" wait:2 snap:start 'keys:\x1b[B' snap:down 'keys:\x03'
```

`serial.py --force` takes the serial console from any other `virsh console` session.

## Real Linux console (VGA)

pyte is not the Linux console. To check colours and glyphs, run the program on a spare VT of the VM and capture it from the host:

```bash
ssh rancher@<ip> 'sudo fgconsole; sudo openvt -c 3 -f -s -- env TERM=linux /home/rancher/prog'
python3 -I vmkeys.py hvst-iso-node1 key:ENTER shot:shot.png
magick shot.png -crop 680x330+300+220 crop.png
ssh rancher@<ip> 'sudo chvt 2; sudo deallocvt 3'   # back to the VT fgconsole printed
```
