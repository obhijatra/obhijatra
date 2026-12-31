// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.BAD_PIN
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.io.StringReader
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

/** What belongs to the person: their settings, their PIN, and leaving. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class PersonTest {
    @get:Rule
    val folder = TemporaryFolder()

    private fun atWork(test: suspend AtWork.() -> Unit) = atWork(folder, { server.addForm("form-1") }, test)

    @Test
    fun `settings are kept, those of the person in their store and those of the phone outside`() = atWork {
        val settings: SettingsHolder = open(WorkPlace.Settings)
        watch(settings.state)
        val before = settings.state.until { it.usedBytes != null }
        assertEquals(listOf(false, false, false), before.run { listOf(swipe, wifiOnly, wifiForced) })
        assertEquals(15 to app.phone.space, before.lockAfterMinutes to before.freeBytes)
        settings.actions.swipe(true)
        // The switch does not wait for the disk.
        assertTrue(settings.state.until { it.swipe }.swipe)
        settings.actions.swipe(false)
        settings.actions.swipe(true)
        settings.actions.wifiOnly(true)
        settings.state.until { it.wifiOnly }
        delay(1_000)
        assertEquals("true" to true, vault.library.setting("swipe") to vault.wifiOnly())
        settings.actions.language(Language.BANGLA)
        settings.actions.appearance(Appearance(dark = true))
        assertEquals(Looks(Language.BANGLA, true, Appearance(dark = true)), host.looks.value)
        settings.state.until { it.language == Language.BANGLA }

        // Another visit, and the office has its say.
        leave()
        server.describe("""{"media_network":"wifi","lock_after_s":60}""")
        engine.sendNow()
        val again: SettingsHolder = open(WorkPlace.Settings)
        watch(again.state)
        val after = again.state.until { it.wifiForced }
        assertEquals(listOf(true, true), listOf(after.swipe, after.wifiOnly))
        assertEquals(1, after.lockAfterMinutes)
    }

    @Test
    fun `a setting that could not be kept goes back`() = atWork {
        val settings: SettingsHolder = open(WorkPlace.Settings)
        watch(settings.state)
        diskIsFull(true)
        settings.actions.swipe(true)
        assertFalse(settings.state.until { it.problem == "storage_full" }.swipe)
        diskIsFull(false)
        settings.actions.swipe(true)
        assertTrue(settings.state.until { it.swipe && it.problem == null }.swipe)
    }

    // ---- The PIN ----

    private fun AtWork.pin(): ChangePinHolder = open<ChangePinHolder>(WorkPlace.ChangePin).also { watch(it.state) }

    @Test
    fun `what is wrong with the new PIN is said before the old one is tried`() = atWork {
        val pin = pin()
        val faults = listOf(
            Triple("", "1", "") to PinFault.OldMissing,
            Triple(BAD_PIN, "4829", "") to PinFault.TooShort,
            Triple(BAD_PIN, "111111", "") to PinFault.TooSimple,
            Triple(GOOD_PIN, GOOD_PIN, "") to PinFault.SameAsOld,
            Triple(GOOD_PIN, "730164", "730165") to PinFault.NotTheSame
        )
        for ((typed, fault) in faults) {
            // The same one again is a new one: whoever does not see it has to be told once more.
            repeat(2) {
                val before = pin.state.value.refused
                pin.actions.change(typed.first, typed.second, typed.third)
                assertEquals(fault to before + 1, pin.state.until { it.refused > before }.run { this.fault to refused })
            }
        }
        assertEquals(0, host.back)
        assertNull(app.session.now.value.person?.waitMs?.takeIf { it > 0 })
    }

    @Test
    fun `the PIN is changed, and a wrong old one counts`() = atWork {
        val pin = pin()
        pin.actions.change(BAD_PIN, "730164", "730164")
        pin.actions.change(BAD_PIN, "730164", "730164")
        assertEquals(PinFault.OldWrong(9), pin.state.until { it.fault != null }.fault)
        pin.actions.change(GOOD_PIN, "730164", "730164")
        delay(5_000)
        assertEquals(1, host.back)
        assertNull(pin.state.value.fault)
        assertEquals(listOf("PIN changed"), host.said)
        app.session.lock()
        app.session.unlock("730164")
        assertEquals(engine, app.session.now.value.working)
    }

    @Test
    fun `a PIN is changed to the end when the person leaves the screen`() = atWork {
        val pin = pin()
        pin.actions.change(GOOD_PIN, "730164", "730164")
        leave()
        delay(5_000)
        assertEquals(listOf("PIN changed") to 0, host.said to host.back)
        app.session.lock()
        app.session.unlock("730164")
    }

    @Test
    fun `the PIN is not changed on a full disk, and a longer one is asked for when the office wants it`() = atWork {
        val pin = pin()
        diskIsFull(true)
        pin.actions.change(GOOD_PIN, "730164", "730164")
        assertEquals(PinFault.Other("storage_full"), pin.state.until { it.fault != null }.fault)
        diskIsFull(false)
        server.describe("""{"pin_min":8}""")
        engine.sendNow()
        assertEquals(8, pin.state.until { it.least == 8 }.least)
        pin.actions.change(GOOD_PIN, "730164", "730164")
        assertEquals(PinFault.TooShort, pin.state.until { it.fault == PinFault.TooShort }.fault)
    }

    // ---- Leaving ----

    private fun AtWork.leaving(): LeaveHolder = open<LeaveHolder>(WorkPlace.Leave).also { watch(it.state) }

    @Test
    fun `nobody leaves with unsent records, and once they are sent the person is gone`() = atWork {
        vault.newDraft(version = "form-1-v1", title = "Pond")
        finish("Well")
        engine.sendNow()
        app.line = noNetwork
        finish("Ferry")
        val leaving = leaving()
        assertNull(leaving.state.value.sent)
        val before = leaving.state.until { it.unsent == 1 && it.sent != null }
        assertEquals("Test Collector" to "Test Organisation", before.person to before.site)
        assertEquals(1 to 1, before.drafts to before.sent)
        // The screen does not offer this, but a record may be finished at this moment.
        leaving.actions.leave()
        assertEquals("unsent_records", leaving.state.until { it.problem != null }.problem)
        leaving.actions.sendNow()
        assertTrue(leaving.state.until { it.sending }.sending)
        assertEquals("no_connection", leaving.state.until { it.problem == "no_connection" }.problem)
        app.direct()
        leaving.actions.sendNow()
        assertNull(leaving.state.until { it.unsent == 0 && it.sent == 2 }.problem)

        leaving.actions.leave()
        leaving.actions.leave()
        val now = app.session.now.until { it.people.isEmpty() }
        assertNull(now.working)
        delay(1_000)
        assertEquals(listOf("Test Collector has been removed from this device"), host.said)
        assertEquals(LeaveState("", "", null, null), leaving.state.value)
    }

    // ---- About ----

    @Test
    fun `about says which server it is and when the last exchange was`() = atWork {
        val about: AboutHolder = open(WorkPlace.About)
        assertEquals("Test Organisation" to "0.1.0", about.state.value.run { site to version })
        watch(about.state)
        val here = about.state.until { it.address.isNotEmpty() }
        assertEquals(
            listOf(server.url, "7f3a91c4be20d5e8", "made-up-phone"),
            here.run { listOf(address, fingerprint, device) }
        )
        assertEquals(engine.state.value.lastSync, here.lastSync)
    }

    @Test
    fun `licences are read in pieces, and can be read again when that failed`() = atWork {
        val licences: LicencesHolder = open(WorkPlace.Licences)
        watch(licences.state)
        assertEquals(Loaded.Failed("unexpected"), licences.state.until { it is Loaded.Failed })
        val rule = "=".repeat(80)
        val long = (1..45).joinToString("\n") { "line $it" }
        host.texts =
            { listOf(StringReader("$rule\nTool 1\n$rule\nDo as\nyou like.\n\n-----\n$long\n"), StringReader("Last")) }
        licences.actions.retry()
        val pieces = licences.state.here()
        assertEquals(Paragraph("Tool 1", heading = true), pieces.first())
        assertEquals(
            listOf("Do as\nyou like.", 20, 20, 5, "Last"),
            pieces.drop(1).map { p -> p.text.lines().size.takeIf { p.text.startsWith("line") } ?: p.text }
        )
    }

    @Test
    fun `a licence that was broken for paper flows on a phone, and what has a line of its own keeps it`() {
        val text = """
            |   Made in 2024 by somebody
            |   Made in 2025 by somebody else
            |
            |   Permission is hereby granted, free of charge, to any person who
            |   obtains a copy.
        """.trimMargin()
        assertEquals(
            listOf(
                "Made in 2024 by somebody\nMade in 2025 by somebody else",
                "Permission is hereby granted, free of charge, to any person who obtains a copy."
            ),
            paragraphs(StringReader(text)).map { it.text }
        )
    }
}
