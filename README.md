# Ant farm clock

A side view of an ant farm that shows the current local time. The digits are grains of sand. Ants walk in from the edges carrying the grains and set them down. When the minute changes, they carry away the grains that no longer belong and bring the new ones.

You can type a time under the farm, or step the minutes with the buttons, and watch the ants rebuild that time. Press `now` to follow the current time again.

## Open it

Serve this folder and open `index.html`. Fetching the WebAssembly module needs a web server, so opening the file directly may not start the clock.

```sh
python3 -m http.server 8080
```

Then visit http://localhost:8080/

GitHub Pages can serve the same files from the repository root. `main.wasm` and `wasm_exec.js` are already in the repository, so the page does not need a build step to run.

## Rebuild

Go 1.22 or newer:

```sh
./build.sh
```

`build.sh` compiles `main.wasm` with `GOOS=js GOARCH=wasm` and copies the matching `wasm_exec.js` from that Go installation. Keep those two files together when you update the page.

## Tests

```sh
go test ./...
```

The tests cover the sand-grain digit layout, which grains have to move when one time changes into another, and setting a time for the ants to build.
