<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0007 Cookie sessions for staff, signed requests for devices

26 December 2026. Accepted.

**Decision.**
- **Staff** sign in to the website with e-mail and password, plus a six-digit code (TOTP) or passkey. A server can require the second step for everyone or for managers. The session is a random 256-bit value in an `HttpOnly`, `SameSite=Strict` cookie; only its hash is stored.
- **Collectors** do not need a password. The administrator makes a single-use code, shown as a QR code, link or short text. The device creates its own keys, trades the code for an account and from then on signs every request, including its body, with a key that cannot be copied out. There is no token.
- **On the device** a PIN unlocks the encrypted store. The server never sees the PIN.
- **"Managers"**, in the setting that says who must use a second step, are all people who hold a *sensitive* capability anywhere, also in a single project: those marked in `server/internal/authz/catalogue.go` because they show or destroy data or change who has access. Until such a person has added the second step they can use only the routes about their own account. They cannot see projects or connect a device, and nobody else can make a device code for them. People who only fill in forms are the exception for device codes, also when the setting says "everyone": many of them have no password, and without one there is no second step to add.
- **The password is asked for again**, when it was last entered more than ten minutes ago, before anything that gives access, lowers protection or removes what nobody can bring back: links, device codes, roles, people, settings, the second step, the encryption of a form, orders to devices, deleting a form or a list, and deleting records for good. Cutting a device off does not wait for it, since a stolen phone has to be stopped at once.
- **Wrong passwords.** Ten in a row lock the account for 15 minutes for everybody, and that never grows: otherwise a stranger who knows an address could keep its owner out. Longer waits, 30 minutes and then an hour, count per account and network (the /64 for IPv6). They stop growing there, because a whole office or mobile network can share one address, and its other people would wait too. Addresses that nobody has get the same answers.
- **The way back in** for an owner who is locked out is `obhijatra reset-link <e-mail>` on the server's own machine. The link leaves the second step on. If the phone and the recovery codes are both lost, the option `--without-second-step` switches it off in the same step, as `system` in the audit log. Nothing on the website does that for an only owner, so a second owner is advisable. `obhijatra add-person` makes one there, also by giving an existing person that role. Set-up is offered only while nobody has ever had an account.
- **API keys** belong to a person, carry at most that person's rights, can be limited further, and expire.

**Why.** A stolen cookie should be worth as little as possible, a device should have nothing worth stealing, and field staff should not type passwords on small keyboards. Signing the body also means a proxy that opens TLS cannot change a request.

**Turned down.** JSON Web Tokens as staff sessions (cannot be revoked at once); short-lived access tokens with DPoP (RFC 9449) for devices (once every request is signed, the token adds a round trip and nothing else); long-lived bearer tokens in QR codes (anyone who photographs the code keeps access).
