// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.base64url
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.isOwnFault
import io.github.obhijatra.app.sync.device.vault.Outcome
import io.github.obhijatra.app.sync.device.vault.PackageBrief
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.Part
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** Limits of contracts/osp-v1.md, section 5. */
private const val MOST_PACKAGES = 50
private const val LARGEST_REQUEST = 2L shl 20
private const val LARGEST_INLINE = 512L shl 10

private const val MOST_RESULTS = 4 shl 20
private const val MOST_ANSWER = 1 shl 20

/** A server that says more often than this that it has something else is not believed. */
private const val MOST_CORRECTIONS = 3

/** So often the storage may fail to give sealed bytes before they count as lost. */
private const val MOST_READS = 3

/** One run over the outbox. Everything here works while the store is locked. */
internal class Push(
    private val x: Exchange,
    private val receipts: Receipts,
    /** Told which packages are on their way now. */
    private val sending: (packages: Set<String>) -> Unit,
    /** Told whenever the server has more of the records than before. */
    private val progress: () -> Unit
) {
    private val vault = x.vault
    private val phone = vault.phone
    private var settled = 0
    private var trickling = false
    private var served = false
    private var error: DeviceError? = null

    /** Packages that the server knows and that lack something, in order. */
    private val open = LinkedHashMap<String, PackageRow>()

    /**
     * Those of them that lacked only files at an earlier exchange. To tell the server about each of them again before
     * any file goes costs data every time, and over a slow line that breaks now and then no file would ever have its
     * turn. So it is told when the first piece goes, or by [others].
     */
    private val untold = LinkedHashSet<String>()
    private var isForOthers = false
    private val announced = HashSet<String>()

    /** There is something for [others] to ask about. */
    val leavesOut: Boolean get() = untold.isNotEmpty()

    /** Sends the answers themselves. They all go before any file. */
    suspend fun contents() {
        val unstored = receipts.waiting.size
        error = receipts.catchUp()
        settled = unstored - receipts.waiting.size
        do {
            // A correction may go only after the record it corrects, so go round again after a success.
            val before = settled
            announce(due().map { it.id }.filter { it !in open })
        } while (settled > before)
    }

    /** Sends the files of one kind of the packages that [contents] has found. */
    suspend fun files(kind: Cargo) = parts { i, part -> i > 0 && cargoOf(part.size) == kind }

    /**
     * Asks about the packages of which no file has had its turn. The server may have what is missing by now, may have
     * lost what it had, or may have refused them.
     */
    suspend fun others() {
        isForOthers = true
        val ids = untold.toList()
        untold.clear()
        open.keys.removeAll(ids.toSet())
        announce(ids)
    }

    suspend fun outcome(): PushOutcome {
        val unblocked = settled > 0 && due().any { it.id !in announced }
        return PushOutcome(settled, trickling, unblocked, served || waiting().none { it.auto }, error)
    }

    private suspend fun waiting(): List<PackageBrief> =
        vault.ledger().packages.values.filter { it.state == PackageState.WAITING && it.id !in receipts.waiting }

    /** Packages whose turn it is, in the order in which they were made. */
    private suspend fun due(): List<PackageBrief> {
        val waiting = waiting()
        val instances = waiting.map { it.instance }.toSet()
        val manual = x.conditions().manual
        val now = phone.now()
        return waiting
            .filter { manual || (it.auto && isDue(it.nextAt, now)) }
            // A correction follows what it corrects.
            .filter { it.replaces !in instances }
            // One that keeps failing must not stand in the way of the others.
            .sortedWith(compareBy({ it.attempts }, { it.seq }))
    }

    // ---- Manifests, with contents that are small enough ----

    /**
     * Tells the server about these packages, learns what it still needs of each, and sends contents that were too
     * large to go with the manifest. Batch by batch, so that a fault which ends this run does not take back what
     * went well before it.
     */
    private suspend fun announce(ids: List<String>) {
        val queue = ArrayDeque(ids)
        var next = nextOf(queue)
        while (next != null && allowed(Cargo.DATA, x.conditions()) != Leave.NO) {
            val batch = mutableListOf<Entry>()
            // One request should not take longer than one chunk.
            val most = mostAtOnce()
            // The next one was read before the last request, which may have shown that less gets through.
            if (next.size > most) next = Entry(next.row, null)
            while (next != null && batch.size < MOST_PACKAGES) {
                val alone = next.row.alone || batch.any { it.row.alone }
                if (batch.isNotEmpty() && (alone || batch.sumOf { it.size } + next.size > most)) break
                batch += next
                announced += next.row.id
                next = nextOf(queue)
            }
            val tooLarge = post(batch)
            if (tooLarge.isNotEmpty()) {
                // The next one was made for larger requests, too.
                queue.addAll(0, (tooLarge + listOfNotNull(next)).map { it.row.id })
                next = nextOf(queue)
            }
            parts { i, _ -> i == 0 }
        }
    }

    private fun mostAtOnce() = minOf(LARGEST_REQUEST, x.pace.chunk)

    /**
     * The next one that still waits, can be read, and is to be told now. Only what goes with the next request is in
     * memory.
     */
    private suspend fun nextOf(queue: ArrayDeque<String>): Entry? {
        while (true) {
            val id = queue.removeFirstOrNull() ?: return null
            val row = vault.db.read { Tables.outbox.get(it, id) }
            if (row?.state != PackageState.WAITING) continue
            if (row.lacksOnlyFiles && !isForOthers) {
                // One that is told first keeps its place among the others all the same.
                open[id] = row
                if (!row.inDoubt) {
                    untold += id
                    announced += id
                    continue
                }
            }
            entry(row)?.let { return it }
        }
    }

    /** What a request says about one package, or null if its bytes cannot be read. */
    private suspend fun entry(p: PackageRow): Entry? {
        val content = p.parts.first()
        // After a failure the content goes up in pieces that can be resumed, and so does what would be too much for
        // one request.
        val whole = p.manifest.length + textSize(content.size) + PER_PACKAGE
        val fits = content.size <= LARGEST_INLINE && whole <= mostAtOnce()
        if (!fits || p.attempts > 0 || content.have == content.size) return Entry(p, null)
        return read(p, 0, 0, content.size)?.let { Entry(p, base64url(it)) }
    }

    /**
     * Sealed bytes of one part, or null if they cannot be read. Then only this package stops. It is tried again while
     * the storage may only have been out of reach. Bytes that are lost need a person, who can have them made again
     * from the answers.
     */
    private suspend fun read(p: PackageRow, part: Int, from: Long, length: Long): ByteArray? = try {
        vault.outbox.read(p, part, from, length.toInt())
    } catch (e: DeviceError) {
        if (!e.isOwnFault) throw e
        val isLost = e.isCode(Code.DAMAGED) || (e.isCode(Code.STORAGE_UNAVAILABLE) && p.attempts + 1 >= MOST_READS)
        if (isLost) giveUp(p) else fail(p, e)
        null
    }

    /** Sends one request. Returns what was too large for something on the way and is to go again in smaller ones. */
    private suspend fun post(batch: List<Entry>): List<Entry> {
        val body = jsonBody(buildJsonObject { put("packages", JsonArray(batch.map { it.json() })) })
        sending(batch.map { it.row.id }.toSet())
        val underWay = x.pace.begin(body.size.toLong())
        val results = try {
            x.watch(underWay) {
                x.client.send(Request("POST", "/osp/v1/packages", body)) { readResults(it.json(MOST_RESULTS)) }
            }
        } catch (e: DeviceError) {
            val isSmallerPossible = batch.size > 1 || batch.single().content != null
            if (underWay.failed(e) && isSmallerPossible) return batch
            blame(e, batch.map { it.row }) { it.copy(alone = true) }
            if (!e.concernsRequest) throw e
            // One of them is the trouble. Alone, the others still get through.
            if (batch.size > 1) return batch.flatMap { post(listOf(it)) }
            fail(batch.single().row, e) { it.copy(alone = true) }
            return emptyList()
        }
        underWay.passed()
        val expected = batch.map { it.row.id }
        if (results?.map { it.packageId } != expected) throw DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 200))
        served = true
        for ((entry, result) in batch.zip(results)) {
            val p = entry.row
            learn(if (p.alone) update(p) { it.copy(alone = false) } else p, result)
        }
        return emptyList()
    }

    private suspend fun learn(p: PackageRow, r: PackageResult) {
        when (r.state) {
            "complete" -> settle(p, r.receipt)

            // The server could not deal with this one now. Nothing is wrong with it, nor with the others.
            "failed" -> fail(p, DeviceError(Code.BUSY, ErrorFacts(status = 200, reason = r.code.ifEmpty { null })))

            "incomplete" -> {
                val have = r.missing.associate { it.sha256 to it.have }
                val parts = p.parts.map { it.copy(have = minOf(it.size, have[it.sha256] ?: it.size)) }
                // The answer to a piece may have been lost, but not the piece.
                val known = arrived(p, parts, isMore = parts.zip(p.parts).any { (now, old) -> now.have > old.have })
                if (parts.any { it.have < it.size }) {
                    open[p.id] = known
                } else {
                    // Nothing is missing and still there is no receipt: ask again later.
                    fail(known, DeviceError(Code.BUSY, ErrorFacts(status = 200)))
                }
            }

            else -> fail(p, DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 200)))
        }
    }

    // ---- Everything that goes up in pieces ----

    private suspend fun parts(which: (i: Int, part: Part) -> Boolean) {
        for (id in open.keys.toList()) {
            for (i in open[id]?.parts.orEmpty().indices) {
                val part = open[id]?.parts?.get(i) ?: break
                if (part.have == part.size || !which(i, part)) continue
                // One small piece of one large file is enough for a connection that is only fair.
                if (trickling) return
                if (!upload(id, i)) break
            }
        }
    }

    /** Sends one part as far as the connection allows. False when the package is done or has to wait. */
    private suspend fun upload(id: String, i: Int): Boolean {
        var corrections = 0
        var goesAtOnce = false
        while (true) {
            val p = open[id] ?: return false
            val part = p.parts[i]
            if (part.have == part.size) return true
            val leave = allowed(if (i == 0) Cargo.DATA else cargoOf(part.size), x.conditions())
            if (leave == Leave.NO) return false
            if (leave == Leave.TRICKLE) {
                trickling = true
                if (x.pace.trickleWait > 0 && !goesAtOnce) return false
                x.pace.trickle(Way.UP)
            }
            if (untold.remove(id)) {
                post(listOf(Entry(p, null)))
                // The server may have lost the answers meanwhile, and they go before any file.
                if (!upload(id, 0)) return false
                goesAtOnce = true
                continue
            }
            val chunk = if (leave == Leave.TRICKLE) x.pace.trickle else x.pace.chunk
            val stored = patch(p, i, minOf(part.size - part.have, chunk)) ?: return false
            goesAtOnce = stored === tooLarge
            if (goesAtOnce) continue
            if (stored.receipt != null) {
                settle(p, stored.receipt)
                return false
            }
            val have = minOf(part.size, stored.have)
            val parts = p.parts.mapIndexed { n, old -> if (n == i) old.copy(have = have) else old }
            val now = arrived(p, parts, isMore = have > part.have)
            open[id] = now
            if (have <= part.have && (!stored.corrected || ++corrections > MOST_CORRECTIONS)) {
                // The server threw the part away because its hash was wrong, or keeps changing its mind. That all of
                // it arrived is no reason to send all of it again soon, every time.
                fail(now, DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 409))) {
                    it.copy(thrownAway = it.thrownAway + 1, attempts = it.thrownAway)
                }
                return false
            }
            if (leave == Leave.TRICKLE) return false
        }
    }

    /** What the server has after one piece. [corrected] means that it had something else than this phone thought. */
    private class Stored(val have: Long, val corrected: Boolean, val receipt: String? = null)

    /** The piece was too large for something on the way. It is to go again at once, and smaller. */
    private val tooLarge = Stored(have = 0, corrected = false)

    /** Sends one piece. Null if the server refused this request, or if there was nothing to send. */
    private suspend fun patch(p: PackageRow, i: Int, length: Long): Stored? {
        val part = p.parts[i]
        val piece = read(p, i, part.have, length) ?: return null
        val underWay = x.pace.begin(length)
        val stored = try {
            sending(setOf(p.id))
            val request = Request(
                method = "PATCH",
                path = "/osp/v1/packages/${p.id}/blobs/${part.sha256}",
                body = piece,
                type = "application/octet-stream",
                headers = mapOf("Upload-Offset" to "${part.have}"),
                // Not a fault: an answer was lost, and the server says where to go on.
                expect = setOf(WRONG_OFFSET)
            )
            val (said, status) = x.watch(underWay) {
                x.client.send(request) { it.json(MOST_ANSWER) to it.status }
            }
            underWay.passed()
            val receipt = said["receipt"].asText()
            if (said["state"].asText() == "complete" && receipt != null) {
                Stored(part.size, corrected = false, receipt)
            } else {
                said["have"].asSize()?.let { Stored(it, corrected = status == WRONG_OFFSET) }
            }
        } catch (e: DeviceError) {
            if (underWay.failed(e)) return tooLarge
            // Only the answer may be lost, and with this piece the server has everything.
            if (e.isTooSlow && p.parts.sumOf { it.size - it.have } == length) update(p) { it.copy(inDoubt = true) }
            blame(e, listOf(p))
            if (!e.concernsRequest) throw e
            fail(p, e)
            return null
        }
        if (stored == null) fail(p, DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 200))) else served = true
        return stored
    }

    // ---- Outcomes ----

    /**
     * Notes what the server has of a package, which is then not in doubt any more. If that [isMore] than before, the
     * next failure is the first again.
     */
    private suspend fun arrived(p: PackageRow, parts: List<Part>, isMore: Boolean): PackageRow {
        if (isMore) progress()
        return update(p) {
            (if (isMore) it.copy(attempts = 0, reason = "") else it).copy(parts = parts, inDoubt = false)
        }
    }

    /** Acts on a receipt that the site signed for exactly this manifest. Any other is as good as none. */
    private suspend fun settle(p: PackageRow, message: String) {
        val receipt = believeReceipt(vault.personRow(), p.id, p.hash, message)
            ?: return fail(p, DeviceError(Code.BAD_RECEIPT))
        open.remove(p.id)
        progress()
        try {
            receipts.store(p.id, Outcome(receipt.status, receipt.reason, at = phone.now()))
            settled++
        } catch (e: DeviceError) {
            if (!e.isOwnFault) throw e
            error = e
        }
    }

    /**
     * Lets one package wait, longer after every failure, without holding up the others. [note] changes what else is
     * known about it.
     */
    private suspend fun fail(p: PackageRow, fault: DeviceError, note: (PackageRow) -> PackageRow = { it }) {
        error = fault
        open.remove(p.id)
        sending(emptySet())
        val random = phone.random()
        update(p) {
            val noted = note(it)
            val attempts = noted.attempts + 1
            noted.copy(
                attempts = attempts,
                nextAt = phone.now() + waitAfter(attempts, random, fault.facts.waitMs ?: 0),
                reason = fault.facts.reason ?: fault.code.key
            )
        }
    }

    /** Lets one package wait until a person has it made again, or asks to try it once more. */
    private suspend fun giveUp(p: PackageRow) {
        error = DeviceError(Code.DAMAGED)
        open.remove(p.id)
        sending(emptySet())
        update(p) { it.copy(state = PackageState.ATTENTION, reason = UNREADABLE) }
    }

    /** After a fault inside the server these packages go last: one of them may cause it. */
    private suspend fun blame(e: DeviceError, packages: List<PackageRow>, note: (PackageRow) -> PackageRow = { it }) {
        if (e.isServerBroken) packages.forEach { fail(it, e, note) }
    }

    /** Changes a package here and in the store, where other things about it may have changed meanwhile. */
    private suspend fun update(p: PackageRow, change: (PackageRow) -> PackageRow): PackageRow {
        // Sending does not depend on it: the server says what it has when it is asked again.
        ifRoom {
            vault.db.write { tx -> Tables.outbox.get(tx, p.id)?.let { Tables.outbox.put(tx, change(it)) } }
        }
        vault.changed(Topic.RECORDS)
        return change(p)
    }

    private companion object {
        const val WRONG_OFFSET = 409
    }
}
