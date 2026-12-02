# T3 Paper: how it is made

For people who change the app. To install and use it, read the [README](../README.md).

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

## Where each part is

- Model choice: the models of T3's ready providers (`server.getConfig`, `backend/models.go`); the
  project's default is preselected. Servers without provider instances (v1) keep the project's model.
- Frontlight: the helper writes `/sys/class/backlight/rm_frontlight/brightness` (`backend/light.go`).
- Clock: the tablet's zone, or `"tz"` (e.g. `"Europe/Berlin"`) in the settings file.
- Unsent text stays per chat across leaving and closing (`ui/Drafts.qml`,
  `/home/root/.config/t3paper/drafts.ini`).
- The chat page follows T3's web UI (`backend/timeline.go`, `ui/WorkRow.qml`): your messages in a framed
  bubble on the right, T3's answers as plain text, and per turn one row for the work ("Worked for 2m 13s",
  "Working for 12s" while it runs; commands, edits, checkpoints, agents; a tap opens it). The writing box
  holds the model, the Build / Plan switch (Shift+Tab) and the access mode (Supervised, Auto-accept
  edits, Auto, Full access; `ui/ModeMenu.qml`), both sent to T3 (`thread.interaction-mode.set`,
  `thread.runtime-mode.set`), and a round send / stop button. The chat list shows T3's wordmark
  (`ui/T3Logo.qml`, thresholded to pure black and white) and the sidebar's words: Working 4m,
  Approval, Input, Failed.
- Terminal (`backend/terminal.go`, `ui/TerminalPage.qml`; Ctrl+` or the chat's Terminal button): the
  chat's own shell (`terminal.attach`, rendered by vt10x into rows, at most one frame every 400 ms). A key
  bar (Esc, Tab, Ctrl+C, Ctrl+D, arrows, Enter) and a command field for the on-screen keyboard; Clear, and
  Restart (T3 has no restart call: close with history deleted, then attach again). Terminal frames send
  `rows` as runs containing `{t, fg, b, inv}` and `textRows` for the cursor. ANSI red, green, yellow and
  blue map to the theme; other colours map to ink. Colour runs use bold type for e-ink readability.
- Work page (`backend/work.go`, `ui/WorkPage.qml`; the chat's Diff and Files buttons, Ctrl+Shift+D / E / G,
  or a tap on the branch under the title): the chat's diff whole or per turn (from T3's checkpoints, 80
  lines a page), the project's files to browse and read, and git: branch, changes, ahead/behind,
  Pull, Commit and Commit & push, each behind a confirmation sheet.
- Battery and screen (`backend/idle.go`, `backend/chatcache.go`): after 10 minutes without a touch (not on
  the terminal page) the app pauses, fetches nothing and stops the clock; a tap goes on. An open chat at
  rest costs a short chat list (about 12 KB) per 15 s, not the whole chat. Redraw in the top bar (or
  Ctrl+L) clears e-ink ghosting: AppLoad's full refresh when it has one, else a black, then white flash.
- Several servers: `--add-server` replaces entries by name and preserves other settings fields; `--check`
  reports every configured server. Old `{url, token, tz}` settings still work, with no switch. Inactive
  counts refresh at most every 10 minutes while the app is open and not paused (the short chat list).
  Switching returns to the chat list and stops the previous chat, terminal and work streams. The selected
  name persists in `server-state.json` beside the app's settings. That directory must be writable; a failed
  state write shows a notice and switching still works.

## Files

| Path | What |
|---|---|
| `manifest.json`, `icon.png`, `application.qrc` | the AppLoad app; `tools/make-icon.py` draws the icon |
| `ui/` | the screen: `main.qml` (state, AppLoad endpoint, page switch), chat list, chat (`WorkRow`, `ModeMenu`), new chat, cards, `TerminalPage`, `WorkPage`, `T3Logo` |
| `backend/` | the helper: `appload.go` (socket protocol), `t3.go` (T3 API and protocol selection), `protocol_v2.go` (v2 adapter), `rpc.go` (WebSocket RPC), `view.go` (what is shown), `render.go` (Markdown to Qt rich text), `timeline.go` (work rows), `terminal.go`, `work.go` (diff, files, git), `rpcstream.go` (streamed RPC), tests |
| `backend/demo/` | the demo server: a stand-in for T3 Code with invented chats (protocol v2), for the emulator and the README's pictures |
| `build.sh` | builds `dist/t3paper` (arm64), `dist/pc/t3paper` (`./build.sh pc`) or `dist/demo/t3paper-demo` (`./build.sh demo`); Docker only |
| `install.sh` | copies the app to the tablet, `--key` also the settings file; runs the self-check |
| `tools/Dockerfile` | Qt 6.8 (the tablet's version), rcc, and AppLoad's PC emulator for tests |
| `tools/emulate.sh`, `tools/cards.qml` | run the app in the emulator against live T3 or the demo server; sample approval/question cards |
| `docs/screenshots/` | the README's pictures, taken from the demo server |

## Install from a computer

`./install.sh` copies `dist/t3paper` to the tablet and runs the self-check; `--key` also copies
`~/.config/t3paper/config.json`. The head of the script lists the route options (`TABLET_HOST`, `TABLET_VIA`,
`TABLET_SSH`).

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
tools/emulate.sh click X Y  # the picture's coordinates
tools/emulate.sh type "TEXT"
tools/emulate.sh log
tools/emulate.sh stop
```

To run the emulator against another settings folder:

```
./build.sh pc
T3PAPER_CONFIG_DIR="$HOME/.config/t3work" tools/emulate.sh start
```

The emulator's screen lies on its side, as the tablet does with its keyboard, at half size: 1080x810.
`T3PAPER_ORIENTATION=portrait` gives the upright screen (810x1080). `T3PAPER_SCALE=1` gives the tablet's full
size (2160x1620 or 1620x2160): every pixel as on the device. At half size the emulator drops every second
pixel, so thin strokes break; judge type and lines at full size only. The app has no orientation code of its
own: it fills the view AppLoad gives it, and its unit follows the view's size (`u` in `ui/main.qml`).
All of these are read when the emulator starts.

`T3PAPER_SHOTS` selects the screenshot directory; `T3PAPER_EMULATOR_NAME` selects a separate
container for concurrent checks (use the same name on every emulator command); two emulators at the same
time also need two `T3PAPER_DISPLAY` numbers.
The fixture and HTTP/WebSocket tests cover both protocols, including send, stop, new chat,
approval/question replies, usage, settled lists and visible conversation history. Fixtures
contain invented text only; see `backend/testdata/CONTEXT.md`. `./build.sh test` runs both vet and tests.

The emulator uses the tablet's own fonts when available, copied once to `~/.cache/t3paper-fonts`
(`/usr/share/fonts/ttf/noto` from the tablet), so a missing glyph shows as on the device.
Those fonts have ▲ ▼ ‹ · … but not ✓ ✕ ★; the screen uses only the first set (the access menu draws its mark).
If that cache is absent, the emulator reports that it is using the image's Noto fonts;
that checks layout and interactions but does not verify exact tablet font rendering.
`T3PAPER_FONTS` can point to an existing font cache. No tablet connection is needed for emulation.

The emulator's own "<Swipe>" button (its stand-in for the swipe from the top edge) is invisible, because it
sat on the app's clock; a click in the top right corner still acts as that swipe.

## The demo server

`backend/demo` answers enough of T3 Code's protocol v2 for every page of the app: the chat list, chats with
work rows, an approval, a question, the diff, files, git status, the terminal and plan usage. It runs no agent
and no command. A message gets a fixed reply; an approval or an answer closes its card; stop ends the turn;
the chat menu pins, settles, renames and removes. All its text is invented (`backend/demo/data.go`).

```
./build.sh pc && ./build.sh demo
tools/emulate.sh demo        # the demo server on 127.0.0.1:37730 (T3PAPER_DEMO_PORT) and the app against it
```

The README's pictures: `T3PAPER_SCALE=1 tools/emulate.sh demo` (full size, on its side), open the page with
`tools/emulate.sh click X Y`, then `tools/emulate.sh shot NAME`, and copy the file to `docs/screenshots/`.
They are PNG without loss, 2160x1620. They show the image's Noto fonts where the app's own fonts lack a glyph,
not the tablet's.

## Bundled design assets

The palette and typography live in `ui/Theme.qml`. UI fonts are static TTF, regular and bold only.
All three families use SIL Open Font License 1.1; licence texts ship in `ui/fonts/`.

- Inter 4.1: https://github.com/rsms/inter/releases/download/v4.1/Inter-4.1.zip (`extras/ttf`).
- JetBrains Mono 2.304: https://github.com/JetBrains/JetBrainsMono/releases/download/v2.304/JetBrainsMono-2.304.zip (`fonts/ttf`).
- Source Serif 4, 4.005R: https://github.com/adobe-fonts/source-serif/releases/download/4.005R/source-serif-4.005_Desktop.zip (`TTF`).
- Claude and OpenAI marks: Simple Icons 16.37.0, CC0, supplied SVG paths.
  `ModelMark.qml` thresholds their coverage to exact clay or black pixels. Unknown providers use a square.
- Colour says one thing each: clay is Claude (its mark and its plan bars), black is Codex and every other
  provider, blue is "working", amber is "needs you", green and red are done and failed, added and removed.
