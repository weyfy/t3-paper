# Report a problem, send a change

## Report a problem

Open an [issue](https://github.com/weyfy/t3-paper/issues/new/choose). These facts make it possible to find the
cause:

- the **T3 Paper** version (the name of the zip you installed, or the commit you built),
- the **T3 Code** version on your computer (`t3 --version`),
- the tablet's **OS version** (Settings, Help, About),
- what you did, what you expected, what the screen showed (the exact words of an error),
- what the self-check prints on the tablet:

  ```
  /home/root/xovi/exthome/appload/t3paper/backend/entry --check
  ```

**Never paste your token**, your `config.json`, or text of your chats that others must not read. The check
prints no token and no chat; it prints your server's name and address. Remove the address if it is private.

T3 Code is alpha and its API changes. If the app worked and stopped after an update of T3 Code, say which
version worked and which one does not.

## Send a change

Pull requests are welcome. Small ones are looked at soonest: one fix or one feature each.

- You need only Docker. `./build.sh test` must pass (go vet and go test).
- Try the change on the screen: `./build.sh pc && ./build.sh demo && tools/emulate.sh demo` runs the app
  against the demo server, with no tablet and no T3 Code server
  ([docs/development.md](docs/development.md#test)).
- The tablet's screen is slow and has few colours. Keep pages still: no animation, no scrolling lists, buttons
  large enough for a finger.
- Test data and the demo server hold invented text only. Put no real chat, name, address or key in a commit.

How the app is made and where each part is: [docs/development.md](docs/development.md).

## Licence

T3 Paper is MIT. A change you send is under the same licence.
