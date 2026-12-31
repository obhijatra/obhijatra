// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.MemoryKey
import io.github.obhijatra.app.core.crypto.StretchCost
import io.github.obhijatra.app.core.crypto.randomBytes
import io.github.obhijatra.app.core.crypto.stretch
import io.github.obhijatra.app.core.crypto.unwrapDataKey
import io.github.obhijatra.app.core.crypto.wrapDataKey
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_UNAVAILABLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_TOO_SHORT
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_TOO_SIMPLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_WAIT
import io.github.obhijatra.app.sync.device.DeviceError.Code.WRONG_PIN
import io.github.obhijatra.app.sync.device.ErrorFacts
import java.text.Normalizer
import kotlin.math.abs
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

const val MOST_WRONG_PINS = 10

private const val SALT = 16
private const val SECOND = 1000L
private const val MINUTE = 60 * SECOND

/** How long to wait after the first, second, … wrong PIN in a row. */
private val waits =
    listOf(0, 0, 0, 30 * SECOND, MINUTE, 5 * MINUTE, 15 * MINUTE, 30 * MINUTE, 60 * MINUTE)

/** Reads a PIN as typed: Bangla digits and full-width digits count as the same digits. */
fun normalisePin(pin: String): String = Normalizer.normalize(pin, Normalizer.Form.NFKC).trim()
    .map { if (it in '\u09e6'..'\u09ef') '0' + (it - '\u09e6') else it }
    .joinToString("")

/** Says what is wrong with a new PIN, or null. */
fun pinProblem(pin: String, least: Int): DeviceError.Code? {
    val chars = normalisePin(pin).codePoints().toArray().asList()
    if (chars.size < least) return PIN_TOO_SHORT
    val steps = chars.zipWithNext { a, b -> b - a }.toSet()
    // 111111, 123456, 987654
    return if (steps.size == 1 && abs(steps.single()) <= 1) PIN_TOO_SIMPLE else null
}

/** Never weaker than this; see [chooseCost]. */
private val leastCost = StretchCost(memory = 19_456, passes = 2, lanes = 1)
private const val MOST_PASSES = 10
private const val WANTED_MS = 500

/**
 * Chooses how slow the PIN check is: about half a second on this phone, and never below the floor. Takes a
 * second or two. The faster of two measurements counts, because the first one also warms the code up.
 */
fun chooseCost(): StretchCost = costFor(
    (1..2).minOf {
        val start = System.nanoTime()
        stretch("000000", randomBytes(SALT), leastCost).fill(0)
        (System.nanoTime() - start) / 1_000_000
    }
)

/** The cost for a phone that needs so many milliseconds for the least one. */
internal fun costFor(ms: Long): StretchCost {
    val passes = leastCost.passes * WANTED_MS / ms.coerceAtLeast(1)
    return leastCost.copy(passes = passes.coerceIn(leastCost.passes.toLong(), MOST_PASSES.toLong()).toInt())
}

/**
 * How a PIN opens a store (contracts/crypto-v1.md, section 4). The phone's part of it is a key called
 * "<person>/pin" in the key store: neither the PIN alone nor a copy of the files opens anything.
 */
internal class Pins(private val registry: Registry) {
    private val phone get() = registry.phone

    /** One try at a time, so that what is taken back is that try, and no other sees it as used up meanwhile. */
    private val trying = Mutex()

    /** Makes the lock of a new store: a new data key, which only this PIN on this phone opens. */
    suspend fun newLock(person: String, pin: String, cost: StretchCost): Wrapping = registry.off {
        phone.keys.createFactor(factorOf(person))
        val key = MemoryKey.random()
        wrap(key, person, pin, cost).also { key.destroy() }
    }

    /** Wraps a key that is known already with another PIN. */
    fun wrap(key: MemoryKey, person: String, pin: String, cost: StretchCost): Wrapping {
        val salt = randomBytes(SALT)
        val box =
            withSecrets(person, pin, salt, cost) { secret, answer -> wrapDataKey(key, person, secret, answer, salt) }
        return Wrapping(salt, cost, box)
    }

    /**
     * Tries a PIN. The try is counted before the PIN is checked, so making the app end at the right moment does
     * not give a free guess. For the same reason nobody can cancel it half-way. It is taken back only if this phone
     * could not work out the PIN at all.
     */
    suspend fun open(person: String, pin: String): MemoryKey = trying.withLock {
        withContext(NonCancellable) { registry.off { check(person, pin) } }
    }

    private suspend fun check(person: String, pin: String): MemoryKey {
        val (before, counted) = countTry(person)
        val key = try {
            val (salt, cost, box) = counted.wrapping?.let { Triple(it.salt, it.cost, it.box) }
                ?: throw DeviceError(NOT_FOUND)
            withSecrets(person, pin, salt, cost) { secret, answer -> unwrapDataKey(box, person, secret, answer, salt) }
        } catch (e: Throwable) {
            // The key store failed, or the memory did not suffice. Nobody learnt anything about the PIN, and a
            // phone with such a fault must not lock the store for good. A count that has begun meanwhile does not
            // have this try in it.
            registry.change(person) { if (it.isCountedAs(counted)) it.countedAs(before) else it }
            throw e
        }
        if (key == null) {
            if (counted.wrongPins >= MOST_WRONG_PINS) throw DeviceError(PIN_LOCKED)
            val waitMs = waitLeft(registry.person(person))
            throw DeviceError(WRONG_PIN, ErrorFacts(waitMs = waitMs, triesLeft = MOST_WRONG_PINS - counted.wrongPins))
        }
        registry.change(person) { it.copy(wrongPins = 0, lastWrongAt = 0, lastWrongElapsed = 0) }
        return key
    }

    /** Returns the row as it was before this try, and with it. */
    private suspend fun countTry(person: String): Pair<PersonRow, PersonRow> {
        val now = phone.now()
        val elapsed = phone.elapsed()
        val (before, counted, waitMs) = registry.db.write { tx ->
            val row = Tables.people.get(tx, person) ?: throw DeviceError(NOT_FOUND)
            if (isPinLocked(row)) throw DeviceError(PIN_LOCKED)
            val waitMs = waitLeft(row, now, elapsed)
            val next = when {
                waitMs == 0L -> row.copy(wrongPins = row.wrongPins + 1, lastWrongAt = now, lastWrongElapsed = elapsed)

                // From here on the wait does not depend on the clock any more, wherever it is moved. If it was
                // moved back since, the wait starts again from now, instead of until the clock catches up.
                else -> row.copy(
                    lastWrongAt = minOf(now, row.lastWrongAt),
                    lastWrongElapsed = elapsed - (waitOf(row) - waitMs)
                )
            }
            Tables.people.put(tx, next)
            Triple(row, next, waitMs)
        }
        if (waitMs > 0) throw DeviceError(PIN_WAIT, ErrorFacts(waitMs = waitMs))
        return before to counted
    }

    /** Milliseconds until the next try is allowed. */
    fun waitLeft(row: PersonRow): Long = waitLeft(row, phone.now(), phone.elapsed())

    private fun waitLeft(row: PersonRow, now: Long, elapsed: Long): Long {
        // After a restart of the phone the time since then is unknown, and only the clock can tell.
        val sameRun = elapsed >= row.lastWrongElapsed
        val passed = if (sameRun) elapsed - row.lastWrongElapsed else maxOf(0, now - row.lastWrongAt)
        return maxOf(0, waitOf(row) - passed)
    }

    private fun waitOf(row: PersonRow): Long =
        if (row.wrongPins == 0) 0 else waits[minOf(row.wrongPins, waits.size) - 1]

    private fun PersonRow.countedAs(before: PersonRow) = copy(
        wrongPins = before.wrongPins,
        lastWrongAt = before.lastWrongAt,
        lastWrongElapsed = before.lastWrongElapsed
    )

    private fun PersonRow.isCountedAs(other: PersonRow) = wrongPins == other.wrongPins &&
        lastWrongAt == other.lastWrongAt && lastWrongElapsed == other.lastWrongElapsed

    private inline fun <T> withSecrets(
        person: String,
        pin: String,
        salt: ByteArray,
        cost: StretchCost,
        use: (secret: ByteArray, answer: ByteArray) -> T
    ): T {
        val secret = stretch(normalisePin(pin), salt, cost)
        val answer = phone.keys.factor(factorOf(person), secret)
        return try {
            use(secret, answer ?: throw DeviceError(KEYS_UNAVAILABLE))
        } finally {
            secret.fill(0)
            answer?.fill(0)
        }
    }

    companion object {
        /** The name of the phone's part of a person's PIN in its key store. */
        fun factorOf(person: String) = "$person/pin"

        /** After so many wrong PINs the store is locked for good. Finished records are still sent. */
        fun isPinLocked(row: PersonRow): Boolean = row.wrongPins >= MOST_WRONG_PINS

        /** How many are left after wrong ones; null when there was none, or none is left. */
        fun triesLeft(row: PersonRow): Int? =
            if (row.wrongPins == 0 || isPinLocked(row)) null else MOST_WRONG_PINS - row.wrongPins
    }
}
