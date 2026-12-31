<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 04. No framework for navigation, dependency injection or databases

26 December 2026

**Decision.** One activity. A small list of screens in `app` is the whole navigation. One class builds the objects that live as long as the app. SQL is written by hand in one place.

**Why.** The app has some thirty screens and a dozen long-lived objects. A framework for either would be larger than what it replaces, cost start-up time on weak phones, and change its rules every few years; this app has to last. After the system has ended the app, the person starts at the PIN again and finds their draft, so there is little state to restore.

**Turned down.** Navigation Compose, Hilt, Koin, Room.
