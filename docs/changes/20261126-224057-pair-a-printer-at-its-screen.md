### Added

- `POST /api/v1/printer-pairings` pairs a printer over the firmware's PrusaPair1 protocol, and approves its registration once a person compares the six-digit code and presses yes on it. A printer that connects with TLS also gets this server's own certificate authority, so it needs no `connect.der`.
- The Add a printer page can pair a printer at its own screen. You type the printer's address, check that the printer shows the same six digits as the page, and press Yes on the printer. An exchange somebody tampered with shows no code and a warning instead.
- The Add a printer page lists the printers heard on the local network that are not on this server yet, to pair one. A search narrows the list by name or IP address, and a printer that is not listed is added by its IP address.
