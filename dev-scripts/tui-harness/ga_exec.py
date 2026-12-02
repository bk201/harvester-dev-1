"""Run a shell command in a libvirt VM through the QEMU guest agent.

Usage: python3 -I ga_exec.py DOMAIN 'shell command'
Prints stdout and stderr, exits with the command's exit code.
"""
import base64, json, subprocess, sys, time

domain, command = sys.argv[1], sys.argv[2]


def agent(payload):
    out = subprocess.run(
        ["virsh", "-c", "qemu:///system", "qemu-agent-command", domain, json.dumps(payload)],
        check=True, capture_output=True, text=True,
    ).stdout
    return json.loads(out)["return"]


pid = agent({"execute": "guest-exec", "arguments": {
    "path": "/bin/sh", "arg": ["-c", command], "capture-output": True}})["pid"]
deadline = time.monotonic() + 60
while True:
    status = agent({"execute": "guest-exec-status", "arguments": {"pid": pid}})
    if status.get("exited") or time.monotonic() > deadline:
        break
    time.sleep(0.2)
for key, stream in (("out-data", sys.stdout), ("err-data", sys.stderr)):
    if key in status:
        stream.write(base64.b64decode(status[key]).decode(errors="replace"))
sys.exit(status.get("exitcode", 124 if not status.get("exited") else 0))
