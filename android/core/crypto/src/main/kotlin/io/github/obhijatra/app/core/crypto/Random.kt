// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.security.SecureRandom
import java.util.UUID

private val random = SecureRandom()

fun randomBytes(size: Int): ByteArray = ByteArray(size).also(random::nextBytes)

/** A random UUID, version 4. */
fun uuid(): String = UUID.randomUUID().toString()

/** 128 random bits as text, used once. */
fun token(): String = base64url(randomBytes(16))
