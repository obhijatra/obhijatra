<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0011 Live sessions are part of the server, over server-sent updates

26 December 2026. Accepted.

**Decision.** Polls, quizzes, ideas and audience questions are built into the server. Participants join with a code, link or QR code in any browser, without an app or account. Answers are sent as ordinary, repeatable requests with an ID, so a lost reply never counts twice. Updates come back over one server-sent event stream, with short polling when a network blocks it. The server's clock decides quiz timing. A field office can run a session on its own server over local Wi-Fi with no internet.

**Why.** Server-sent events are plain HTTP: they pass proxies, reconnect by themselves, cost little battery, and need no extra library. Sending answers as normal requests means the same offline queue and retry rules as everything else.

**Turned down.** WebSockets (a second protocol to secure, and no benefit when updates flow one way); a separate real-time service (another program to run).
