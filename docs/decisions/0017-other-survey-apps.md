<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0017 Other survey apps can fetch forms and send records over OpenRosa

31 December 2026. Accepted.

**Decision.** The server speaks the public OpenRosa protocol at `/openrosa`, so that ODK Collect and other apps that know it can list forms, fetch them with their files, and send records. An administrator has to switch it on. Each phone gets a user name and a long password that the server makes, for one person and one project, shown once and as a QR code that the app can scan. The password can be ended at any time and can have an end date. The app may prove it with Digest or, over HTTPS, with Basic.

**Why.** Organisations have phones and habits already, and moving them all on one day is not possible. The protocol cannot sign records, seal them, or return a receipt that proves anything. So such records carry the mark `openrosa` everywhere, the switch is off by default, and [the list of limits](../security/limits.md) says what is weaker.

**What follows.**

- End-to-end encrypted forms are not offered there. The answers would reach the server in the open.
- A record for a form or version that the server does not know is refused with a sentence that says why. The app then keeps it on the phone. Nothing is thrown away silently.
- The server has to keep what Digest needs to check a password. It is encrypted with the server's key and is useless on another server.

**Turned down.**

- *The password in the address:* it would stand in logs and in every copied address.
- *The person's own e-mail and password:* they open the whole website, and the phone keeps them.
- *Switched on for everyone:* one more door that most servers never need.
