# TIMNL

A kitchen dashboard on a reTerminal E1001 running TRMNL firmware. One Go
server fetches the data (CalDAV, Home Assistant, Open-Meteo), renders pages
with templ and serves them to the device as 800×480, 2-bit greyscale PNGs.

Each device wake (every 15 minutes, or a button press) asks for the next
page. The server renders it on the spot: a short-lived headless Chromium
screenshots the page, then it's quantised to the panel's 4 greys. Data
fetches run in the background; a failed fetch keeps the previous data.

## Development

```bash
cp config.example.yaml config.yaml   # fill in, secrets via ${VAR}
make generate                        # after editing .templ files
go run ./cmd/timnl                   # http://localhost:8092
```

`/` lists the pages. `/preview/<page>` is the HTML, `/preview/<page>.png`
what the device gets; `?now=2026-11-25T08:00:00+01:00` shows either at
another time.

A page is a templ component in `internal/views`, registered in `pages` in
`pages.go` and added to `pages` in the config.

## Deployment

The server needs Chromium (`pacman -S chromium`), and from this repo only
the binary:

```bash
make linux   # bin/timnl-linux-amd64
```

Run it as `timnl -config /etc/timnl/config.yaml` with secrets in the
environment, a writable `state_dir`, and port 8092 open to the device. In
the device's WiFi setup portal, set the server URL to `http://<server>:8092`.

## Device API

TRMNL's "bring your own server" API: `/api/setup`, `/api/display`,
`/api/log`. No device authentication, so keep it on the LAN. The device's
battery level shows in the footer. Against ghosting, each device gets a 2–3
minute black-and-white wipe on its first request after `wipe_hour` each day
(firmware 1.8.14 or newer). Each device's place in the rotation survives
restarts.
