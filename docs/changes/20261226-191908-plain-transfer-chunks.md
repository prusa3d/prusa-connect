### Changed

- A printer that connects without TLS and without a proxy now gets a file in chunks of 4083 bytes, where it got 1011. If a proxy that adds no forwarding header, such as a TCP proxy, encrypts the connection to your printers, set the xBuddy option `chunk_write_ceiling: 1011`.
