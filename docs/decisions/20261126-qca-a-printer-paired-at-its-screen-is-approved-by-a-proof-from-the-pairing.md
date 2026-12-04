---
title: "ADR-20261126-qca: a printer paired at its screen is approved by a proof from the pairing"
description: "The server runs the firmware's PrusaPair1 pairing with a printer on the local network, and a person compares the six-digit code on both screens. The printer's next registration is approved with no second step when it carries a proof only the two ends of the key exchange can compute, within two minutes of the yes, and once."
date: 2026-11-26
status: proposed
supersedes: []
amends: []
tags:
  - adr
  - devices
  - security
---
# ADR-20261126-qca: a printer paired at its screen is approved by a proof from the pairing

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md)

A person adds a printer by typing its address into this server's page, or by
picking one the server hears on the network. The server runs the firmware's
PrusaPair1 pairing with the printer's local API. Both sides send an ephemeral
P-256 key, and the printer commits to its nonce before it sees the server's.
Both then compute a transcript of the exchange. The transcript binds the name, the
server address the printer will store and, for a server with its own
authority, the hash of that authority. Both sides show six digits from the
transcript. The person compares them and presses yes on the printer.

The printer then stores this server's address and installs the authority when
it was sent one. It registers over the xBuddy wire, with the same
`POST /p/register` as when a person chooses Add Printer to Connect. For two minutes after
the yes that registration carries `Pairing-Proof: hex(HMAC(connect_key,
fingerprint))`, where `connect_key` is derived from the transcript and the
ECDH secret. This record says which registration a pairing approves without a
person typing its code.

## rules

1. The server runs the pairing, never the browser. It dials only a private,
   link-local or RFC 6598 shared address, checked after the name is resolved.
   It follows no redirect and reads no proxy from the environment.
2. The server checks the printer's commitment before it computes a code. A
   nonce that does not open it ends the pairing as `tampered`, shows no code,
   and ends the pairing on the printer. So does an authority the printer hashed
   to another value than the request named.
3. The server sends its own authority only to a printer that dials with TLS,
   and only when it has one: the file `core.frontend.printer_custom_ca` serves.
   It uploads it after the printer's key and before its own nonce.
4. A registration belongs to a pairing only when all of these hold:
   - its `Pairing-Proof` equals `hex(HMAC(connect_key, fingerprint))` for the
     pairing's key and the registration's own fingerprint, compared in
     constant time
   - the pairing is open: the person who started it did not withdraw it, and
     it did not end
   - no earlier registration was matched to the same pairing
5. A matching proof is the yes. The firmware sends it only after the person
   pressed yes, and only the printer holds the other half of the key. So a
   registration whose proof matches while the server's poll has not yet heard
   the yes is approved at once, and the printer's first poll of
   `GET /p/register` gets its token.
6. A pairing approves a registration for two minutes after the yes. After that
   the registration waits for a person, as one without a pairing does.
7. A pairing waits 75 seconds for the person at the printer. Firmware closes
   its question 60 seconds after the request.
8. The approval goes through the operator's approval surface, as the person
   who started the pairing. The device is bound and owned as if that person had
   typed the code, and the same event is published.
9. A registration with no proof, or with one no open pairing gave, is never
   approved by the pairing service, in any admission mode.
10. The private key is dropped once the shared secret is derived, and the
    connect key once the pairing ends. Neither is stored or logged.
11. Pairing a printer takes `admit_device` on the driver resource kind, the
    permission approving a registration takes.
12. A pairing lives in the memory of one process. A restart ends it, and the
    printer's registration then waits for a person.
13. At most eight pairings are open at once, and one per printer address.

## enforcement

| rule | gate |
|---|---|
| 1 | `TestTheClientDialsOnlyTheLocalNetwork` in `internal/connector/printerpairing` |
| 2 | `TestABrokenCommitmentShowsNoCode` in `internal/connector/printerpairing` |
| 2 | `TestAnAuthorityOtherThanTheHashIsTampering` in `internal/connector/printerpairing` |
| 2, 4 | `TestTheProtocolMatchesTheFirmwaresVector` in `internal/connector/printerpairing` |
| 3 | `TestAPrinterDiallingWithTLSIsAskedToTrustThisServersAuthority` in `internal/connector/printerpairing` |
| 3 | `TestAPrinterDiallingWithoutTLSIsAskedToTrustNothing` in `internal/connector/printerpairing` |
| 3 | `TestAnAuthorityGoesBeforeTheNonce` in `internal/connector/printerpairing` |
| 4 | `TestARegistrationWithoutTheProofWaitsForAPerson` in `internal/connector/printerpairing` |
| 4 | `TestAWithdrawnPairingApprovesNothing` in `internal/connector/printerpairing` |
| 4 | `TestAPairingApprovesOneRegistration` in `internal/connector/printerpairing` |
| 4 | `TestARegistrationIsHeardWithItsProofBeforeTheCodeIsAnswered` in `internal/connector/xbuddy` |
| 5 | `TestAProofIsTheYesEvenBeforeThePollHearsIt` in `internal/connector/printerpairing` |
| 6 | `TestARegistrationAfterTheWindowWaitsForAPerson` in `internal/connector/printerpairing` |
| 7 | `TestAQuestionNobodyAnswersRunsOut` in `internal/connector/printerpairing` |
| 8 | `TestAPrinterPairedAtItsScreenJoinsWithNoSecondStep` in `internal/app` |
| 8 | `TestARegistrationWithTheProofIsApprovedByWhoeverPaired` in `internal/connector/printerpairing` |
| 9 | `TestARegistrationNoPairingLedToWaitsForAPerson` in `internal/app` |
| 10 | none. A reviewer reads `endLocked` and `confirming` in `service.go` |
| 11 | `TestNoPrinterPairingReachesACallerWhoMayNotAdmitADevice` in `internal/transport/http/httpapi` |
| 12 | none. The service has no store |
| 13 | `TestOnePrinterHasOnePairingOpen` in `internal/connector/printerpairing` |

## rejected

| option | why not |
|---|---|
| approve the registration that comes from the address the pairing reached | ARP spoofing wins the approval, and a proxy, a NAT or Docker Desktop loses it. See below |
| match by serial number alone | the serial is printed on the printer and sent in clear in every registration, so anything on the network can send it |
| a code the server makes up and the person reads off the printer | the code crosses the network in plain HTTP, so whoever reads the traffic has it |
| wait for the server's poll to hear the yes before a proof counts | the proof already says yes, so waiting only delays the printer's token |
| the browser runs the pairing | a page served over https cannot call `http://<printer>`, and a browser on another network cannot reach the printer at all |
| keep a pairing in the database | it lasts about a minute, only this process can hear the printer answer it, and its keys must not outlive it |

## Why the proof is enough

To have its own registration approved, an attacker needs `connect_key`, which
is derived from the ECDH secret and never crosses the network. Reading the
traffic does not give it. The only way to get it is to be in the middle during
the pairing itself, running one exchange with this server and another with the
printer. Then the two transcripts differ, and so do the codes the person
compares. The printer's commitment comes before it learns the other nonce, so
the attacker gets one guess in a million per attempt, and the printer's
lockouts limit the attempts. The address the registration comes from no longer
matters, so pairing works through a NAT, a reverse proxy or Docker Desktop.

## open items

- the person compares the code. A person who presses yes without looking
  accepts whatever the printer shows, as with any numeric comparison
