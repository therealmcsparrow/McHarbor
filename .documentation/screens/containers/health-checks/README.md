# Health checks

A health check is a command Docker runs inside a container at an interval. Exit code 0 means healthy; after enough
failures in a row Docker marks the container unhealthy. Without one, Docker only knows whether the main process is
running, not whether the app answers.

## Adding one

1. Open the container, unlock editing and go to the **Environment** tab.
2. Under **Health Check**, turn on **Enable Health Check** and enter the **Command**.
3. Click **Test**. It runs the command once inside the running container and reports Healthy or Unhealthy.
4. Save only when it says Healthy. Saving **recreates the container**, so the app restarts.

Both steps need `containers.manage`. Do one container at a time, so a bad command is easy to trace.

| Field | Suggested | Notes |
|---|---|---|
| **Interval (seconds)** | 60 | How often the command runs |
| **Timeout (seconds)** | 10 | A run longer than this counts as a failure |
| **Retries** | 3 | Failures in a row before the container is unhealthy |
| **Start Period (seconds)** | 120 | Failures this soon after a start do not count. Use 300 for an app that downloads data first |

### Containers in a stack

The stack's Compose file is the source of truth: a check added in the editor **disappears on the next deploy**. To keep
it, add a `healthcheck:` to the service in the stack file as well. Before deploying, check that the file still matches
the running container; a container that was edited or moved since can lose its address or mounts.

```yaml
healthcheck:
  test: ["CMD-SHELL", "nc -z 127.0.0.1 1883"]
  interval: 60s
  timeout: 10s
  retries: 3
  start_period: 120s
```

## Commands that work

The command runs inside the container, so it can only use tools the image has. Each of these passed against the app's
official or usual image, on its default port unless noted.

| App | Command |
|---|---|
| ESPHome, Frigate, Technitium DNS | Nothing to add when the container already shows healthy |
| Eclipse Mosquitto | `nc -z 127.0.0.1 1883` |
| Zigbee2MQTT | `wget -q -O /dev/null http://127.0.0.1:8080/` |
| Z-Wave JS UI | `wget -q -O /dev/null http://127.0.0.1:8091/health/zwave` |
| Home Assistant | `curl -fsS -o /dev/null http://127.0.0.1:8123/manifest.json` |
| Matter Server | `python3 -c "import socket;socket.create_connection(('127.0.0.1',5580),5)"` |
| Piper (LinuxServer) | `python3 -c "import socket;socket.create_connection(('127.0.0.1',10200),5)"` |
| Faster Whisper (LinuxServer) | `python3 -c "import socket;socket.create_connection(('127.0.0.1',10300),5)"` |
| openWakeWord | `bash -c '</dev/tcp/127.0.0.1/10400'` |
| Music Assistant (web server on port 80; the default is 8095) | `python3 -c "import socket;socket.create_connection((socket.gethostname(),80),5)"` |
| Eufy Security WS | `node -e "require('net').connect(3000,'127.0.0.1').on('connect',()=>process.exit(0)).on('error',()=>process.exit(1))"` |

### For any other app

| The image has | Command, with your port |
|---|---|
| `curl` | `curl -fsS -o /dev/null http://127.0.0.1:8080/` |
| `wget` | `wget -q -O /dev/null http://127.0.0.1:8080/` |
| `nc` | `nc -z 127.0.0.1 8080` |
| Python | `python3 -c "import socket;socket.create_connection(('127.0.0.1',8080),5)"` |
| Bash | `bash -c '</dev/tcp/127.0.0.1/8080'` |

An HTTP check proves more than a port check: an app can hold its port open and still be broken. Use the port **inside**
the container, not the published one.

### Finding the port

If the image has Python, run this in the container's **Terminal** tab to list the TCP ports it listens on:

```bash
python3 -c "print(sorted({int(l.split()[1].split(':')[1],16) for f in ('/proc/net/tcp','/proc/net/tcp6') for l in open(f) if l.split()[3]=='0A'}))"
```

## Troubleshooting

| Symptom | Usual cause | Fix |
|---|---|---|
| Test says `not found` (exit code 127) | The image does not have that tool | Use another command from the table above |
| Connection refused | Wrong port, or the app does not listen on `127.0.0.1` | [List the ports](#finding-the-port) the app listens on. If it listens only on the container's address, use the container's hostname instead of `127.0.0.1` |
| Healthy in Test, unhealthy after a restart | The app needs longer to start | Raise **Start Period** |
| The container keeps restarting | [Auto-heal](../actions.md) restarts an unhealthy container | Turn auto-heal off until the check passes |
| The check is gone after a deploy | The stack file does not have it | Add it there; see [Containers in a stack](#containers-in-a-stack) |

## Related

- [Actions](../actions.md): **Test healthcheck** and **Auto-heal**
- [Fields](../fields.md#detail-tab-fields): the rest of the Environment tab
