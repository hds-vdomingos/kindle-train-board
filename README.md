# Kindle home dashboard

A dashboard for a jailbroken Kindle: UK train departures, weather, Smart Life (Tuya) lights, heaters
and plugs, and the state of a Linksys mesh. It is one Go program that runs on the Kindle, so you don't
need a server.

![The screens, with made-up data](screenshots/overview.png)

It takes over the home screen, and the power button sleeps and wakes it. It also stops Amazon's usage
reporting (`fastmetrics`) until the next restart.

## Before you start

You need:

- A Kindle with a 600x800 screen. I have only tested a Kindle Basic 3 (2019) on firmware 5.18.1.1.1.
- A computer with a terminal and [Go](https://go.dev/dl/) (see `kindle/board/go.mod` for the version).
  The commands below were run on macOS.
- A USB cable, and Wi-Fi that both the Kindle and the computer are on.

Jailbreaking can brick a Kindle and may break Amazon's terms. You do it at your own risk.

Trains and weather only work for the UK. Smart Life and Linksys are optional.

## Install

### 1. Jailbreak the Kindle and turn on SSH

Follow [docs/jailbreak.md](docs/jailbreak.md), steps 1 to 4, and the first half of step 5 (creating a
key and copying it to the Kindle). At the end you should have:

- FBInk at `/mnt/us/libkh/bin/fbink` (the jailbreak installs it)
- the Jobman book, with SSH over Wi-Fi turned on
- your public key in `jobman/ssh/etc/dropbear/authorized_keys` on the Kindle

Find the Kindle's IP address in your router's device list. Then add this to `~/.ssh/config` on your
computer, with your address:

```
Host kindle
    HostName 192.168.1.50
    User root
    IdentityFile ~/.ssh/kindle_ed25519
```

Check it works before going on. This should print `fbink`:

```
ssh kindle ls /mnt/us/libkh/bin/fbink | xargs basename
```

The Kindle can't be reached while it is asleep.

### 2. Get the code and build it

```
git clone https://github.com/hds-vdomingos/kindle-kt4-dashboard.git
cd kindle-kt4-dashboard/kindle/board
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o trainboard .
```

### 3. Copy it to the Kindle

From the same folder (`kindle/board`):

```
ssh kindle 'cat > /mnt/us/trainboard.new && mv /mnt/us/trainboard.new /mnt/us/trainboard && chmod +x /mnt/us/trainboard' < trainboard
ssh kindle 'cat > /mnt/us/documents/trainboard.sh' < ../trainboard.sh
```

### 4. Start it

```
ssh kindle sh /mnt/us/documents/trainboard.sh
```

You can also open the "Home" item in the Kindle library. The dashboard appears after a few seconds.

### 5. Set your stations and weather

On the Kindle, tap Settings at the bottom of the screen:

- From and To: type a station name or its three-letter code.
- Weather: type your postcode, or just the first half of it.

Until you do, it shows London Paddington to Reading and London weather.

### 6. Start it at every boot (optional)

From `kindle/board`:

```
ssh kindle 'mntroot rw && cat > /etc/upstart/trainboard-home.conf; mntroot ro' < ../trainboard-home.conf
ssh kindle 'mntroot rw && cat > /etc/upstart/trainboard-ssh.conf; mntroot ro' < ../trainboard-ssh.conf
```

The first line opens the dashboard at boot. The second starts SSH at boot, accepting your key only, so
the default Jobman password stops being a way in. Restart the Kindle and check that `ssh kindle` still
connects. It can take a few minutes after boot.

## Smart Life devices (optional)

Each device only accepts commands encrypted with its own "local key". You read the keys once through a
free [Tuya developer project](https://platform.tuya.com) linked to your Smart Life app.
[TinyTuya's setup wizard](https://github.com/jasonacox/tinytuya#setup-wizard---getting-local-keys)
explains how and lists every device with its `id`, `key` and, if it is on your network, `ip`.

1. Write a `tuya.json` with one entry per device:

   ```json
   [{"name": "Hall Light", "id": "device-id", "key": "16-character-key", "ip": "address-or-empty"}]
   ```

2. Copy it over: `ssh kindle 'cat > /mnt/us/tuya.json' < tuya.json`
3. Restart the dashboard (the command in step 4).

A device with "light" in its name appears under Lights, "heater" under Heating, and anything else under
Plugs. Local control works with protocol 3.3 devices that have a single switch.

To control devices in another house, also copy a `tuya-cloud.json` with your Tuya project's details to
`/mnt/us/`. Use the host for your data centre.

```json
{"apiKey": "...", "apiSecret": "...", "host": "https://openapi.tuyaeu.com"}
```

Tuya's trial subscription for the project expires and has to be renewed on their site. You can switch
the cloud off in Settings.

## Linksys network pages (optional)

These talk to a Linksys mesh or router. I have tested three WHW01 nodes. Create `router.json` with the
router's address and admin password:

```json
{"address": "192.168.1.1", "password": "admin password"}
```

Copy it with `ssh kindle 'cat > /mnt/us/router.json' < router.json`, then restart the dashboard.

The Network tile then shows how many nodes are up and how many devices are connected. Tap it for three
tabs:

- Overview: the router's own speed test, the nodes and router details.
- Map: how the nodes are linked.
- Devices: everything connected, weakest Wi-Fi signal first.

Tap a node to see its devices, and swipe up or down to page through a long list. To rename a node on
the Kindle, add `"names":{"Child node 1":"Bedroom"}` to `router.json`. The dashboard doesn't change any
router settings.

## Keep your secrets safe

`tuya.json`, `tuya-cloud.json` and `router.json` hold keys and passwords in plain text. Anyone who plugs
your Kindle into a computer can read them. Don't commit them; `.gitignore` already lists them. Delete
your local copies once they are on the Kindle, or keep them somewhere private.

## Using it

- Trains shows up to 10 departures in the next one or two hours (set in Settings). A bar appears when
  there are disruption notices.
- Weather shows sunrise, sunset and today hour by hour: rain chance as bars, wind in mph as a line, and
  stripes behind hours with any sun.
- Turning on anything that isn't a light takes a second tap.
- The front light slider is in Settings. All the way left is off, which saves battery.
- Without `router.json`, the Network tile shows download speed, tested every half hour with a 2 MB file
  from speed.cloudflare.com.

## Update, stop or remove

- Update: `git pull`, then repeat steps 2 to 4.
- Get the normal Kindle back: `ssh kindle touch /mnt/us/NO_DASHBOARD`, then restart. You can also create
  that empty file over USB. Delete it to get the dashboard again.
- Remove the boot jobs:
  `ssh kindle 'mntroot rw; rm /etc/upstart/trainboard-home.conf /etc/upstart/trainboard-ssh.conf; mntroot ro'`

## Troubleshooting

- The log is `/mnt/us/trainboard.log`: `ssh kindle cat /mnt/us/trainboard.log`
- `ssh kindle /mnt/us/trainboard -preview /tmp/pv` saves every page as a PNG from live data, without
  switching anything.
- Trains are read from the nationalrail.co.uk departures page. It isn't an official API, so a redesign
  of that site can break it.
- If holding the power button leaves the Kindle's "Power" box open behind the dashboard, restart the
  Kindle.

## Credits and licence

The code is under the [MIT licence](LICENSE). It relies on:

- [FBInk](https://github.com/NiLuJe/FBInk) to draw on the screen
- [Weather Icons](https://github.com/erikflowers/weather-icons), included under the
  [SIL OFL 1.1](kindle/board/weathericons-OFL.txt)
- [Open-Meteo](https://open-meteo.com) for weather and [postcodes.io](https://postcodes.io) for postcodes
- the [uk-railway-stations](https://github.com/davwheat/uk-railway-stations) list (ODbL), downloaded on
  first use
