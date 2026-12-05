<h1 align="center">🦉 OBeaconFlood</h1>

<p align="center"><b>Offline 802.11 Beacon-Flood &amp; Evil-Twin Analyzer</b><br/>
detects rogue SSID floods and SSID impersonation from a capture — never transmits</p>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-Linux-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Category-OWireless-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/License-GPL--3.0-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Go-1.22%2B-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Deps-stdlib%20only-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/OwlSec-Toolkit-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Version-1.0-0a0a0a?style=flat-square&labelColor=b30000"/>
</p>

<p align="center">
  <a href="https://github.com/owlsecx/OBeaconFlood/releases/tag/v1.0"><b>⬇️ Download v1.0</b></a> ·
  <a href="https://owlsec.org"><b>owlsec.org</b></a>
</p>

---

> ⚠️ **AUTHORISED USE ONLY** — Craft and analyse captures only in a lab you control. OBeaconFlood never transmits. Unauthorised use is illegal.

---

## 📌 Overview

> 🔓 **OBeaconFlood is fully open source.** The complete source code is published in this
> repository under the GNU GPL-3.0. Nothing is hidden: read it, build it, audit it.

OBeaconFlood parses a captured 802.11 capture (pcap/pcapng with radiotap),
reconstructs the beacon landscape, and flags **beacon-flooding** (one radio
spraying many SSIDs) and **evil-twin / SSID impersonation** (a rogue AP
advertising a legitimate network's SSID). Findings are graded with MITRE ATT&CK
mapping and exportable.

---

## 💭 Why I built this

Beacon floods and evil twins both show up in a capture as "lots of beacons", but
they're different attacks: a flood is one MAC rotating through dozens of fake
SSIDs, while an evil twin is a new MAC claiming an SSID that already belongs to
someone else. Telling them apart by scrolling Wireshark is miserable. I wanted a
tool that ingests the capture offline, groups beacons by transmitter, and says
plainly "this radio is flooding N SSIDs" or "this SSID is now advertised by two
different BSSIDs" — without ever putting a card into monitor mode or sending a
frame. That is OBeaconFlood.

— Khaled.s.Haddad

---

## ✨ Features

- Offline parsing of pcap / pcapng with radiotap + 802.11 beacons
- **Beacon-flood detection** — one transmitter advertising many SSIDs
- **Evil-twin / impersonation detection** — one SSID from multiple BSSIDs
- Per-transmitter beacon landscape with randomized-MAC awareness
- Findings graded with MITRE ATT&CK mapping
- Synthetic capture generator (optionally from an SSID list) for lab testing
- Reports: TXT / JSON / Markdown / CSV / SARIF; interactive menu + CLI
- `--analyze` exits `3` on HIGH/CRITICAL findings (CI-friendly)

---

## ⚙️ Requirements

- **Linux**
- From source: Go 1.22 or newer (standard library only)

---

## 📥 Install / Download

**Prebuilt Linux x86-64 binary** — download `OBeaconFlood` from the
[v1.0 release](https://github.com/owlsecx/OBeaconFlood/releases/tag/v1.0):

```bash
chmod +x OBeaconFlood
./OBeaconFlood
```

**From source:**

```bash
git clone https://github.com/owlsecx/OBeaconFlood.git
cd OBeaconFlood
go build -o OBeaconFlood .
./OBeaconFlood
```

---

## 🚀 Usage

```bash
OBeaconFlood                              # interactive menu
OBeaconFlood --demo
OBeaconFlood --generate --out lab.pcap --ssids ssids.txt
OBeaconFlood --analyze capture.pcap --json
OBeaconFlood --analyze capture.pcap --save report.sarif
```

---

## 🗂️ Project layout

A single Go module (`package main`), standard library only:

```
app.go
banner.go
cli.go
config.go
doc.go
format.go
help.go
input.go
main.go
modules.go
pcap.go
settings.go
ui.go
```

---

## 🔍 Transparency

OBeaconFlood is fully open source: the complete code is in this repository, so you can read
exactly what it does. **No telemetry, no analytics, no licence check-in.** It uses
only the Go standard library. Verify it yourself — read the source.

Release signing, GPL compliance and vulnerability reporting:
[**TRUST.md**](https://github.com/owlsecx/owl-os/blob/main/TRUST.md)

---

## 🤝 Feedback

Found a bug or have an idea? Open an
[issue](https://github.com/owlsecx/OBeaconFlood/issues). Pull requests are welcome.

---

## 📦 Part of OwlSec Toolkit

OBeaconFlood is part of the **OwlSec Toolkit**: 275+ original security and privacy tools,
shipped in [Owl OS](https://github.com/owlsecx/owl-os).

🔗 [owlsec.org](https://owlsec.org)

---

## ©️ License

© 2026 Khaled.s.Haddad / Owlsec LLC

Released under the [GNU General Public License v3.0](LICENSE).
