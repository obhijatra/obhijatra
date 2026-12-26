<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 03. The app behaves like the web app, part by part

26 December 2026

**Decision.** The store, sync, corrections and the facade of the form engine have the same parts, names and rules as the web app's device layer and engine, and use the same wording. Where the contract leaves something open, both do the same. Only what exists because of browsers (several tabs, storage that a browser may clear) has no counterpart here.

**Why.** An organisation uses both at once, for the same records. A difference between them would look like lost data. One set of test vectors, scenarios and conformance cases covers both.

**Turned down.** A shared core compiled for both: the engines differ on purpose (JavaRosa here, another one in browsers), and a bridge would cost more memory and start-up time than weak phones have to spare.
