# Jailbreak, SSH and first install

A record of what was done to one Kindle in December 2026. Jailbreaking changes often and can brick a
device, so follow the current instructions at [kindlemodding.org](https://kindlemodding.org/jailbreaking/)
and use this only to see what worked here. It is your own device and your own risk.

## The device

| | |
|---|---|
| Model | Kindle Basic 3 (2019, "KT4"), 600x800 |
| Firmware | 5.18.1.1.1 (build 476967 023) |
| Method | [SpiderCat](https://kindlemodding.org/jailbreaking/SpiderCat/), listed then for this model on 5.16.3 to 5.19.5 |

Check yours with the [jailbreaking wizard](https://kindlemodding.org/jailbreak-wizard.html) before
starting: the right method depends on model and firmware.

## 1. Block updates while jailbreaking

SpiderCat needs Wi-Fi on, and an Amazon update arriving at that moment can spoil the jailbreak. The
project's advice is to leave so little free space that no update fits.

1. Connect the Kindle by USB.
2. Fill it until only **50 to 90 MB** is free. A filler script does this (we used the `filler.sh` by
   [iiroak](https://github.com/iiroak)); it writes files into a `fill_disk` folder.

## 2. Run SpiderCat

1. Download `https://kindlemodding.org/spidercat/spidercat.azw3`.
2. Copy it into the Kindle's `documents` folder, then eject.
3. Turn Wi-Fi on and open the book from the library. A blank page for several seconds is normal.
4. "Restarting Kindle" means it worked.

## 3. Clean up

With the Kindle on USB again:

1. Check no `update*.bin` file has appeared.
2. Delete the `fill_disk` folder.
3. Delete `documents/spidercat.azw3` and its `spidercat.sdr` folder.

The jailbreak leaves `privesc_marker.txt`, `JAILBROKEN.txt` and FBInk (`libkh/bin/fbink`), which the
dashboard uses to draw. According to the project, updates are blocked once jailbroken.

## 4. Install Jobman (this gives SSH)

KUAL, the older launcher, does not work with this jailbreak. Its package manager, KPM, installs
Jobman instead, which includes an SSH server.

In the search bar of the Kindle's home screen, with Wi-Fi on, enter each line:

```
;kpm update
;kpm install jobman
```

A **Jobman** book appears. Open it and turn on SSH over Wi-Fi. Jobman did not list this model as
tested, but it worked.

Started from its menu, the server accepts the default password `kindle`. Anyone on your Wi-Fi can use
that, so switch to a key as below.

## 5. Use an SSH key, at every boot

On your computer:

```
ssh-keygen -t ed25519 -f ~/.ssh/kindle_ed25519
```

Put the line in `~/.ssh/kindle_ed25519.pub` into this file on the Kindle (reachable by USB):

```
jobman/ssh/etc/dropbear/authorized_keys
```

Then, with SSH running, install the boot job from the `kindle` folder of this project:

```
ssh -i ~/.ssh/kindle_ed25519 root@<kindle-ip> 'mntroot rw && cat > /etc/upstart/trainboard-ssh.conf; mntroot ro' < trainboard-ssh.conf
```

Restart and check that `ssh -i ~/.ssh/kindle_ed25519 root@<kindle-ip>` gets in. This server takes keys
only, not the password. It can need a few minutes after boot, and it is unreachable while the Kindle
sleeps.

Next: [install the dashboard](../README.md#2-get-the-code-and-build-it).

## Undoing it

| To remove | Do |
|---|---|
| The dashboard at boot | Create an empty file `NO_DASHBOARD` on the Kindle and restart |
| SSH at boot | Delete `/etc/upstart/trainboard-ssh.conf` (after `mntroot rw`) |
| Jobman | `;kpm uninstall jobman` in the search bar |

Removing the jailbreak itself was not tried; see kindlemodding.org.
