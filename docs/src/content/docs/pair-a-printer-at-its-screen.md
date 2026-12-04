---
title: Pair a printer at its screen
description: Add a Prusa printer on your network by typing its address in the web app, checking that the printer shows the same six-digit code, and pressing Yes on the printer, with no USB drive.
audience: run
rewrite:
  describes: current
  implementedBy:
    - internal/connector/printerpairing
    - internal/app/printerpairings.go
    - packages/svelte/src/shell/add-printer
---

You can add a printer without a USB drive. You type the printer's address on
the **Add a printer** page. This server and the printer agree on a key, and
both show the same six-digit code. You check that the codes match and press
**Yes** on the printer. The printer stores this server's address and joins. On
a server with its own certificate authority, the printer also trusts that
authority, so it needs no `connect.der`. You do not type a code anywhere.

The printer needs Buddy firmware with the PrusaPair1 pairing in its local API. A printer with
older firmware is refused with a message, and the page still offers the
settings file. See [Printer configuration](printer-configuration.md) for that
way.

## What you need

| what | why |
|---|---|
| the printer's IP address | the printer shows it under **Settings**, **Network** |
| the printer and this server on one local network | this server sends the request to the printer, so it has to reach it |
| the printer idle, with no dialog on its screen | a printer that prints or shows a dialog answers that it is busy |
| a person at the printer | only a press of **Yes** on the printer lets it pair |
| the `admit_device` permission | pairing a printer admits it to this server |

## Pair the printer

1. Open **Printers**, then **Add a printer**.
2. Check the server address under **The printer will connect to**. It is the
   address the settings file would carry. Change it when the printer reaches
   this server at another address.
3. Under **Printers on this network**, find the printer and choose **Pair**.
   Type part of its name or IP address in the search box to narrow the list.
4. A printer that is not listed is added under **Add by IP address**. Type its
   address, for example `192.168.1.20`, and choose **Ask the printer**. Add a
   port, such as `192.168.1.20:8080`, when the printer's web page is not on
   port 80.
5. The page says it is agreeing on a code with the printer, which takes a few
   seconds. Then it shows six digits, such as `629 603`. Go to the printer. It
   shows the question, this server's address and six digits. Press **Yes**
   only when they are the same as on the page. When they differ, press
   **Cancel**: something between this server and the printer is changing the
   exchange.

The printer registers with this server at once. The page moves to **Printer
connected** when the printer has joined.

## Which printers the list shows

The list shows the printers that announce themselves on the local network
over mDNS, the protocol a slicer uses to find printers. This server reads that
list every 15 seconds.

A Buddy printer announces its name, its address and its port, and nothing
else. It announces no serial number and no model. So the list shows the model
only when the printer still has the name the firmware gives a new printer,
such as `prusa-xl`.

The list leaves out a printer that connects to this server from the same
address, or that last connected from it. It also leaves out another Prusa
Connect server. A printer that waits for approval is still listed, because its
registration carries no address to compare.

A printer is not listed when this server runs in a container on a bridge
network, because mDNS does not cross the bridge. Add it by its IP address.

## What happens after Yes

When you press **Yes**, the printer stores this server's host, port and TLS
setting. The first-run wizard makes certificates signed by this server's own
authority. When the printer connects with TLS to such a server, it installs
that authority as well and turns on its custom certificate.
The page says so under the code. The printer then registers over the printer
connection, as it does when you choose **Add Printer to Connect** in its menu.

For two minutes the registration carries a proof that only this server and the
printer can compute from the key they agreed on. This server approves the
registration without asking you again when the proof matches, and only for
one registration. A registration without a matching proof waits on the **Add
a printer** page for you to approve its code, as any other registration does.
The proof does not depend on the address the printer connects from, so this
works behind a reverse proxy, a NAT or Docker Desktop too.
[ADR-20261126-qca](../../../decisions/20261126-qca-a-printer-paired-at-its-screen-is-approved-by-a-proof-from-the-pairing.md)
has the rules.

## Messages the page can show

| message | what to do |
|---|---|
| The printer is printing or shows another dialog | wait until the printer is idle and its screen is clear, then try again |
| The printer is already pairing with somebody | answer or cancel the question on the printer, or wait a minute |
| Someone may be interfering with the pairing | check the network, then try again or use the settings file. The page shows no code |
| The printer takes no pairing request for a while | wait the time the page gives, at most five minutes |
| Pairing is off on the printer until it restarts | two cancels in a row turned it off. Restart the printer |
| The printer's firmware cannot pair | update the firmware, or use the settings file |
| The printer refused the pairing request | the server address is the usual cause. Use this server's IP address |
| This server got no answer from the printer | check the address on the printer's network screen |
| This server pairs only with a printer on the local network | type a private address such as `192.168.1.20` |

A printer locks pairing for five minutes after a cancel, after a question
nobody answered, and after three requests in five minutes.

## Server address

A pairing takes a server address of at most 20 letters, digits, dots and
hyphens. The page warns you about a longer one, and the printer refuses it.
Use this server's IP address instead.

With TLS, the printer checks the address against the DNS names in this
server's certificate, as it does with the settings file. Its TLS library
matches DNS names only, so an IP address has to be in the certificate as a DNS
name too. The certificates the first-run wizard and `make certificate-prusa`
make carry both. See [Custom certificates](certificates.md).

## When the printer joins but waits for approval

Sometimes the printer registers, but its code still waits on the **Add a
printer** page. This happens when the registration came more than two minutes
after the **Yes**, or when this server restarted during the pairing. Approve
the code on the page. The printer shows the same code on its screen.
