// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.isCode

// What a request that did not work says about the next ones (contracts/osp-v1.md, section 8, "Waiting after a
// failure").

private const val TOO_SLOW = 408
private const val TOO_LARGE = 413
private const val GATEWAY_TOO_SLOW = 504

/** The server has too much of this device that is not complete yet. It says so of one package at a time. */
private const val TOO_MANY_OPEN = "too_many_open"

/** The connection broke, or the server or something on the way lost patience. Less may get through. */
internal val DeviceError.isTooSlow: Boolean
    get() = isCode(Code.NO_CONNECTION) || facts.status == TOO_SLOW || facts.status == GATEWAY_TOO_SLOW

/**
 * A proxy such as nginx takes no more than 1 MiB unless it is told to. In the server's own words the same status is
 * about the file, however small its pieces are.
 */
internal val DeviceError.isTooLargeOnTheWay: Boolean
    get() = isCode(Code.SERVER_ERROR) && facts.status == TOO_LARGE

/** A fault inside the server, or of something in front of it. */
internal val DeviceError.isServerBroken: Boolean
    get() = isCode(Code.SERVER_ERROR) && (facts.status ?: 0) >= 500

/** The server cannot take in records now. What else it has to say may still come through. */
internal val DeviceError.takesNone: Boolean get() = isCode(Code.BUSY) || isServerBroken

/** True for refusals that concern this one request, not the device or the connection. */
internal val DeviceError.concernsRequest: Boolean
    get() = when (code) {
        Code.REFUSED -> true
        Code.BUSY -> facts.reason == TOO_MANY_OPEN
        else -> isCode(Code.SERVER_ERROR) && facts.status in 400..499
    }
