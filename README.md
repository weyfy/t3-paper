# T3 Paper

[T3 Code](https://github.com/pingdotgg/t3code) on the reMarkable Paper Pro. Read your coding agents' chats on
e-ink, write to them, answer their approvals and questions, and look at the diff, away from the computer screen.

<p>
  <img src="docs/screenshots/chats.png" width="100%" alt="The chat list: pinned and active chats with their state">
</p>

T3 Paper is an app for [AppLoad](https://github.com/asivery/rm-appload). It talks to the T3 Code server that
already runs on your computer; it needs no server of its own and no cloud. Everything is open source (MIT).

It is an unofficial client, not made by or affiliated with the T3 Code team or with reMarkable. T3 Code is alpha
and its API can change: an update of T3 Code can break the app until the app follows.

The code was written with [Claude Code](https://claude.com/claude-code) and tested on the author's own tablet.

The pictures on this page show the screen as it is on the tablet when it lies on its side, as with the
keyboard: 2160 × 1620, every pixel. Click a picture for its full size. They come from the demo server in this
repository ([try it without a tablet](#try-it-without-a-tablet)); all chats in them are invented.

## What it does

- **Chat list.** Your chats as in T3 Code's sidebar: pinned, active, settled, with their state (Working, Approval,
  Input, Done, Failed). Hold a chat to pin, rename, settle, archive or delete it.
- **Chat.** Your messages and the agent's answers, with Markdown, code and tables. Each turn has one row for its
  work ("Worked for 2m 47s": commands, edits, searches); a tap opens it. The open chat follows new text while
  you are at its end.
- **Write and steer.** Send a message, add to a running turn, stop a turn. Switch Build / Plan and the access mode
  (Supervised, Auto-accept edits, Auto, Full access). Text you did not send stays per chat.
- **Approvals and questions.** Answer the agent's "Run a command?" and its questions with a tap.
- **New chat.** Pick a project, a model of your ready providers and a reasoning level.
- **Diff, files, git.** The chat's diff, whole or per turn. The project's files to read. Branch, changes, Pull,
  Commit, Commit & push (each asks first).
- **Terminal.** The chat's own shell, with a key bar (Esc, Tab, Ctrl+C, arrows) for the on-screen keyboard.
- **Plan usage.** How much of your Claude and Codex plans is left, when T3 Code reports it.
- **Made for e-ink.** Black and white with a few colours, page buttons in place of scrolling, a Redraw button
  against ghosting, a clock and the frontlight in the top bar. After 10 minutes without a touch the app pauses and
  uses no network. Closing the app stops everything: nothing runs in the background.
- **Keyboard.** Every button has a key; **Show keys** prints them on the buttons.
- **Several servers.** One app can switch between several T3 Code servers.

Not in it: images and the browser preview. Those stay in T3 Code on a computer.

<p>
  <img src="docs/screenshots/chat.png" width="100%" alt="An open chat with a running turn">
</p>
<p>
  <img src="docs/screenshots/approval.png" width="49%" alt="An approval card: Run a command? Approve, Always allow this session, Decline">
  <img src="docs/screenshots/question.png" width="49%" alt="A question card with two questions and their options">
</p>
<p>
  <img src="docs/screenshots/diff.png" width="49%" alt="The diff of a chat with added and removed lines">
  <img src="docs/screenshots/terminal.png" width="49%" alt="The terminal page with its key bar">
</p>
<p>
  <img src="docs/screenshots/usage.png" width="49%" alt="Plan usage: the share of each plan that is left, in the provider's colour">
  <img src="docs/screenshots/keys.png" width="49%" alt="The chat list with the keys printed on the buttons">
</p>

## What you need

- A **reMarkable Paper Pro** with developer mode and SSH. Tested on OS 3.27.3. Turning developer mode on
  erases the tablet (factory reset), so sync your notebooks first.
- **xovi with AppLoad** on the tablet: [xovi](https://github.com/asivery/xovi), its extension
  [qt-resource-rebuilder](https://github.com/asivery/rm-xovi-extensions) and
  [AppLoad](https://github.com/asivery/rm-appload), which needs both. Each project's page says how to install it.
- A **T3 Code server** that the tablet can reach over the network. Tested with protocol v2 (T3 Code 0.1.2) and
  the older protocol v1.

The app speaks plain HTTP with a key. Use it on a network you trust, or over a VPN such as Tailscale.

## Install

### 1. Make T3 Code reachable

T3 Code by default listens only on its own computer. Start it so that it also listens on your network, as T3
Code's [remote access guide](https://github.com/pingdotgg/t3code/blob/main/docs/user/remote-access.md) describes:

```
t3 serve --lan     # in the foreground
t3 up --lan        # as a background service
```

The port is 3773 unless you chose another one. Note the computer's address on your network (for example
`10.0.0.20`) or its Tailscale name.

### 2. Make a key for the tablet

On the computer that runs T3 Code:

```
t3 auth session issue --label "reMarkable (T3 Paper)" --ttl 365d --json
```

The answer holds the token. The options differ between T3 Code versions; `t3 auth session issue --help` lists
yours. T3 Code's guide says that a key which was not used for 30 days ends; then make a new one.

### 3. Put the app on the tablet

Download `t3paper-<version>-arm64.zip` from the
[releases page](https://github.com/weyfy/t3-paper/releases) and unpack it. It holds the folder `t3paper`.
Connect the tablet with its USB cable and copy the folder (the root password is on the tablet: Settings, Help,
About, Copyrights and licenses):

```
scp -r t3paper root@10.11.99.1:/home/root/xovi/exthome/appload/
```

### 4. Tell the app where T3 Code is

```
ssh root@10.11.99.1
mkdir -p /home/root/.config/t3paper && cd /home/root/.config/t3paper && umask 077
cat > config.json <<'EOF'
{"url": "http://<address of the T3 computer>:3773", "token": "<the token>"}
EOF
/home/root/xovi/exthome/appload/t3paper/backend/entry --check
```

`--check` lists what the app sees. It says so when the address or the key is wrong.
Optional: add `"tz": "Europe/Berlin"` (your zone) for the clock.

### 5. Open it

On the tablet open AppLoad, tap its reload button once, then **T3 Code**.

## Use

| To | Do |
|---|---|
| open a chat | tap it |
| pin, rename, settle, archive, delete | hold the chat in the list, or **More** in the chat |
| move through a long page | the ▲ ▼ buttons, or drag the bar at the right edge |
| answer an approval or a question | tap the answer on the card (questions: then **Send answer**) |
| stop a running turn | the round button in the writing box |
| change Build / Plan or the access mode | the two switches in the writing box |
| open the terminal, the diff, the files | the buttons at the top of the chat; a tap on the branch opens git |
| change the frontlight | tap the clock |
| clear ghosting | **Redraw** |
| close the app | **Close** on the chat list, or drag down from the top centre of the screen |

With a keyboard: **Show keys** on the chat list (Ctrl+K) prints the key on every button. Some keys have no
button:

| Key | What |
|---|---|
| Ctrl+1 … Ctrl+9 | open that chat of the list |
| Ctrl+Shift+[ and ] | the chat before or after the open one |
| Ctrl+` | terminal |
| Ctrl+Shift+D / E / G | diff / files / git |
| Shift+Tab | Build / Plan |
| Ctrl+. | stop the running turn |
| Ctrl+Shift+S | next server |

## Update and remove

Update: copy the new `t3paper` folder over the old one, then tap AppLoad's reload button.

Remove: on the tablet `rm -rf /home/root/xovi/exthome/appload/t3paper /home/root/.config/t3paper`. Then end the
key on the T3 computer: `t3 auth session list`, `t3 auth session revoke <id>`.

## If it does not work

- **The black strip under the title says the key is refused.** The key ended or was revoked. Make a new one
  (step 2) and put it in `config.json` (step 4).
- **No connection.** Run the check from step 4 on the tablet. If it cannot reach the server: is the tablet in
  the same network, does T3 Code listen on the network (step 1), does a firewall on the computer block port 3773?
- **It worked, then T3 Code got an update.** T3 Code's API changed. Look for a newer release here, or open an
  issue with the T3 Code version and what `--check` prints. Never paste your token.
- **The clock is wrong.** Set `"tz"` in `config.json`.

## Several servers

One app can switch between several T3 Code servers. Each server has its own settings file with its own key:

```
/home/root/xovi/exthome/appload/t3paper/backend/entry --add-server Work /home/root/.config/t3work/config.json
```

The first server is called Home unless `--self-name NAME` names it. Tap a server's name in the top bar to switch.
The other server shows how many of its chats wait for an approval or an answer.

To have two apps side by side in place of one switch, build the app a second time under another name:
[docs/development.md](docs/development.md#a-second-app-beside-the-first).

## Try it without a tablet

You need only Docker. The repository holds a small demo server with invented chats (it runs no agent) and uses
AppLoad's emulator for the screen:

```
./build.sh pc && ./build.sh demo
tools/emulate.sh demo                 # starts the demo server and the app
tools/emulate.sh shot chats           # a picture of the screen: /tmp/t3paper-emu/chats.png
tools/emulate.sh click 300 255        # a tap, in the picture's coordinates: opens the second chat
tools/emulate.sh stop
```

The screen lies on its side at half size (1080 × 810). `T3PAPER_SCALE=1 tools/emulate.sh demo` gives the
tablet's full size, and `T3PAPER_ORIENTATION=portrait` the upright screen.

The demo answers what you do: a message gets a reply, an approval closes its card, a new chat appears in the
list. `tools/emulate.sh start` runs the app against your own T3 Code server
(`~/.config/t3paper/config.json`) in place of the demo.

## Build it yourself

```
./build.sh          # dist/t3paper, for the tablet (arm64); Docker only
./build.sh test     # go vet and go test
./install.sh --key  # copies the app and ~/.config/t3paper/config.json to the tablet, then runs the check
```

How the app is made, its files, the emulator and the tests: [docs/development.md](docs/development.md).
Issues and pull requests are welcome: [CONTRIBUTING.md](CONTRIBUTING.md) says what a report needs.

## Licences

T3 Paper: MIT ([LICENSE](LICENSE)).

- Go modules: `github.com/yuin/goldmark` (MIT), `github.com/coder/websocket` (ISC), `github.com/hinshun/vt10x`
  (MIT).
- Fonts in `ui/fonts/`: Inter, JetBrains Mono, Source Serif 4, all SIL Open Font License 1.1; the licence texts
  are beside them.
- Claude and OpenAI marks: Simple Icons, CC0.
- AppLoad (`asivery/rm-appload`, GPL-3.0) is built only inside the test image and is never shipped; the app
  talks to it over its socket protocol.

"T3 Code" and "reMarkable" are names of their owners and are used here only to say what the app works with.
