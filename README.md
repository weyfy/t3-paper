# T3 Paper

T3 Code on the reMarkable Paper Pro: an AppLoad app that shows the chats of your
[T3 Code](https://github.com/pingdotgg/t3code) server, lets you read them, write to them, answer approvals and
questions, stop a running turn and start a new chat with a chosen model and reasoning level, pin and settle chats.
Black and white, compact like T3's web UI, page buttons and a draggable scroll bar, so the e-ink screen redraws
little. A clock and the frontlight level sit in the top bar (tap: light panel).

An unofficial client, not made by or affiliated with the T3 Code team. T3 Code is alpha and its API can change;
an update of T3 can break the app until the app follows.

- Model choice: the models of T3's ready providers (`server.getConfig`, `backend/models.go`); the
  project's default is preselected. Servers without provider instances (v1) keep the project's model.
- Frontlight: the helper writes `/sys/class/backlight/rm_frontlight/brightness` (`backend/light.go`).
- Clock: the tablet's zone, or `"tz"` (e.g. `"Europe/Berlin"`) in the settings file.
- Unsent text stays per chat across leaving and closing (`ui/Drafts.qml`,
  `/home/root/.config/t3paper/drafts.ini`).
- The open chat follows new messages while you are at its end.
- Looks like T3's web UI (`backend/timeline.go`, `ui/WorkRow.qml`): your messages in a framed bubble on
  the right, T3's answers as plain text, and per turn one row for the work ("Worked for 2m 13s",
  "Working for 12s" while it runs; commands, edits, checkpoints, agents; a tap opens it). The writing box
  holds the model, the Build / Plan switch (Shift+Tab) and the access mode (Supervised, Auto-accept
  edits, Auto, Full access; `ui/ModeMenu.qml`), both sent to T3 (`thread.interaction-mode.set`,
  `thread.runtime-mode.set`), and a round send / stop button. The chat list shows T3's wordmark
  (`ui/T3Logo.qml`, thresholded to pure black and white) and the sidebar's words: Working 4m,
  Approval, Input, Failed.

- Terminal, as in T3's web UI (`backend/terminal.go`, `ui/TerminalPage.qml`; Ctrl+` or the chat's
  Terminal button): the chat's own shell (`terminal.attach`, rendered by vt10x into rows, at most one frame
  every 400 ms). A key bar (Esc, Tab, Ctrl+C, Ctrl+D, arrows, Enter) and a command field for the on-screen
  keyboard; Clear, and Restart (T3 has no restart call: close with history deleted, then attach again).
- Work page (`backend/work.go`, `ui/WorkPage.qml`; the chat's Diff and Files buttons, Ctrl+Shift+D / E / G,
  or a tap on the branch under the title): the chat's diff whole or per turn (from T3's checkpoints, 80
  lines a page), the project's files to browse and read, and git: branch, changes, ahead/behind,
  Pull, Commit and Commit & push, each behind a confirmation sheet.

- Battery and screen (`backend/idle.go`, `backend/chatcache.go`): after 10 minutes
  without a touch (not on the terminal page) the app pauses, fetches nothing and stops the clock; a tap goes on. An
  open chat at rest costs a short chat list (about 12 KB) per 15 s, not the whole chat. Redraw in the top bar (or
  Ctrl+L) clears e-ink ghosting: AppLoad's full refresh when it has one, else a black, then white flash.

Not in it: images, the browser preview. Those stay in T3 on a computer.

## How it works

```
tablet (xochitl + xovi + AppLoad)                          your T3 machine
  ui/*.qml  ──AppLoad socket──  backend/entry (Go, static) ──HTTP, LAN──  T3 Code :3773
  the screen                    all networking and JSON                  /api/orchestration/*
```

- The QML screen never parses T3's data; the Go helper does. T3's chat list is ~3.5 MB
  (350 KB gzipped); the helper turns it into the dozen rows on screen. Peak memory ~20 MB.
- It fetches only what is on screen: the open chat every 3 s while T3 works, every 15 s when
  idle; the chat list every 30–60 s. Unchanged data is not sent, so the screen does not redraw.
- Closing the app stops the helper (`unloading()` calls `terminate()`): nothing runs in the
  background, no battery cost.
- No server of its own: it uses T3's HTTP API. Approvals and questions follow T3's own
  pending-request rules.
- Supports the older orchestration protocol v1 and T3 0.1.2's protocol v2. The first successful
  shell read selects the protocol for the helper's lifetime: it sends the v2 header and reads
  `schemaVersion`; older servers ignore the header and return the v1 shape. Authentication,
  network and malformed-response errors never trigger a downgrade. Reopen the app after a server
  protocol upgrade.
- V2 reads use `x-t3-orchestration-protocol: 2`. Commands use authenticated WebSocket RPC with
  `orchestrationProtocol=2`; v1 keeps HTTP dispatch. Usage uses WebSocket RPC on both versions.
- The message numbers between screen and helper are listed at the top of `backend/main.go`.

## Files

| Path | What |
|---|---|
| `manifest.json`, `icon.png`, `application.qrc` | the AppLoad app; `tools/make-icon.py` draws the icon |
| `ui/` | the screen: `main.qml` (state, AppLoad endpoint, page switch), chat list, chat (`WorkRow`, `ModeMenu`), new chat, cards, `TerminalPage`, `WorkPage`, `T3Logo` |
| `backend/` | the helper: `appload.go` (socket protocol), `t3.go` (T3 API and protocol selection), `protocol_v2.go` (v2 adapter), `rpc.go` (WebSocket RPC), `view.go` (what is shown), `render.go` (Markdown to Qt rich text), `timeline.go` (work rows), `terminal.go`, `work.go` (diff, files, git), `rpcstream.go` (streamed RPC), tests |
| `build.sh` | builds `dist/t3paper` (arm64) or `dist/pc/t3paper` (`./build.sh pc`); Docker only |
| `install.sh` | copies the app to the tablet, `--key` also the settings file; runs the self-check |
| `tools/Dockerfile` | Qt 6.8 (the tablet's version), rcc, and AppLoad's PC emulator for tests |
| `tools/emulate.sh`, `tools/cards.qml` | run the app in the emulator against live T3; sample approval/question cards |

## What you need

- A reMarkable Paper Pro (arm64; tested on OS 3.27.3) with developer mode, SSH, and
  [xovi with AppLoad](https://xovi.bearblog.dev/appload) running.
- A T3 Code server the tablet can reach over the network (default port 3773). The app speaks plain HTTP with a
  bearer token: use it on a network you trust, or over a VPN such as Tailscale.

## Install

1. Download `t3paper-<version>-arm64.zip` from the releases page and unpack it: it holds the folder `t3paper`.
   Or build it yourself (Docker only): `./build.sh` makes `dist/t3paper`.
2. Copy that folder to the tablet (USB cable; the root password shows in Settings under Help, About, Copyrights and licenses once developer mode is on):
   ```
   scp -r t3paper root@10.11.99.1:/home/root/xovi/exthome/appload/
   ```
3. Issue a key on the T3 machine with the `t3` command of your T3 Code install:
   ```
   t3 auth session issue --label "reMarkable (T3 Paper)" --ttl 365d --json
   ```
4. Put the address and the key on the tablet, readable by root only:
   ```
   ssh root@10.11.99.1
   mkdir -p /home/root/.config/t3paper && cd /home/root/.config/t3paper && umask 077
   cat > config.json <<'EOF'
   {"url": "http://<T3 machine's address>:3773", "token": "<the token>"}
   EOF
   /home/root/xovi/exthome/appload/t3paper/backend/entry --check
   ```
   `--check` lists what the app sees; it says so when the address or the key is wrong.
   Optional: `"tz": "Europe/Berlin"` for the clock.
5. On the tablet open AppLoad, tap its reload button once, then **T3 Code**.

To close it, tap **Close** on the chat list, or drag from the top centre of the screen down.
`./install.sh` does steps 2 and 4 from a computer (`--key` copies `~/.config/t3paper/config.json`); see its head
for the route options.

Update: copy the new `t3paper` folder over the old one, then reload AppLoad.
Remove: `rm -rf /home/root/xovi/exthome/appload/t3paper /home/root/.config/t3paper` on the tablet, then
`t3 auth session list` and `t3 auth session revoke <id>` on the T3 machine.

When the key is refused the app says so in the black strip under the title.

## A second app beside the first

`APP_ID` and `APP_NAME` set the manifest, AppLoad endpoint and screen title at build time; the app folder sets
the settings path (`/home/root/.config/<APP_ID>`).

```
APP_ID=t3work APP_NAME="T3 Work" ./build.sh   # dist/t3work
APP_ID=t3work ./install.sh --key              # copies ~/.config/t3work/config.json
```

## Test

```
./build.sh test  # go vet and go test; local fixtures only
./build.sh pc && tools/emulate.sh start && tools/emulate.sh shot chats   # /tmp/t3paper-emu/chats.png
tools/emulate.sh click X Y  # coordinates at half size
tools/emulate.sh type "TEXT"
tools/emulate.sh log
tools/emulate.sh stop
```

To run the emulator against another settings folder:

```
./build.sh pc
T3PAPER_CONFIG_DIR="$HOME/.config/t3work" tools/emulate.sh start
```

`T3PAPER_SHOTS` selects the screenshot directory; `T3PAPER_EMULATOR_NAME` selects a separate
container for concurrent checks (use the same name on every emulator command).
The fixture and HTTP/WebSocket tests cover both protocols, including send, stop, new chat,
approval/question replies, usage, settled lists and visible conversation history. Fixtures
contain invented text only; see `backend/testdata/CONTEXT.md`. `./build.sh test` runs both vet and tests.

The emulator uses the tablet's own fonts when available, copied once to `~/.cache/t3paper-fonts`
(`/usr/share/fonts/ttf/noto` from the tablet), so a missing glyph shows as on the device.
Those fonts have ▲ ▼ ‹ · … but not ✓ ✕ ★; the screen uses only the first set.
If that cache is absent, the emulator reports that it is using the image's Noto fonts;
that checks layout and interactions but does not verify exact tablet font rendering.
`T3PAPER_FONTS` can point to an existing font cache. No tablet connection is needed for emulation.

## Licences

T3 Paper: MIT. Go modules `github.com/yuin/goldmark`: MIT; `github.com/coder/websocket`: ISC. AppLoad (`asivery/rm-appload`) is
GPL-3.0 and is only built inside the test image, never shipped; the app talks to it over its
socket protocol.

## One app, several servers

One app can switch between several T3 servers. Each server keeps its own settings file with its own key:

```
/home/root/xovi/exthome/appload/t3paper/backend/entry --add-server Work /home/root/.config/t3work/config.json
```

The first server is called Home unless `--self-name NAME` names it.
`--add-server` replaces entries by name and preserves other settings fields. `--check` reports every configured server.
Old `{url, token, tz}` settings still work, with no switch.

Tap a server in the top bar, or press Ctrl+Shift+S to cycle servers.
The inactive server shows its count of chats needing approval or input.
Inactive counts refresh at most every 10 minutes while the app is open and not paused (the short chat list).
Switching returns to the chat list and stops the previous chat, terminal and work streams.
The selected name persists in `server-state.json` beside the app's settings.
That directory must be writable. A failed state write shows a notice; switching still works.

### Bundled design assets

The palette and typography live in `ui/Theme.qml`. UI fonts are static TTF, regular and bold only.
All three families use SIL Open Font License 1.1; licence texts ship in `ui/fonts/`.

- Inter 4.1: https://github.com/rsms/inter/releases/download/v4.1/Inter-4.1.zip (`extras/ttf`).
- JetBrains Mono 2.304: https://github.com/JetBrains/JetBrainsMono/releases/download/v2.304/JetBrainsMono-2.304.zip (`fonts/ttf`).
- Source Serif 4, 4.005R: https://github.com/adobe-fonts/source-serif/releases/download/4.005R/source-serif-4.005_Desktop.zip (`TTF`).
- Claude and OpenAI marks: Simple Icons 16.37.0, CC0, supplied SVG paths.
  `ModelMark.qml` thresholds their coverage to exact clay or black pixels.

Terminal frames send `rows` as runs containing `{t, fg, b, inv}` and `textRows` for the cursor.
ANSI red, green, yellow and blue map to the theme; other colours map to ink.
Colour runs use bold type for e-ink readability. Unknown providers use a square.
Hold a chat row for pin and settle actions. Ctrl+L is the Redraw button.
