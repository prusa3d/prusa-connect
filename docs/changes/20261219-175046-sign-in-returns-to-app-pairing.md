### Fixed
- A sign-in through an OpenID Connect issuer that starts on the app pairing page returns to that page, also when another browser finishes it. `GET /api/v1/auth/login` takes the page as `next` and keeps only the pairing page with a code.
