# Gohome

Home automation for the geek home. Built in Go.

[![Build Status](https://github.com/barnybug/gohome/workflows/Go/badge.svg)](https://github.com/barnybug/gohome/actions)
[![GoDoc](https://godoc.org/github.com/barnybug/gohome?status.svg)](http://godoc.org/github.com/barnybug/gohome)

## Features

- Lightweight, small memory footprint (runs on the Raspberry Pi)
- Modular, distributed and extendible
- Remotely controllable
- RFID keyless entry
- Smart burglar alarm
- Historic weather monitoring and alerting
- Zoned central heating control
- Automatic plant irrigation system
- Sunset / sunrise triggered home lighting

## Devices supported

- rfxcom RFXtrx433 USB device (http://www.rfxcom.com/)
- Homeeasy remote control sockets/lights (http://homeeasy.eu/)
- Arduino with relay module (http://arduino.cc/)
- ZTE 3g modem (ZTE MF110/MF627/MF636, SMS support)
- USB 125KHZ EM4100 RFID Proximity Reader (RFID tag reader)
- Oregon Scientific WMR100/200 weather station
- Audio out (espeak text to speech)
- Foscam wireless IP cameras
- Motion webcam application
- Currentcost electricity monitor
- LIRC infra-red transmitters

## Services supported

- MQTT
- Twitter
- Jabber
- REST API
- Email
- SMS
- Graphite (graphs)
- Wunderground (http://www.wunderground.com/)

## Installation

Installation is easy, just download the binary from the github releases page (builds are available for Linux 32-bit, 64-bit and ARM):
https://github.com/barnybug/gohome/releases/latest

For the raspberry pi, download the ARM build.

Rename and make the download executable:

    $ cp gohome-my-platform /usr/local/bin; chmod +x /usr/local/bin/gohome

You also will need mosquitto installed:

### Debian/Ubuntu/Raspbian:

    $ apt-get install mosquitto
    $ service mosquitto start

### ArchLinux

    $ packer -S mosquitto
    $ systemctl enable --now mosquitto

## Configuration

An example configuration is at:
https://github.com/barnybug/gohome/blob/main/config.yml

Edit this to match your setup and upload:

    $ gohome config config config.yml

or via the api:

    $ curl -XPOST localhost:8723/config?path=config --data-binary @config.yml

## Running

gohome runs as a set of distributed and independent processes/services. They
can run across different hosts connecting to the same network, with the pubsub
bus (MQTT) connecting all the components together.

Set `GOHOME_MQTT` to the url of the MQTT broker, `tcp://host:port`, or
`tcps://host:port` to connect with TLS. If the broker needs a username and
password, include them in the url:

    $ export GOHOME_MQTT=tcps://user:password@mqtt:8883

Special characters in the username and password must be percent-encoded, e.g.
`p@ss/word` as `p%40ss%2Fword`. With TLS, the broker's certificate must be valid
for the host name, and signed by a CA the system trusts. To use your own CA, add
it to those, or set `SSL_CERT_FILE` to a file of all the CA certificates to trust
(services use these for https too).

To manually run a gohome service:

    $ gohome run <service>

The best way to manage the whole set of services is using your user systemd -
because you probably want to ensure they are restarted if they happen to
crash. Any recent Archlinux comes with this preconfigured, you just need to
install the gohome services by running the script `setup.sh` provided:

    $ cd systemd && ./setup.sh

This will enable and start all the services defined in by `SERVICES=...` in
`setup.sh`.

The 'services' don't necessarily have to be gohome itself - you can add
scripts to the system of your own crafting. The `script` service can wrap
external scripts and passes on any events printing to stdout by the external
script into gohome, allowing quick and easy integration.

## Security

Anything that can publish to the MQTT broker can control gohome, so restrict
access to the broker. In addition:

- Use `tcps://` in `GOHOME_MQTT` if it has a password and the broker is on
  another host: `tcp://` sends the password unencrypted. Keep the password out of
  the systemd unit by setting `GOHOME_MQTT` in an `EnvironmentFile` only you can
  read (`environmentFile` in the home-manager module), which overrides the unit's
  own setting.
- The `script` query (e.g. via jabber, sms, telegram or the api) and the
  automata `Script()` action run programs from the directory named by the
  `GOHOME_SCRIPTS` environment variable, which must be an absolute path. If it
  is unset, running scripts is disabled. Arguments are limited to plain words.
- Queries by jabber are only accepted from the bare JIDs listed in
  `jabber.allow`, and by sms from the numbers in `sms.allow` (by default, only
  `sms.telephone`).
- The api listens on `127.0.0.1:8723`. To listen on another address
  (`GOHOME_API_LISTEN`, e.g. `:8723`), set `GOHOME_API_TOKEN`: every request then
  needs `Authorization: Bearer <token>`, which the `gohome` command line sends
  when `GOHOME_API_TOKEN` is set in its environment. Web pages may only call the
  api from the origins listed in `GOHOME_API_ORIGINS` (comma-separated, e.g.
  `https://home.example.org`). Queries must be sent by POST.

## Building from source

To build yourself from source:

    $ go get github.com/barnybug/gohome
    $ cd $GOPATH/src/github.com/barnybug/gohome
    $ make install

This will produce a binary `gohome` in `~/go/bin` (ie. $GOPATH/bin), after this follow the steps as above.
