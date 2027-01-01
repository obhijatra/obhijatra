<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Decisions about the Android app

Short records of what was decided, why, and what was turned down. The larger decisions for the whole product are in [`docs/decisions/`](../../../docs/decisions).

| No.                                    | Decision                                                      |
| -------------------------------------- | ------------------------------------------------------------- |
| [01](01-plain-kotlin-core.md)          | Everything that protects or moves data is plain Kotlin         |
| [02](02-two-layers-of-encryption.md)   | The file and the values in it are encrypted with different keys |
| [03](03-same-behaviour-as-the-web.md)  | The app behaves like the web app, part by part                 |
| [04](04-no-frameworks.md)              | No framework for navigation, dependency injection or databases |
| [05](05-wording-as-icu-messages.md)    | The wording stays ICU messages on the phone                    |
| [06](06-what-the-build-refuses.md)     | The build refuses calls and permissions that nobody has reviewed |
| [07](07-a-server-with-its-own-certificate.md) | The app believes the authority that a server in an office has named itself |
