<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0001 Android, web and iPhone go ahead together

26 December 2026. Accepted.

**Decision.** Build the server, the web apps and the Android app side by side. Android stays a native Kotlin app. iPhone and iPad use the web collection app, installed to the Home Screen; a native iPhone app follows when a paid Apple developer account exists.

**Why.** The owner asked on 26 December 2026 for Android, iOS and web. This ends the pause of 16 December 2026. The server and web app also give Android something real to sync with and test against.

**Turned down.**
- *One cross-platform app for all three:* the Android form engine (JavaRosa) and the browser engine are both ODK's own and both proven. A third engine would have to be written and kept in step.
- *Android first, the rest later:* the web app shares its protocol, wording and design with Android, so building them together finds mistakes in the contracts early.

**Limits to be honest about.** A Home Screen web app cannot send in the background on iPhone, and iOS may clear its storage if it is not used for a long time and not installed. The app says so and asks for persistent storage.
