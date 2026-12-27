// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.performClick
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.sync.device.office.Office
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.newDraft
import io.github.obhijatra.app.sync.device.vault.spoil
import java.io.StringReader
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The real screens on a real store, from one to the next as a person goes: only by pressing and typing. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class RealScreensTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val form: MadeUpApp.() -> Unit = { server.addForm("form-1") }

    private fun walk(
        from: WorkPlace,
        office: MadeUpApp.() -> Unit = form,
        before: suspend AtWork.() -> Unit = {},
        act: Walk.() -> Unit
    ) = walk(folder, from, office, before, act)

    @Test
    fun `from the forms to a new record, past the keys of the form`() {
        val key = """{"encryption":{"mode":"e2ee","recipients":["${TestIdentity.make().recipient}"]}}"""
        walk(Main.FORMS, { server.addForm("form-1", key) }) {
            press("Household visit")
            sees(said(R.string.collect_keys_first))
            press(said(R.string.collect_compare_yes))
            // The way back from the record leads to the forms, not to the keys.
            assertEquals(listOf(Main.FORMS, WorkPlace.NewRecord("form-1")), at)
            goTo(Main.FORMS)
            press("Household visit")
            assertEquals(WorkPlace.NewRecord("form-1"), at.last())
        }
    }

    @Test
    fun `whoever has been without a connection for long is told by when to connect`() = walk(
        Main.FORMS,
        before = {
            server.describe("""{"max_offline_days":10}""")
            engine.sendNow()
            app.line = noNetwork
            app.phone.network.facts.value = NetworkFacts(offline = true, metered = false, id = "")
        }
    ) {
        seesNo(said(R.string.collect_offline_long))
        work.app.phone.setClock(9 * DAY)
        goTo(Main.MORE)
        goTo(Main.FORMS)
        sees(said(R.string.collect_offline_long))
        press("Household visit")
        assertEquals(WorkPlace.NewRecord("form-1"), at.last())
    }

    @Test
    fun `a draft is deleted after a yes`() = walk(
        Main.DRAFTS,
        before = { for (title in listOf("Pond", "Well")) vault.newDraft(version = "form-1-v1", title = title) }
    ) {
        press(said(R.string.collect_draft_delete_what, "title" to "Pond"))
        press(said(R.string.common_cancel))
        press(said(R.string.collect_draft_delete_what, "title" to "Pond"))
        press(said(R.string.collect_draft_delete))
        seesNo("Pond")
        sees("Well")
        sees(said(R.string.collect_draft_deleted))
    }

    @Test
    fun `a draft that cannot be read any more is shown as that, and leaves the others`() = walk(
        Main.DRAFTS,
        before = {
            val lost = vault.newDraft(version = "form-1-v1", title = "Pond")
            vault.newDraft(version = "form-1-v1", title = "Well")
            vault.spoil("records", "id = '$lost'")
        }
    ) {
        sees("Well")
        seesNo("Pond")
        val name = said(R.string.collect_damaged_record)
        sees(name)
        sees(said(R.string.collect_damaged_draft, "about" to "").removePrefix("."))
        press(said(R.string.collect_draft_delete_what, "title" to name))
        sees(said(R.string.collect_draft_delete_ask, "title" to name))
        press(said(R.string.collect_draft_delete))
        seesNo(name)
        sees("Well")
    }

    @Test
    fun `a finished record that cannot be read any more is still sent, and shown as that`() = walk(
        Main.OUTBOX,
        before = {
            app.line = noNetwork
            finish("Pond")
            vault.spoil("records")
        }
    ) {
        val name = said(R.string.collect_damaged_record)
        press(name)
        assertTrue(at.last() is WorkPlace.Record)
        sees(name)
        back()
        work.app.direct()
        press(said(R.string.collect_send_now))
        sees(said(R.string.collect_sent))
        sees(name)
        assertEquals(1, work.server.packages.records.size)
    }

    @Test
    fun `a record is sent by hand from the outbox, refused, and sent again from its own screen`() = walk(
        Main.OUTBOX,
        { server.addForm("form-1", """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":true}}""") },
        before = {
            server.packages.reject = { "bad_content" }
            finish("Pond")
        }
    ) {
        press(said(R.string.collect_send_now))
        sees(said(R.string.collect_need_attention))
        press("Pond")
        assertTrue(at.last() is WorkPlace.Record)
        work.server.packages.reject = { null }
        press(said(R.string.collect_send_again))
        sees(said(R.string.collect_correct))
        back()
        sees(said(R.string.collect_sent))
        seesNo(said(R.string.collect_need_attention))
    }

    @Test
    fun `a record of which the form keeps no copy says that it was sent, and not that it is missing`() = walk(
        Main.OUTBOX,
        { server.addForm("form-1", KEEPS_NOTHING) },
        before = { finish("Pond") }
    ) {
        press("Pond")
        soon { sendAndClear() }
        sees(said(R.string.collect_handed_in))
        sees("Pond")
        seesNo(said(R.string.common_load_failed))
        press(said(R.string.collect_handed_in_back))
        assertEquals(listOf<WorkPlace>(Main.OUTBOX), at)
        seesNo("Pond")
    }

    @Test
    fun `messages are opened from the last main screen and are read then`() = walk(Main.MORE) {
        press(said(R.string.collect_messages))
        sees(said(R.string.collect_messages_none))
        // The office writes while the person looks.
        val message = """{"title":"The ferry","body":"Come at nine.","from":"Test Office","at":$NOW}"""
        work.server.put("message", "m-1", json(message))
        soon { engine.sendNow() }
        sees(said(R.string.collect_new))
        press("The ferry")
        sees("Come at nine.")
        back()
        seesNo(said(R.string.collect_new))
    }

    @Test
    fun `an entry of a shared list is found by typing`() = walk(
        Main.MORE,
        {
            server.put("list", "l", json("""{"project":"project-1","name":"t","title":"Trees","properties":["age"]}"""))
            for (n in 1..120) {
                val row = """{"list":"l","uuid":"e-$n","label":"Tree $n","version":1,"owner":"","data":{"age":"$n"}}"""
                server.put("entity", "id-$n", json(row))
            }
        }
    ) {
        press(said(R.string.collect_lists))
        press("Trees")
        sees(said(R.string.collect_list_first, "n" to 50, "all" to 120))
        write(0, "tree 11")
        sees(said(R.string.collect_list_found, "n" to 11))
        press("Tree 117")
        sees("117")
        back()
        // What was typed is still there, and so is what it found.
        sees("tree 11")
        sees(said(R.string.collect_list_found, "n" to 11))
        back()
        press("Trees")
        sees(said(R.string.collect_list_first, "n" to 50, "all" to 120))
    }

    @Test
    fun `settings are changed, and the PIN with them`() = walk(Main.MORE) {
        press(said(R.string.collect_settings))
        val swipe = isToggleable() and hasText(said(R.string.collect_swipe))
        screen.scrollTo(swipe)
        screen.onNode(swipe).performClick()
        rest()
        screen.onNode(swipe).assertIsOn()
        soon { assertEquals("true", vault.library.setting(SWIPE)) }
        press(said(R.string.collect_pin_change))
        listOf(GOOD_PIN, "730164", "730165").forEachIndexed(::write)
        press(said(R.string.collect_pin_change))
        val differs = SemanticsMatcher.expectValue(SemanticsProperties.Error, said(R.string.collect_pin_not_same))
        screen.onNode(differs).assertExists()
        assertEquals(WorkPlace.ChangePin, at.last())
        write(2, "730164")
        press(said(R.string.collect_pin_change))
        assertEquals(WorkPlace.Settings, at.last())
        sees(said(R.string.collect_pin_changed))
    }

    @Test
    fun `about leads to the licences of others`() = walk(Main.MORE, before = {
        val texts =
            (1..300).joinToString("\n") { "${"=".repeat(80)}\nTool $it\n${"=".repeat(80)}\n\nUse no. $it freely.\n" }
        host.texts = { listOf(StringReader(texts)) }
    }) {
        press(said(R.string.collect_about))
        sees("made-up-phone")
        press(said(R.string.android_licences_others))
        sees("Use no. 1 freely.")
        sees("Tool 300")
    }

    @Test
    fun `whoever leaves sends first, says yes, and is gone`() = walk(
        Main.MORE,
        before = {
            app.line = noNetwork
            vault.newDraft(version = "form-1-v1", title = "Pond")
            finish("Well")
        }
    ) {
        press(said(R.string.collect_leave))
        sees(said(R.string.collect_leave_unsent, "n" to 1))
        press(said(R.string.collect_send_now))
        seesNo(said(R.string.collect_leave_yes))
        work.app.direct()
        press(said(R.string.collect_send_now))
        seesNo(said(R.string.collect_leave_unsent, "n" to 1))
        sees(said(R.string.collect_leave_drafts, "n" to 1))
        press(said(R.string.collect_leave_yes))
        sees(said(R.string.collect_leave_text, "drafts" to 1, "sent" to 1))
        confirm(said(R.string.collect_leave_yes))
        assertTrue(work.app.session.now.value.people.isEmpty())
        assertEquals(listOf(said(R.string.collect_left, "name" to "Test Collector")), work.host.said)
    }

    @Test
    fun `the lock takes everything off the screen`() = walk(Main.FORMS) {
        sees("Household visit")
        press(said(R.string.collect_lock_now))
        assertNull(work.app.session.now.value.working)
        seesNo("Household visit")
    }
}
