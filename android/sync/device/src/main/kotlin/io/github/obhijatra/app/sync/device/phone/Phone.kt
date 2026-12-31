// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

/**
 * What the data layer needs from the phone it runs on. The app brings the real one (sync/android); tests
 * bring their own, so that time, the network and faults can be played through quickly and in any order.
 *
 * Waiting is done with coroutines' own delay, so a test's virtual clock moves it.
 */
interface Phone {
    val databases: Databases
    val keys: PhoneKeys
    val http: Http
    val network: Network

    /** The phone's clock, in milliseconds since 1970. It may be wrong. */
    fun now(): Long

    /** Milliseconds from any starting point, not disturbed when the clock is set. */
    fun elapsed(): Long

    /** 0 to 1, for spreading retries. Never used for secrets. */
    fun random(): Double

    /** Bytes that can still be stored. */
    fun freeSpace(): Long
}
