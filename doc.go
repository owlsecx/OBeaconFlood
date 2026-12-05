// OBeaconFlood — offline 802.11 beacon-flood & evil-twin analyzer.
//
// Parses a captured 802.11 capture (pcap/pcapng with radiotap) you already
// collected, reconstructs the beacon landscape, and detects rogue SSID floods
// and SSID impersonation / evil-twin access points. It reads captures only — it
// never transmits, injects or touches a radio, and makes no network calls.
//
// Author  : khaled.s.haddad
// Website : owlsec.org
// License : GPL-3.0
// Go      : 1.21+ (standard library only)
package main
