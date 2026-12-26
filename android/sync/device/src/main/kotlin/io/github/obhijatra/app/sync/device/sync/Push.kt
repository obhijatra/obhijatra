// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.base64url
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.isCode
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

/** Room for the names and brackets around packages in a request. */
private const val PER_PACKAGE = 64
private const val MOST_RESULTS = 4 shl 20
private const val MOST_ANSWER = 1 shl 20

/** A server that says more often than this that it has something else is not believed. */
private const val MOST_CORRECTIONS = 3

/** What is left to do after one run over the outbox. */
internal class PushOutcome(
    /** Records for which a receipt came: sent, or refused for good. */
    val settled: Int = 0,
    /** A large file is waiting for its next small piece. */
    val trickling: Boolean = false,
    /** Corrections may go now that the records they correct have arrived. */
    val unblocked: Boolean = false,
    /** The newest fault that concerned one package only. */
    val error: DeviceError? = null
)

/** One run over the outbox. Everything here works while the store is locked. [sending] hears what is on its way. */
internal class Push(private val x: Exchange, private val sending: (packages: Set<String>) -> Unit) {
    private val vault = x.vault
    private val phone = vault.phone
    private var settled = 0
    private var trickling = false
    private var error: DeviceError? = null

    /** Packages that the server knows and that lack something, in order. */
    private val open = LinkedHashMap<String, PackageRow>()
    private val announced = HashSet<String>()

    /** Sends the answers themselves. They all go before any file. */
    suspend fun contents() {
        do {
            // A correction may go only after the record it corrects, so go round again after a success.
            val before = settled
            announce()
        } while (settled > before)
    }

    /** Sends the files of one kind of the packages that [contents] has announced. */
    suspend fun files(kind: Cargo): PushOutcome {
        parts { i, part -> i > 0 && cargoOf(part.size) == kind }
        val unblocked = settled > 0 && due().any { it.id !in announced }
        return PushOutcome(settled, trickling, unblocked, error)
    }

    /** Packages whose turn it is, in the order in which they were made. */
    private suspend fun due(): List<PackageBrief> {
        val waiting = vault.ledger().packages.values.filter { it.state == PackageState.WAITING }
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

    private class Entry(val row: PackageRow, val content: String?) {
        val size get() = row.manifest.length + (content?.length ?: 0) + PER_PACKAGE

        fun json(): JsonObject = buildJsonObject {
            put("manifest", row.manifest)
            content?.let { put("content", it) }
        }
    }

    /**
     * Tells the server about every package, learns what it still needs of each, and sends contents that were too
     * large to go with the manifest. Batch by batch, so that a fault which ends this run does not take back what
     * went well before it.
     */
    private suspend fun announce() {
        open.clear()
        val queue = ArrayDeque(due())
        var next = nextOf(queue)
        while (next != null && allowed(Cargo.DATA, x.conditions()) != Leave.NO) {
            val batch = mutableListOf<Entry>()
            // A line that breaks early would never carry more than one chunk at a time.
            val most = mostAtOnce()
            while (next != null && batch.size < MOST_PACKAGES) {
                val alone = next.row.attempts > 0 || batch.any { it.row.attempts > 0 }
                if (batch.isNotEmpty() && (alone || batch.sumOf { it.size } + next.size > most)) break
                batch += next
                announced += next.row.id
                next = nextOf(queue)
            }
            post(batch)
            parts { i, _ -> i == 0 }
        }
    }

    private fun mostAtOnce() = minOf(LARGEST_REQUEST, x.pace.chunk)

    /** The next one that still waits. Only what goes with the next request is in memory. */
    private suspend fun nextOf(queue: ArrayDeque<PackageBrief>): Entry? {
        while (true) {
            val (id) = queue.removeFirstOrNull() ?: return null
            val row = vault.db.read { Tables.outbox.get(it, id) }
            if (row?.state == PackageState.WAITING) return entry(row)
        }
    }

    private suspend fun entry(p: PackageRow): Entry {
        val content = p.parts.first()
        // After a failure the content goes up in pieces that can be resumed, and so does what would be too much for
        // one request.
        val fits = content.size <= LARGEST_INLINE && p.manifest.length + textSize(content.size) <= mostAtOnce()
        if (!fits || p.attempts > 0 || content.have == content.size) return Entry(p, null)
        val bytes = try {
            vault.outbox.read(p, 0, 0, content.size.toInt())
        } catch (e: DeviceError) {
            // Damaged here. It gets no further than upload(), which leaves the others alone.
            if (!e.isCode(Code.DAMAGED)) throw e
            return Entry(p, null)
        }
        return Entry(p, base64url(bytes))
    }

    private suspend fun post(batch: List<Entry>) {
        val body = jsonBody(buildJsonObject { put("packages", JsonArray(batch.map { it.json() })) })
        sending(batch.map { it.row.id }.toSet())
        val results = try {
            x.client.send(Request("POST", "/osp/v1/packages", body)) { readResults(it.json(MOST_RESULTS)) }
        } catch (e: DeviceError) {
            if (e.isCode(Code.NO_CONNECTION)) x.pace.failed(body.size.toLong())
            blame(e, batch.map { it.row })
            if (!concernsRequest(e)) throw e
            if (batch.size == 1) return fail(batch.single().row, e)
            // One of them is the trouble. Alone, the others still get through.
            return batch.forEach { post(listOf(it)) }
        }
        val expected = batch.map { it.row.id }
        if (results?.map { it.packageId } != expected) throw DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 200))
        batch.zip(results).forEach { (entry, result) -> learn(entry.row, result) }
    }

    private suspend fun learn(p: PackageRow, r: PackageResult) {
        when (r.state) {
            "complete" -> settle(p, r.receipt)

            // The server could not deal with this one now. Nothing is wrong with it, nor with the others.
            "failed" -> fail(p, DeviceError(Code.BUSY, ErrorFacts(status = 200, reason = r.code.ifEmpty { null })))

            "incomplete" -> {
                val have = r.missing.associate { it.sha256 to it.have }
                val parts = p.parts.map { it.copy(have = minOf(it.size, have[it.sha256] ?: it.size)) }
                val known = update(p) { it.copy(parts = parts) }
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
        while (true) {
            val p = open[id] ?: return false
            val part = p.parts[i]
            if (part.have == part.size) return true
            val leave = allowed(if (i == 0) Cargo.DATA else cargoOf(part.size), x.conditions())
            if (leave == Leave.NO) return false
            if (leave == Leave.TRICKLE) {
                trickling = true
                if (x.pace.trickleWait > 0) return false
                x.pace.trickle(Way.UP)
            }
            val chunk = if (leave == Leave.TRICKLE) x.pace.trickle else x.pace.chunk
            val stored = patch(p, i, minOf(part.size - part.have, chunk)) ?: return false
            if (stored.receipt != null) {
                settle(p, stored.receipt)
                return false
            }
            val have = minOf(part.size, stored.have)
            val now = update(p) {
                it.copy(
                    parts = it.parts.mapIndexed { n, old -> if (n == i) old.copy(have = have) else old },
                    reason = if (have > part.have) "" else it.reason
                )
            }
            open[id] = now
            if (have <= part.have && (!stored.corrected || ++corrections > MOST_CORRECTIONS)) {
                // The server threw the part away because its hash was wrong, or keeps changing its mind.
                fail(now, DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 409)))
                return false
            }
            if (leave == Leave.TRICKLE) return false
        }
    }

    /** What the server has after one piece. [corrected] means that it had something else than this phone thought. */
    private class Stored(val have: Long, val corrected: Boolean, val receipt: String? = null)

    /** Sends one piece. Null if the server refused this request. */
    private suspend fun patch(p: PackageRow, i: Int, length: Long): Stored? {
        val part = p.parts[i]
        val stored = try {
            val piece = vault.outbox.read(p, i, part.have, length.toInt())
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
            x.client.send(request) { answer ->
                val said = answer.json(MOST_ANSWER)
                x.pace.passed(length)
                val receipt = said["receipt"].asText()
                if (said["state"].asText() == "complete" && receipt != null) {
                    Stored(part.size, corrected = false, receipt)
                } else {
                    said["have"].asSize()?.let { Stored(it, corrected = answer.status == WRONG_OFFSET) }
                }
            }
        } catch (e: DeviceError) {
            if (e.isCode(Code.NO_CONNECTION)) x.pace.failed(length)
            blame(e, listOf(p))
            if (!concernsRequest(e)) throw e
            fail(p, e)
            return null
        }
        if (stored == null) fail(p, DeviceError(Code.SERVER_ERROR, ErrorFacts(status = 200)))
        return stored
    }

    // ---- Outcomes ----

    /** Acts on a receipt that the site signed for exactly this manifest. Any other is as good as none. */
    private suspend fun settle(p: PackageRow, message: String) {
        val person = vault.personRow()
        val receipt = believeReceipt(person, p.id, p.hash, message) ?: return fail(p, DeviceError(Code.BAD_RECEIPT))
        open.remove(p.id)
        val outcome = Outcome(receipt.status, receipt.reason, at = phone.now())
        val holder = vault.db.write { tx ->
            Tables.outbox.get(tx, p.id)?.recordIn.also {
                settlePackage(tx, p.id, outcome, outboxOnly = person.wrapping == null)
            }
        }
        settled++
        vault.changed(Topic.RECORDS, Topic.ROWS)
        // The record is in another store of this person, which has to hear about it.
        if (!holder.isNullOrEmpty()) vault.changed(Topic.PEOPLE)
    }

    /** Lets one package wait, longer after every failure, without holding up the others. */
    private suspend fun fail(p: PackageRow, fault: DeviceError) {
        error = fault
        open.remove(p.id)
        sending(emptySet())
        update(p) {
            val attempts = it.attempts + 1
            val wait = waitAfter(attempts, phone.random(), fault.facts.waitMs ?: 0)
            it.copy(
                attempts = attempts,
                nextAt = phone.now() + wait,
                reason = fault.facts.reason ?: fault.code.key
            )
        }
    }

    /** After a fault inside the server these packages go last and alone: one of them may cause it. */
    private suspend fun blame(e: DeviceError, packages: List<PackageRow>) {
        if (e.isCode(Code.SERVER_ERROR) && (e.facts.status ?: 0) >= 500) packages.forEach { fail(it, e) }
    }

    /** Changes a package here and in the store, where other things about it may have changed meanwhile. */
    private suspend fun update(p: PackageRow, change: (PackageRow) -> PackageRow): PackageRow {
        vault.db.write { tx -> Tables.outbox.get(tx, p.id)?.let { Tables.outbox.put(tx, change(it)) } }
        vault.changed(Topic.RECORDS)
        return change(p)
    }

    private companion object {
        const val WRONG_OFFSET = 409
    }
}

/** The size of so many bytes when they are written as text. */
private fun textSize(bytes: Long) = (bytes * 4 + 2) / 3

/** True for refusals that concern this one request, not the device or the connection. */
private fun concernsRequest(e: DeviceError): Boolean =
    e.isCode(Code.REFUSED, Code.DAMAGED) || (e.isCode(Code.SERVER_ERROR) && e.facts.status in 400..499)
