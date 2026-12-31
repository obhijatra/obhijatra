<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 01. Everything that protects or moves data is plain Kotlin

26 December 2026

**Decision.** Signing, sealing, the PIN, the store, sync, corrections and the form engine are plain Kotlin modules without any Android class. What only a phone can give is behind four interfaces in `sync/device/…/phone`: `Databases`, `PhoneKeys`, `Http`, `Network`. `sync/android` and `core/network` implement them.

**Why.** Faults in this code lose people's work, and they show only when a connection breaks or an app dies at the wrong moment. Such moments can be played through by the thousand on a computer, with a clock that tests turn, and hardly at all on an emulator. The same code is checked against the published test vectors and against the real server.

**Turned down.** Android libraries for storage and sync (Room, DataStore, a sync adapter) inside this code: every test would need an emulator or a simulation of Android.

**Price.** Java methods that newer Android versions have and Android 10 lacks compile without complaint in a plain module. Android's Lint therefore checks these modules together with the app (`checkDependencies`).
