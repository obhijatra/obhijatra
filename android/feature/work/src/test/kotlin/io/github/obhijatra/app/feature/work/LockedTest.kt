// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.io.StringReader
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.StateFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Whatever screen is open: once the store is locked or emptied, nothing of it is left there. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class LockedTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val places = listOf(
        Main.FORMS,
        Main.DRAFTS,
        Main.OUTBOX,
        Main.MORE,
        WorkPlace.Keys("form-1"),
        WorkPlace.Messages,
        WorkPlace.Message("m-1"),
        WorkPlace.Lists,
        WorkPlace.SharedList("trees"),
        WorkPlace.Entry("trees", "tree-1"),
        WorkPlace.Settings,
        WorkPlace.ChangePin,
        WorkPlace.About,
        WorkPlace.Licences,
        WorkPlace.Leave
    )

    private fun stateOf(holder: WorkHolder): StateFlow<Any?> = when (holder) {
        is FormsHolder -> holder.state
        is DraftsHolder -> holder.state
        is OutboxHolder -> holder.state
        is MoreHolder -> holder.state
        is RecordHolder -> holder.state
        is KeysHolder -> holder.state
        is MessagesHolder -> holder.state
        is MessageHolder -> holder.state
        is ListsHolder -> holder.state
        is ListHolder -> holder.state
        is EntryHolder -> holder.state
        is SettingsHolder -> holder.state
        is ChangePinHolder -> holder.state
        is AboutHolder -> holder.state
        is LicencesHolder -> holder.state
        is LeaveHolder -> holder.state
    }

    /** Opens every screen, does something to the store, and gives what the screens say after that. */
    private fun whileOpen(change: suspend AtWork.() -> Unit) = atWork(folder, {
        server.addForm("form-1", """{"name":"Secret visit"}""")
        server.put("message", "m-1", json("""{"title":"Secret","body":"Secret","from":"Secret","at":1}"""))
        val list = """{"project":"project-1","name":"trees","title":"Secret trees","properties":["height"]}"""
        server.put("list", "trees", json(list))
        val row = """{"list":"trees","uuid":"tree-1","label":"Secret","version":1,"owner":"","data":{"height":"3"}}"""
        server.put("entity", "id-1", json(row))
    }) {
        host.texts = { listOf(StringReader("free")) }
        vault.newDraft(version = "form-1-v1", title = "Secret draft")
        val record = finish("Secret record")
        engine.sendNow()
        val states = (places + WorkPlace.Record(record)).associateWith { stateOf(open(it)) }
        states.values.forEach { watch(it) }
        watch(desk.frame.state)
        delay(2_000)
        val named = states.filterValues { "Secret" in it.value.toString() || "Test Collector" in it.value.toString() }
        assertTrue("shown before: ${named.keys}", named.size >= 12)
        val seen = states.mapValues { (_, state) -> watch(state) }
        change()
        app.session.now.until { it.working == null }
        delay(60_000)
        for ((place, state) in states) {
            val words = state.value.toString()
            assertFalse("$place: $words", listOf("Secret", "Test Coll", "Test Org", "tree").any { it in words })
            val failed = seen.getValue(place).any { "locked" in it.toString() }
            assertFalse("$place told the person that the store is locked", failed)
        }
        assertEquals(Frame(), desk.frame.state.value)
        assertEquals(emptyList<String>(), host.said)
    }

    @Test
    fun `a lock from the office`() = whileOpen {
        server.order("c-1", """{"type":"lock"}""")
        engine.sendNow()
    }

    @Test
    fun `a wipe from the office`() = whileOpen {
        server.order("c-1", """{"type":"wipe","records":"send"}""")
        engine.sendNow()
    }

    @Test
    fun `a lock in the middle of whatever is being done`() = whileOpen {
        // All of them have much to do at this moment.
        server.addForm("form-2")
        finish("Another")
        desk.frame.actions.sendNow(false)
        open<SettingsHolder>(WorkPlace.Settings).actions.swipe(true)
        open<DraftsHolder>(Main.DRAFTS).actions.delete("no-such-draft")
        open<ChangePinHolder>(WorkPlace.ChangePin).actions.change(GOOD_PIN, "730164", "730164")
        vault.lockNow()
    }

    @Test
    fun `a lock by the person`() = whileOpen { desk.frame.actions.lock() }
}
