<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0007 Cookie sessions for staff, signed requests for devices

26 December 2026. Accepted.

**Decision.**
- **Staff** sign in to the website with e-mail and password, plus a six-digit code (TOTP) or passkey. A server can require the second step for everyone or for administrators. The session is a random 256-bit value in an `HttpOnly`, `SameSite=Strict` cookie; only its hash is stored.
- **Collectors** do not need a password. The administrator makes a single-use code, shown as a QR code, link or short text. The device creates its own keys, trades the code for an account and from then on signs every request, including its body, with a key that cannot be copied out. There is no token.
- **On the device** a PIN unlocks the encrypted store. The server never sees the PIN.
- **API keys** belong to a person, carry at most that person's rights, can be limited further, and expire.

**Why.** A stolen cookie should be worth as little as possible, a device should have nothing worth stealing, and field staff should not type passwords on small keyboards. Signing the body also means a proxy that opens TLS cannot change a request.

**Turned down.** JSON Web Tokens as staff sessions (cannot be revoked at once); short-lived access tokens with DPoP (RFC 9449) for devices (once every request is signed, the token adds a round trip and nothing else); long-lived bearer tokens in QR codes (anyone who photographs the code keeps access).
