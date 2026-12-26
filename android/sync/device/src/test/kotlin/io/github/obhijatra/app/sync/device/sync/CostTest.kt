// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.Change as ListChange
import io.github.obhijatra.app.sync.device.vault.ChangeRow
import io.github.obhijatra.app.sync.device.vault.Head
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Work on one record reads as much from the store with ten other records as with hundreds. Rows are counted instead
 * of milliseconds, because that is the same on every computer.
 */
class CostTest {
    /**
     * Fills the store with copies of a record that has registered a tree: as many that wait until the person sends
     * them, and as many that were sent.
     */
    private suspend fun Field.addOthers(count: Int) {
        val like = checkNotNull(vault.records.row(record("new") { newTree(uuid(), "Palm", "3") }.id))
        val sealed = outbox().single()
        for (n in 1..count) {
            for (state in listOf(RecordState.FINAL, RecordState.SENT)) {
                val id = uuid()
                val row = like.copy(
                    id = id,
                    group = id,
                    instance = "uuid:$id",
                    state = state,
                    purgeAt = like.finalAt + 30 * DAYS,
                    item = "item-$id",
                    box = vault.records.lockHead(id, Head("Tree $n"))
                )
                val waiting = sealed.copy(id = uuid(), record = id, instance = row.instance, auto = false)
                val about = json("""{"instance":"${row.instance}","form":"new","state":"received","revision":1}""")
                val item = vault.library.prepare("submission", "item-$id", 1, about)
                val change = ListChange("project-1", "trees", uuid(), "Tree $n", emptyMap(), 0, 0, "b")
                val own = vault.changes.prepare(ChangeRow(id, 0, waiting.seq, id, row.instance), listOf(change))
                vault.db.write { tx ->
                    Tables.records.put(tx, row)
                    if (state == RecordState.FINAL) Tables.outbox.put(tx, waiting) else Tables.objects.put(tx, item)
                    own.forEach { Tables.changes.put(tx, it) }
                }
            }
        }
    }

    /** How many rows each step in the life of one record reads, once the store is in use. */
    private fun costsAmong(others: Int): Map<String, Long> {
        val costs = linkedMapOf<String, Long>()
        atWork({
            put("list", "list-1", json("""{"project":"project-1","name":"trees","title":"Trees","properties":[]}"""))
            addForm("new", """{"name":"New tree"}""", newTreeForm)
        }) {
            networkChanged(NetworkFacts(offline = true, metered = false, id = ""))
            addOthers(others)

            suspend fun <T> cost(what: String, work: suspend () -> T): T {
                val before = phone.databases.rowsRead
                return work().also {
                    // With what the app does by itself afterwards.
                    pass(3000)
                    costs[what] = phone.databases.rowsRead - before
                }
            }

            suspend fun oneRecord() {
                val made = cost("create") { draft("new") { newTree(uuid(), "Fig", "4") } }
                cost("save") { vault.records.save(made.id, Answers(newTree(uuid(), "Fig", "5"), "Fig")) }
                cost("open") { vault.records.open(made.id) }
                cost("list") { records() }
                cost("finalise") { engine.finalise(made.id) }
                cost("row of a list") { vault.rows.row("list-1", OAK) }
                val correction = cost("correct") { draft("new", corrects = made.id) }
                cost("discard") { vault.records.discard(correction.id) }
            }
            // The first time after unlocking reads everything, and what counts is every time after that.
            oneRecord()
            oneRecord()
            networkChanged(NetworkFacts(offline = false, metered = false, id = "office"))
            fast()
            // The first news tell something about each of the others.
            engine.askForNews()
            pass(5 * MINUTES)
            engine.used()
            val made = draft("new") { newTree(uuid(), "Oak", "1") }
            cost("finish and send") { engine.finalise(made.id) }
            assertEquals(State.SENT, summary(made.id).state)
            cost("news") { engine.askForNews() }
            assertEquals(others, state.unsent)
        }
        return costs
    }

    @Test
    fun `one record costs the same however many others there are`() {
        val few = costsAmong(10)
        assertEquals(few, costsAmong(300))
    }
}
