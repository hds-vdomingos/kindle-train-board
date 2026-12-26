# Kindle home dashboard

Turns a jailbroken Kindle into a wall dashboard: UK train departures, weather, and Smart Life (Tuya)
lights, heaters and plugs. One Go program that runs on the Kindle itself; no server.

![Screens, with made-up data](screenshots/overview.png)

The dashboard replaces the Kindle's home screen. The power button sleeps and wakes it.
While it runs, Amazon's usage reporting (`fastmetrics`) is stopped.

## What you need

- A **jailbroken** Kindle with a 600x800 screen. Tested only on a Kindle Basic, firmware 5.18.1.1.1.
  How this one was jailbroken and given SSH is in [docs/jailbreak.md](docs/jailbreak.md); you do it at your own risk.
- [FBInk](https://github.com/NiLuJe/FBInk) on the Kindle at `/mnt/us/libkh/bin/fbink`.
- SSH to the Kindle as root. `trainboard-ssh.conf` assumes Jobman's dropbear in `/mnt/us/jobman/`.
- [Go](https://go.dev) (the version in `kindle/board/go.mod`, or newer) on your computer.

## Set up

In these commands, replace `<kindle-ip>` with your Kindle's address.

### 1. Say where you are

You can do this later on the Kindle (Settings: From, To, Weather postcode). Or do it from your computer:

Copy `kindle/config.example.json` to `config.json` (git ignores it) and edit it:

| Field | Meaning |
|---|---|
| `from`, `to` | the two station names as they appear in the address of nationalrail.co.uk's live departures page |
| `toCode` | the destination's three-letter station code |
| `title` | heading of the trains page |
| `operator` | train company name, as National Rail writes it, for network alerts |
| `place`, `lat`, `lon` | weather heading and location |

```
ssh root@<kindle-ip> 'cat > /mnt/us/config.json' < config.json
```

### 2. Build and copy the program

```
cd kindle/board
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o trainboard .
ssh root@<kindle-ip> 'cat > /mnt/us/trainboard.new && mv /mnt/us/trainboard.new /mnt/us/trainboard && chmod +x /mnt/us/trainboard' < trainboard
ssh root@<kindle-ip> 'cat > /mnt/us/documents/trainboard.sh' < ../trainboard.sh
```

Start it from the Kindle library ("Home"), or with `ssh root@<kindle-ip> sh /mnt/us/documents/trainboard.sh`.

### 3. Open it at every boot (optional)

```
ssh root@<kindle-ip> 'mntroot rw && cat > /etc/upstart/trainboard-home.conf; mntroot ro' < ../trainboard-home.conf
```

Do the same with `trainboard-ssh.conf` for key-only SSH at boot. Put your public key in Jobman's
`authorized_keys` and check that it works **before** relying on it.

To get the normal Kindle back, create an empty file `/mnt/us/NO_DASHBOARD` and restart.

### 4. Smart Life devices (optional)

Each device only accepts commands encrypted with its own "local key", which you read once from a free
[Tuya developer project](https://platform.tuya.com) linked to your Smart Life app.
[TinyTuya's setup wizard](https://github.com/jasonacox/tinytuya#setup-wizard---getting-local-keys)
walks you through it and lists every device with its `id`, `key` and, for those on your network, `ip`.

Write them to `tuya.json` and copy it to `/mnt/us/tuya.json`:

```json
[{"name": "Hall Light", "id": "device-id", "key": "16-character-key", "ip": "address-or-empty"}]
```

A name containing "light" goes on Lights, "heater" on Heating, anything else on Plugs. Only protocol
3.3 devices with a single switch are supported locally.

For devices somewhere else, also create `/mnt/us/tuya-cloud.json` from your Tuya project:

```json
{"apiKey": "...", "apiSecret": "...", "host": "https://openapi.tuyaeu.com"}
```

Use the host for your data centre. The project's trial subscription has to be renewed on Tuya's site.
The cloud can be switched off in Settings on the Kindle.

> **These two files are secrets.** Anyone who plugs the Kindle in by USB can read them and control your
> devices. Never commit them.

## Using it

- **Trains** looks 1 or 2 hours ahead (Settings) and lists at most 10 departures. A bar appears when
  there are disruption notices.
- Weather shows sunrise and sunset, and today hour by hour: sky symbols, rain chance (bars), wind in mph (line) and stripes behind hours with any sun. Symbols: [Weather Icons](https://github.com/erikflowers/weather-icons) (SIL OFL 1.1).
- The **Network** tile shows the internet download speed as the Kindle gets it (never more than its own
  Wi-Fi can carry), tested every half hour with a 2 MB file from speed.cloudflare.com.
- With a Linksys mesh or router, create `/mnt/us/router.json` (`{"address":"192.168.1.1","password":"admin password"}`).
  The tile then shows how many nodes are up, how many devices are on, and the router's own speed test. It opens three tabs: **Overview** (speed,
  nodes, router details), **Map** (how the nodes are linked) and **Devices** (weakest Wi-Fi signal first).
  Tap a node to see what is connected to it, and swipe up or down to page through a long list. To call a node something else on the Kindle, add
  `"names":{"Child node 1":"Bedroom"}` to `router.json`. These pages only read from the router.
  `router.json` is a secret: anyone who plugs the Kindle in can read your router password.
- **Settings** is the bar at the bottom of the home screen.
- Settings has a slider for the front light; all the way left is off, which saves battery.
- Turning on anything that is not a light needs a second tap.
- Holding the power button can leave the Kindle's "Power" box open behind the dashboard; restarting the
  Kindle clears it.

## Troubleshooting

- The log is `/mnt/us/trainboard.log`.
- `/mnt/us/trainboard -preview DIR` writes every page to `DIR` as PNG from live data, without switching anything.
- Trains are read from the public nationalrail.co.uk departures page. It is not an official API, so a
  redesign of that page can break it.
- Weather is from [Open-Meteo](https://open-meteo.com) (UK time zone).

## Choosing places on the Kindle

Settings has From, To, Swap and Weather. Stations are searched by name or three-letter code in the
[uk-railway-stations](https://github.com/davwheat/uk-railway-stations) list (ODbL), downloaded on first use.
The weather postcode (or its first half) is looked up once with [postcodes.io](https://postcodes.io);
only the district name and coordinates are saved, in `/mnt/us/config.json`.
