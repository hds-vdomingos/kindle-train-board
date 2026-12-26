#!/bin/sh
# Name: Home
# Author: kindle-train-board
# The dashboard. The power button sleeps and wakes it. To get the normal Kindle
# back, create /mnt/us/NO_DASHBOARD and restart.
# only one copy: stop the old restart loop, then its program, and wait for both
[ -f /tmp/trainboard.pid ] && kill "$(cat /tmp/trainboard.pid)" 2>/dev/null
old=$(pidof trainboard)
if [ -n "$old" ]; then
    kill $old; sleep 3
    old=$(pidof trainboard) && kill -9 $old && sleep 3
fi
cat > /tmp/trainboard.run <<'RUN'
UI="awesome KPPMainApp cvm pillowd mesquite JunoStatusBarDriver"
export UI
echo $$ > /tmp/trainboard.pid
resume() {
    killall -CONT $UI 2>/dev/null
    lipc-set-prop com.lab126.powerd preventScreenSaver 0
    DISPLAY=:0 xrefresh   # repaint over the board
}
sleep 5   # let the library finish opening us
# pause, not stop, the interface: it comes back instantly
trap resume EXIT
trap 'exit 0' HUP INT TERM
lipc-set-prop com.lab126.powerd preventScreenSaver 1
killall -STOP $UI
# Amazon usage reporting; nothing depends on it. It is back after a restart without this line.
stop fastmetrics >/dev/null 2>&1
# let Smart Life devices' announcements through the firewall
iptables -C INPUT -i wlan0 -p udp --dport 6667 -j ACCEPT 2>/dev/null ||
    iptables -A INPUT -i wlan0 -p udp --dport 6667 -j ACCEPT
while true; do
    /mnt/us/trainboard   # restarted if it ever exits
    [ -f /mnt/us/NO_DASHBOARD ] && exit 0
    sleep 5
done
RUN
[ -f /mnt/us/trainboard.log ] && mv /mnt/us/trainboard.log /mnt/us/trainboard.log.old
setsid sh /tmp/trainboard.run >/mnt/us/trainboard.log 2>&1 </dev/null &
