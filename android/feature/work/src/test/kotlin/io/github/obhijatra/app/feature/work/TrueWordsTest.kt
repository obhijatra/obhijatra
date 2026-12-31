// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.ui.test.ExperimentalTestApi
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * What the screens say about records and forms is true, also when something has gone wrong or has to wait, and there is
 * always a way on.
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class TrueWordsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val ana = TestIdentity.make()
    private val forAna = """{"encryption":{"mode":"e2ee","recipients":["${ana.recipient}"]}}"""

    private fun walk(
        from: WorkPlace,
        office: MadeUpApp.() -> Unit = { server.addForm("form-1") },
        before: suspend AtWork.() -> Unit,
        act: Walk.() -> Unit
    ) = walk(folder, from, office, before, act)

    /** Opens the sheet about sending from the line at the top. */
    private fun Walk.opensTheSheet(line: String) {
        press(line)
        sees(said(R.string.collect_sync_title))
    }

    private suspend fun AtWork.onMobileData() {
        app.phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
        server.describe("""{"media_network":"wifi"}""")
        engine.sendNow()
    }

    @Test
    fun `whoever leaves with a refused record is led to it, and can leave once it is sent`() = walk(
        WorkPlace.Leave,
        before = {
            server.packages.reject = { "bad_content" }
            finish("Pond")
            engine.sendNow()
        }
    ) {
        sees(said(R.string.collect_leave_unsent, "n" to 1))
        sees(said(R.string.collect_line_attention, "n" to 1))
        // Nothing but the person can move this one, so there is no button that would do nothing.
        seesNo(said(R.string.collect_send_now))
        press(said(R.string.collect_handed_in_back))
        press("Pond")
        assertTrue(at.last() is WorkPlace.Record)
        work.server.packages.reject = { null }
        press(said(R.string.collect_send_again))
        goTo(WorkPlace.Leave)
        seesNo(said(R.string.collect_line_attention, "n" to 1))
        sees(said(R.string.collect_leave_yes))
    }

    @Test
    fun `whoever leaves with a refused record and another one sends what can be sent first`() = walk(
        WorkPlace.Leave,
        before = {
            server.packages.reject = { "bad_content" }
            finish("Pond")
            engine.sendNow()
            server.packages.reject = { null }
            server.packages.fail = { "busy" }
            finish("Well")
        }
    ) {
        sees(said(R.string.collect_leave_unsent, "n" to 2))
        sees(said(R.string.collect_line_attention, "n" to 1))
        work.server.packages.fail = { null }
        press(said(R.string.collect_send_now))
        sees(said(R.string.collect_leave_unsent, "n" to 1))
        sees(said(R.string.collect_handed_in_back))
    }

    @Test
    fun `not everything has been sent as long as a record needs attention`() = walk(
        Main.FORMS,
        before = {
            server.packages.reject = { "bad_content" }
            finish("Pond")
            engine.sendNow()
        }
    ) {
        opensTheSheet(said(R.string.collect_line_attention, "n" to 1))
        seesNo(said(R.string.collect_sync_nothing))
        press(said(R.string.android_sync_look))
        seesNo(said(R.string.collect_sync_done))
        seesNo(said(R.string.collect_sync_nothing))
    }

    @Test
    fun `a small record does not wait for Wi-Fi, whatever else holds it up`() = walk(
        Main.OUTBOX,
        before = {
            onMobileData()
            server.packages.fail = { "busy" }
            finish("Pond")
            engine.sendNow()
        }
    ) {
        seesNo(said(R.string.collect_why_wifi))
        work.server.packages.fail = { null }
        // It is sent at once, without a question about mobile data.
        press(said(R.string.collect_send_now))
        assertEquals(1, work.server.packages.records.size)
    }

    /** The form "The film" waits for Wi-Fi, because a film belongs to it. */
    private suspend fun AtWork.formWithAFilm() {
        onMobileData()
        val file = server.addFile(ByteArray(3_000_000) { (it % 251).toByte() })
        val film = """{"name":"how.mp4","type":"video/mp4",${file.toString().removePrefix("{")}"""
        server.addForm("film", """{"name":"The film","attachments":[$film]}""")
        engine.sendNow()
    }

    @Test
    fun `large files of forms wait for Wi-Fi, which is said, and are fetched over mobile data when asked`() = walk(
        Main.FORMS,
        before = { formWithAFilm() }
    ) {
        sees(said(R.string.collect_state_wifi))
        seesNo(said(R.string.collect_line_forms_coming))
        opensTheSheet(said(R.string.android_forms_wifi))
        sees(said(R.string.android_forms_wifi_text))
        press(said(R.string.android_sync_look))
        seesNo(said(R.string.collect_sync_done))
        seesNo(said(R.string.collect_sync_nothing))
        press(said(R.string.android_mobile_files))
        press(said(R.string.android_sync_look))
        sees(said(R.string.collect_sync_done))
        seesNo(said(R.string.android_mobile_files))
        soon { assertEquals("film-v1", vault.library.form("film")?.ready) }
    }

    @Test
    fun `a form that waits for Wi-Fi leads to its page, where it can be fetched`() = walk(
        Main.FORMS,
        before = { formWithAFilm() }
    ) {
        press("The film")
        assertEquals(WorkPlace.NewRecord("film"), at.last())
    }

    @Test
    fun `that the server wants to read along is not called a change of keys`() = walk(
        Main.FORMS,
        { server.addForm("form-1", forAna) },
        before = {
            vault.library.acceptSealing("form-1", vault.library.form("form-1")!!.sealingChange!!)
            server.addForm("form-1")
            engine.sendNow()
        }
    ) {
        sees(said(R.string.collect_keys_opened))
        sees(said(R.string.collect_keys_opened_text))
        seesNo(said(R.string.collect_keys_changed))
        press(said(R.string.collect_keys_see))
        assertEquals(WorkPlace.Keys("form-1"), at.last())
    }

    @Test
    fun `who can read a record is said of the record, and not of its form as it is now`() = walk(
        Main.OUTBOX,
        before = {
            finish("Pond")
            engine.sendNow()
            server.addForm("form-1", forAna)
            engine.sendNow()
            vault.library.acceptSealing("form-1", vault.library.form("form-1")!!.sealingChange!!)
            finish("Well")
            engine.sendNow()
        }
    ) {
        press("Pond")
        sees(said(R.string.collect_answers))
        seesNo(said(R.string.collect_encryption_e2ee))
        back()
        press("Well")
        sees(said(R.string.collect_encryption_e2ee))
        sees(said(R.string.collect_keys_see))
        // The form is taken away. The record is still what it was, but there are no keys to be seen any more.
        work.server.delete("form", "form-1")
        soon { engine.sendNow() }
        sees(said(R.string.collect_encryption_e2ee))
        seesNo(said(R.string.collect_keys_see))
    }
}
