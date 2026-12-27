// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.sync.at
import io.github.obhijatra.app.sync.device.sync.loseAnswer
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.newDraft
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The first screen and the outbox while records are on their way, over good lines and bad ones. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class HomeAndOutboxTest {
    @get:Rule
    val folder = TemporaryFolder()

    private fun atWork(form: String = "{}", test: suspend AtWork.() -> Unit) =
        atWork(folder, { server.addForm("form-1", form) }, test)

    private fun AtWork.outbox(): OutboxHolder = open<OutboxHolder>(Main.OUTBOX).also { watch(it.state) }

    @Test
    fun `records go one by one over a bad line, and none is called sent before the server has it`() = atWork {
        app.line = noNetwork
        app.phone.network.facts.value = NetworkFacts(offline = true, metered = false, id = "")
        for (title in listOf("Pond", "Well", "Ferry")) {
            finish(title, photo = 300_000)
            delay(1_000)
        }
        val outbox = outbox()
        val frames = watch(desk.frame.state)
        val pages = watch(outbox.state)
        // The one that goes first stands first.
        assertEquals(
            listOf("Pond", "Well", "Ferry"),
            outbox.state.here { it.waiting.size == 3 }.waiting.map { it.title }
        )
        assertEquals(3, desk.frame.state.until { it.sending.connection == Connection.OFFLINE }.sending.unsent)

        stay()
        app.direct()
        // Every sixth answer gets lost, and everything takes its time.
        var n = 0
        app.between { next -> { r -> (if (n++ % 6 == 5) loseAnswer(next) else next)(r).also { delay(700) } } }
        app.phone.network.facts.value = NetworkFacts(offline = false, metered = false, id = "wifi-2")
        val all = outbox.state.here(120.minutes) { it.sent.size == 3 }
        assertEquals(listOf("Ferry", "Pond", "Well"), all.sent.mapNotNull { it.title }.sorted())
        val seen = pages.mapNotNull { it.orNull() }
        assertEquals("each arrives by itself", listOf(0, 1, 2, 3), seen.map { it.sent.size }.distinct())
        assertTrue("nothing goes missing on the way", seen.all { it.sent.size + it.waiting.size == 3 })
        assertTrue(
            "how far it has come",
            seen.any { page -> page.waiting.any { it.onTheWay && it.arrived in 1..<it.size } }
        )
        desk.frame.state.until { it.sending.unsent == 0 }
        val unsent = frames.map { it.sending.unsent }.distinct()
        assertEquals("the line at the top counts down", listOf(3, 2, 1, 0), unsent)
    }

    @Test
    fun `the four main screens share how sending goes`() = atWork {
        val forms: FormsHolder = open(Main.FORMS)
        val drafts: DraftsHolder = open(Main.DRAFTS)
        val more: MoreHolder = open(Main.MORE)
        assertTrue(listOf(forms, drafts, more, outbox()).all { it.frame === desk.frame })
        app.line = noNetwork
        desk.frame.actions.sendNow(false)
        watch(desk.frame.state)
        assertTrue(desk.frame.state.until { it.sendNow.busy }.sendNow.busy)
        assertEquals(
            SendNow(finished = true, error = "no_connection"),
            desk.frame.state.until { it.sendNow.finished }.sendNow
        )
        leave()
        // Another screen: what came of it is still there. A minute later nobody wants to know any more.
        watch(desk.frame.state)
        assertTrue(desk.frame.state.value.sendNow.finished)
        delay(61_000)
        assertEquals(SendNow(), desk.frame.state.value.sendNow)
    }

    @Test
    fun `records that go by hand wait for the person, and the outbox says so`() = atWork(BY_HAND) {
        finish("Pond")
        val outbox = outbox()
        assertTrue(outbox.state.here { page -> page.waiting.any { it.byHand } }.waiting.single().byHand)
        delay(10 * 60_000)
        assertTrue(desk.frame.state.value.sending.byHand)
        assertEquals(1, desk.frame.state.value.sending.waiting)
        assertTrue(server.packages.records.isEmpty())
        desk.frame.actions.sendNow(false)
        // Somebody presses twice.
        desk.frame.actions.sendNow(false)
        assertEquals(listOf("Pond"), outbox.state.here { it.sent.isNotEmpty() }.sent.map { it.title })
        assertEquals(SendNow(finished = true), desk.frame.state.until { it.sendNow.finished }.sendNow)
        assertFalse(desk.frame.state.until { it.sending.unsent == 0 }.sending.byHand)
    }

    @Test
    fun `large files wait for Wi-Fi if the person or the office wants it, and go over mobile data when asked`() =
        atWork {
            val held = { desk.frame.state.value.sending.filesHeld }
            app.phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
            delay(1_000)
            assertFalse(held())
            vault.setWifiOnly(true)
            delay(1_000)
            assertFalse("Nothing waits yet", held())
            finish("Pond", photo = 2_000_000)
            desk.frame.state.until { it.sending.filesHeld }
            val outbox = outbox()
            // The answers go; the photo stays.
            val half = outbox.state.here { page -> page.waiting.any { it.arrived > 0 } }.waiting.single()
            delay(10 * 60_000)
            assertEquals(half.arrived, outbox.state.here().waiting.single().arrived)
            desk.frame.actions.sendNow(true)
            outbox.state.here { it.sent.size == 1 }
            desk.frame.state.until { !it.sending.filesHeld }

            vault.setWifiOnly(false)
            server.describe("""{"media_network":"wifi"}""")
            engine.sendNow()
            finish("Well", photo = 2_000_000)
            desk.frame.state.until { it.sending.filesHeld }
            app.phone.network.facts.value = NetworkFacts(offline = false, metered = false, id = "wifi-1")
            desk.frame.state.until { !it.sending.filesHeld }
            outbox.state.here { it.sent.size == 2 }
        }

    @Test
    fun `the first screen shows the forms once they have been read, and what was begun`() = atWork {
        server.put("project", "project-1", json("""{"name":"Water","description":"","colour":""}"""))
        engine.sendNow()
        val forms: FormsHolder = open(Main.FORMS)
        // Nothing is called empty before it was looked at.
        assertEquals("Test Collector" to Loaded.Soon, forms.state.value.run { person to page })
        watch(forms.state)
        val page = forms.state.until { it.page is Loaded.Here }.page.orNull()!!
        assertTrue(page.told)
        val form = page.forms.single()
        assertEquals(FormName("Household visit") to "2026122601", form.name to form.version)
        assertEquals(listOf(true, true, false), listOf(form.open, form.ready, form.endToEnd))
        assertEquals("Water", page.projects[form.project])
        assertEquals(emptyList<DraftItem>(), page.drafts)

        val draft = vault.newDraft(version = "form-1-v1", title = "Pond")
        val begun = forms.state.until { !it.page.orNull()?.drafts.isNullOrEmpty() }.page.orNull()!!.drafts.single()
        assertEquals(draft to "Pond", begun.id to begun.title)
        assertFalse(begun.correction)
        // The person goes to another screen and comes back: what is known is there at once.
        leave()
        assertEquals(listOf(begun), open<FormsHolder>(Main.FORMS).state.value.page.orNull()?.drafts)
    }

    @Test
    fun `a form that is closed or withdrawn changes on the screen`() = atWork {
        val forms: FormsHolder = open(Main.FORMS)
        watch(forms.state)
        val draft = vault.newDraft(version = "form-1-v1", title = "Pond")
        forms.state.until { it.page.orNull()?.drafts?.size == 1 }
        server.addForm("form-1", """{"state":"closing"}""")
        engine.sendNow()
        val closing = forms.state.until { it.page.orNull()?.forms?.single()?.open == false }.page.orNull()!!
        assertNull(closing.forms.single().leadsTo())
        server.delete("form", "form-1")
        engine.sendNow()
        val gone = forms.state.until { it.page.orNull()?.forms?.isEmpty() == true }.page.orNull()!!
        assertTrue(gone.told)
        // What was begun with it is still there, although nobody can say what the form was called.
        assertEquals(DraftItem(draft, "Pond", null, gone.drafts.single().changedAt), gone.drafts.single())
    }

    @Test
    fun `a new version keeps the old one in use until it is here in full`() = atWork {
        val forms: FormsHolder = open(Main.FORMS)
        watch(forms.state)
        app.between(at("GET", "/blobs/") { noNetwork })
        server.addForm("form-1", """{"version_id":"form-1-v2","version":"8"}""", xform = "<h:html>another</h:html>")
        engine.sendNow()
        val coming = forms.state.until { (it.page.orNull()?.forms?.single()?.missing ?: 0) > 0 }.page.orNull()!!
        assertEquals("2026122601" to true, coming.forms.single().run { version to ready })
        app.direct()
        engine.sendNow()
        val here = forms.state.until { it.page.orNull()?.forms?.single()?.version == "8" }.page.orNull()!!
        assertEquals(0L, here.forms.single().missing)
    }

    @Test
    fun `everything the person should know is said on the first screen`() = atWork {
        val forms: FormsHolder = open(Main.FORMS)
        watch(forms.state)
        val warned: suspend ((Warnings) -> Boolean) -> Warnings = { what ->
            forms.state.until { what(it.warnings) }.warnings
        }
        assertEquals(
            Warnings(mostDaysOffline = 30, freeBytes = app.phone.space),
            warned { it.mostDaysOffline > 0 && it.freeBytes != null }
        )

        // The app is too old, and the PIN too short.
        server.describe("""{"min_app":"9.0.0","pin_min":8,"max_offline_days":7}""")
        engine.sendNow()
        val strict = warned { it.appTooOld && it.leastDigits != null }
        assertEquals(8 to 7, strict.leastDigits to strict.mostDaysOffline)

        // This phone is a week ahead.
        server.ahead = -7 * DAY
        engine.sendNow()
        assertTrue(warned { it.clockWrong }.clockWrong)
        server.ahead = 0
        engine.sendNow()
        assertFalse(warned { !it.clockWrong }.clockWrong)

        app.phone.space = 1_000
        leave()
        // Whoever comes back to the screen sees how much room there is now.
        val again: FormsHolder = open(Main.FORMS)
        watch(again.state)
        assertEquals(1_000L, again.state.until { it.warnings.freeBytes == 1_000L }.warnings.freeBytes)

        server.revoke()
        engine.sendNow()
        assertEquals("device_revoked", again.state.until { it.warnings.refused.isNotEmpty() }.warnings.refused)
    }

    @Test
    fun `after days without a connection the last exchange stands at the top`() = atWork {
        val before = desk.frame.state.until { it.sending.lastSync > 0 }.sending.lastSync
        app.line = noNetwork
        app.phone.setClock(5 * DAY)
        engine.sendNow()
        assertEquals(before, desk.frame.state.value.sending.lastSync)
        assertEquals("no_connection", engine.state.value.error?.key)
    }

    @Test
    fun `records are found by their name or that of their form, in the language on screen`() =
        atWork("""{"titles":{"bn":"খানা পরিদর্শন"}}""") {
            finish("Pond")
            finish("Ferry")
            val outbox = outbox()
            outbox.state.here { it.all == 2 && it.sent.size == 2 }
            outbox.search(" pOND ")
            val found = outbox.state.here { it.sent.size == 1 }
            assertEquals(listOf("Pond") to 2, found.sent.map { it.title } to found.all)
            outbox.search("খানা")
            assertTrue(outbox.state.here { it.none }.none)
            host.change(host.looks.value.copy(language = Language.BANGLA))
            assertEquals(2, outbox.state.here { !it.none }.sent.size)
            outbox.search("household")
            outbox.state.here { it.none }
            outbox.search("")
            outbox.state.here { it.sent.size == 2 }
            outbox.search("ferry")
            assertEquals("ferry", outbox.state.here { it.sent.size == 1 }.search)
            // Another visit begins with everything.
            open<OutboxHolder>(Main.OUTBOX)
            assertEquals("", outbox.state.here { it.sent.size == 2 }.search)
        }

    @Test
    fun `a draft is deleted once, and a full disk leaves it where it is`() = atWork {
        val drafts: DraftsHolder = open(Main.DRAFTS)
        assertEquals(DraftsState(), drafts.state.value)
        watch(drafts.state)
        assertTrue(drafts.state.until { it.drafts is Loaded.Here }.drafts.orNull()!!.isEmpty())
        val draft = vault.newDraft(version = "form-1-v1", title = "Pond")
        drafts.state.until { it.drafts.orNull()?.size == 1 }
        diskIsFull(true)
        drafts.actions.delete(draft)
        assertEquals("storage_full", drafts.state.until { it.problem != null }.problem)
        assertEquals(1, drafts.state.value.drafts.orNull()?.size)
        diskIsFull(false)
        drafts.actions.delete(draft)
        drafts.actions.delete(draft)
        assertNull(drafts.state.until { it.drafts.orNull()?.isEmpty() == true }.problem)
        assertEquals(listOf("Draft deleted"), host.said)
    }

    private companion object {
        const val BY_HAND = """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":true}}"""
    }
}
