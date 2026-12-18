// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

// Seeded trap, compiled only by CI with -Pobhijatra.trap.jdk21=engine-api, which expects the
// compile to FAIL: Math.clamp exists only from Java 21, and this module compiles against Java 17.
internal fun jdk21Trap(): Long = Math.clamp(5L, 0L, 10L)
