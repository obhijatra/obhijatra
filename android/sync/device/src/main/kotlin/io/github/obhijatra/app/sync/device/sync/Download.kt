// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FILE_DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NO_CONNECTION
import io.github.obhijatra.app.sync.device.DeviceError.Code.REFUSED
import io.github.obhijatra.app.sync.device.DeviceError.Code.SERVER_ERROR
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.isOwnFault
import io.github.obhijatra.app.sync.device.vault.LIBRARY
import io.github.obhijatra.app.sync.device.vault.Label
import io.github.obhijatra.app.sync.device.vault.NeededFile
import io.github.obhijatra.app.sync.device.vault.PIECE
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import java.io.ByteArrayOutputStream
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/** What sending and fetching share during one exchange with the server. */
internal class Exchange(
    val vault: Vault,
    val client: Client,
    val pace: Pace,
    /** Told whenever something has arrived, here or on the server, that was not there before. */
    val progress: () -> Unit,
    /** Asked before every piece: the network, or the rule about it, may change in the middle of a file. */
    val conditions: suspend () -> Conditions,
    /** Stores what has been learned about sizes. */
    private val noteSizes: suspend () -> Unit
) {
    /** Does [work], which sends this [request]. One that takes too long is noted meanwhile; see [Pace]. */
    suspend fun <T> watch(request: Pace.UnderWay, work: suspend () -> T): T = coroutineScope {
        val timer = launch {
            delay(DRAGS_AFTER_MS)
            request.drags()
            noteSizes()
        }
        try {
            work()
        } finally {
            timer.cancel()
            request.ended(isBrokenOff = !isActive)
        }
    }
}

/** Files that were refused or arrived damaged, by hash. What is known about them is forgotten with the app. */
internal class Troubled {
    private class Trouble(val failures: Int, val nextAt: Long)

    private val files = HashMap<String, Trouble>()

    fun isDue(sha256: String, elapsed: Long): Boolean = files[sha256]?.let { it.nextAt <= elapsed } ?: true

    /** Notes one more failure and says how many there were in a row, which [begins] with this one after progress. */
    fun add(sha256: String, elapsed: Long, random: Double, begins: Boolean): Int {
        val failures = if (begins) 1 else (files[sha256]?.failures ?: 0) + 1
        files[sha256] = Trouble(failures, elapsed + waitAfter(failures, random))
        return failures
    }

    fun clear() = files.clear()
}

internal class DownloadOutcome {
    var trickling = false

    /** The server does not have a file any more. A pull will tell what took its place. */
    var outdated = false
    var error: DeviceError? = null
}

private enum class End { DONE, TRICKLING, NOT_ALLOWED }

/**
 * Fetches the files that forms need, small ones first. A file is one download however many forms use it, and goes on
 * where it stopped.
 */
internal suspend fun download(x: Exchange, troubled: Troubled): DownloadOutcome {
    val out = DownloadOutcome()
    val phone = x.vault.phone
    for (file in x.vault.library.missingFiles()) {
        if (!troubled.isDue(file.sha256, phone.elapsed())) continue
        var isFurther = false
        val progress = {
            isFurther = true
            x.progress()
        }
        try {
            when (fetchFile(x, file, progress)) {
                End.DONE -> x.vault.changed(Topic.FORMS)

                End.TRICKLING -> {
                    out.trickling = true
                    break
                }

                // Larger files are not allowed either.
                End.NOT_ALLOWED -> break
            }
        } catch (e: DeviceError) {
            // A file that the server will not give, that arrives damaged or that does not fit must not hold up the
            // others, nor the records that are still to be sent.
            if (!e.isOwnFault && !e.isCode(REFUSED, FILE_DAMAGED, SERVER_ERROR)) throw e
            out.error = e
            // What is here of it cannot be gone on with.
            if (e.isCode(DAMAGED)) ifRoom { x.vault.files.remove(listOf(x.vault.files.idFor(file.sha256))) }
            // That more of it came does not count when all of it has to come again.
            val begins = isFurther && !e.isCode(DAMAGED, FILE_DAMAGED)
            val failures = troubled.add(file.sha256, phone.elapsed(), phone.random(), begins)
            if (e.facts.status == 404 && failures == 1) out.outdated = true
            // The server itself may be in trouble. The other files have their turn next time. When this one does not
            // fit, the others are larger.
            if (e.isCode(SERVER_ERROR, STORAGE_FULL)) break
        }
    }
    return out
}

private suspend fun fetchFile(x: Exchange, file: NeededFile, progress: () -> Unit): End {
    val files = x.vault.files
    val id = files.idFor(file.sha256)
    var have = files.row(id)?.takeIf { it.size == file.size }?.have ?: run {
        x.vault.ensureRoom(file.size)
        files.begin(id, LIBRARY, Label(file.name, file.type), file.size)
        if (file.size == 0L) files.append(id, ByteArray(0)) else 0L
    }
    while (have < file.size) {
        val leave = allowed(cargoOf(file.size), x.conditions())
        if (leave == Leave.NO) return End.NOT_ALLOWED
        if (leave == Leave.TRICKLE) {
            if (x.pace.trickleWait > 0) return End.TRICKLING
            x.pace.trickle(Way.DOWN)
        }
        val length = minOf(file.size - have, if (leave == Leave.TRICKLE) x.pace.trickle else x.pace.chunk)
        have = fetchPart(x, id, file, have, length, progress)
        if (leave == Leave.TRICKLE && have < file.size) return End.TRICKLING
    }
    if (!files.accept(id, file.sha256)) throw DeviceError(FILE_DAMAGED)
    return End.DONE
}

/** Fetches some bytes and stores what arrives, even if the connection breaks half-way. */
private suspend fun fetchPart(
    x: Exchange,
    id: String,
    file: NeededFile,
    from: Long,
    length: Long,
    progress: () -> Unit
): Long {
    val range = mapOf("Range" to "bytes=$from-${from + length - 1}")
    val underWay = x.pace.begin(length)
    try {
        return x.watch(underWay) {
            x.client.send(Request("GET", "/osp/v1/blobs/${file.sha256}", headers = range)) { answer ->
                store(x, id, file, from, answer, progress).also { have ->
                    if (have == from) throw DeviceError(REFUSED, ErrorFacts(status = answer.status))
                    // Less than was asked for shows nothing.
                    if (have - from >= length) underWay.passed()
                }
            }
        }
    } catch (e: DeviceError) {
        underWay.failed(e)
        throw e
    }
}

/** Stores what an answer brings of a file from this place on. Returns how much of the file is here then. */
private suspend fun store(
    x: Exchange,
    id: String,
    file: NeededFile,
    from: Long,
    answer: Answer,
    progress: () -> Unit
): Long {
    // A server or proxy may ignore the range and send the file from its beginning.
    var skip = if (answer.status == 206) 0L else from
    var have = from
    val waiting = ByteArrayOutputStream()

    suspend fun store() {
        if (waiting.size() == 0) return
        have = x.vault.files.append(id, waiting.toByteArray())
        waiting.reset()
        progress()
    }
    try {
        answer.pieces { piece ->
            val passed = minOf(skip, piece.size.toLong()).toInt()
            skip -= passed
            val room = file.size - have - waiting.size()
            waiting.write(piece, passed, minOf((piece.size - passed).toLong(), room).toInt())
            if (waiting.size() >= PIECE) store()
            have + waiting.size() < file.size
        }
    } catch (e: DeviceError) {
        if (e.isCode(NO_CONNECTION)) store()
        throw e
    }
    store()
    return have
}
