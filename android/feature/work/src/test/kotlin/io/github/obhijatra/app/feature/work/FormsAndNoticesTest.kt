// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import java.util.TimeZone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** Which forms can be begun, how they are put in order, and what the app warns of. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB")
class FormsAndNoticesTest {
    private val context: Context get() = RuntimeEnvironment.getApplication()
    private val calm = Sending(Connection.GOOD, lastSync = NOW)
    private val everything = Warnings(
        refused = "device_revoked",
        clockWrong = true,
        appTooOld = true,
        keysChanged = "wells",
        mostDaysOffline = 30,
        leastDigits = 8,
        freeBytes = 1_000_000,
        earlier = true,
        leftover = true
    )

    @Before
    fun inDhaka() = TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))

    @Test
    fun `forms stand under their projects, with what is ending last`() {
        val forms = listOf(
            form("old", FormName("Old survey"), "b", open = false),
            form("new", FormName("New survey"), "b"),
            form("well", FormName("Well"), "a")
        )
        val seen = byProject(forms, mapOf("a" to "water", "b" to "Health")).map { p -> p.name to p.forms.map { it.id } }
        assertEquals(listOf("Health" to listOf("new", "old"), "water" to listOf("well")), seen)
    }

    @Test
    fun `a form is found without regard to capitals and to how a letter is put together`() {
        assertTrue(matches("Household survey", " SURV "))
        for (letter in listOf("ড\u09BC", "\u09DC", "ড")) {
            assertTrue(matches("বড\u09BC বাড\u09BCি", "ব$letter"))
            assertTrue(matches("ব\u09DC বা\u09DCি", "ব$letter"))
        }
        assertTrue(matches("Zo\u00EB", "zoe\u0308"))
        assertFalse(matches("Well", "boat"))
    }

    @Test
    fun `a form leads nowhere while nothing can be begun with it`() {
        assertEquals(WorkPlace.NewRecord("f"), form("f", WELLS).leadsTo())
        assertNull(form("f", WELLS, open = false).leadsTo())
        assertNull(form("f", WELLS, ready = false).leadsTo())
        assertNull(form("f", WELLS).leadsTo(tooOld = true))
    }

    @Test
    fun `keys are compared before the first record, and a server without keys gets none`() {
        val sealed = form("f", SEALED, endToEnd = true).copy(hasKeys = false)
        assertEquals(WorkPlace.Keys("f"), sealed.copy(keys = KeyQuestion.FIRST).leadsTo())
        assertNull(sealed.copy(keys = KeyQuestion.NONE_LEFT).leadsTo())
        // Whoever has accepted keys goes on with those, whatever the server says now.
        val accepted = sealed.copy(hasKeys = true)
        for (question in listOf(KeyQuestion.NONE, KeyQuestion.KEYS, KeyQuestion.OPENED, KeyQuestion.NONE_LEFT)) {
            assertEquals(WorkPlace.NewRecord("f"), accepted.copy(keys = question).leadsTo())
        }
    }

    @Test
    fun `the words of the device layer for keys are known`() {
        val words = listOf("", "first", "keys", "opened", "none_left", "something new")
        assertEquals(
            listOf(
                KeyQuestion.NONE,
                KeyQuestion.FIRST,
                KeyQuestion.KEYS,
                KeyQuestion.OPENED,
                KeyQuestion.NONE_LEFT,
                KeyQuestion.NONE
            ),
            words.map { KeyQuestion.of(it) }
        )
    }

    @Test
    fun `what stands under a form is what is wrong with it, or its version`() {
        assertEquals("Version 3", context.note(form("f", WELLS)))
        assertEquals("Version 1", context.note(form("f", WELLS, version = "")))
        assertTrue("1.2 MB" in context.note(form("f", WELLS, ready = false, missing = 1_200_000)))
        assertTrue(context.note(form("f", WELLS, missing = 5)).startsWith("Version 3 · "))
    }

    @Test
    fun `a form that waits for Wi-Fi says so, and leads to where it can be fetched all the same`() {
        val film = form("f", WELLS, ready = false, missing = 3_000_000, lacksLargeFile = true)
        assertEquals("Large files wait for Wi-Fi", context.note(film, held = true))
        assertTrue("3 MB" in context.note(film, held = false))
        assertEquals(WorkPlace.NewRecord("f"), film.leadsTo(held = true))
        assertNull(film.leadsTo(held = false))
        assertNull(film.leadsTo(tooOld = true, held = true))
        // This one is only on its way.
        assertNull(film.copy(lacksLargeFile = false).leadsTo(held = true))
        val newer = film.copy(ready = true)
        assertEquals("Version 3 · A newer version waits for Wi-Fi", context.note(newer, held = true))
        assertEquals("Version 3 · A newer version is being fetched", context.note(newer, held = false))
    }

    @Test
    fun `the time without a connection is spoken of only near its end`() {
        assertNull(daysLeft(DAY, 30, 2 * DAY))
        assertEquals(6, daysLeft(DAY, 30, 25 * DAY))
        assertEquals(1, daysLeft(DAY, 30, 30 * DAY + DAY / 2))
        assertEquals(0, daysLeft(DAY, 30, 40 * DAY))
    }

    @Test
    fun `a short time gives a day of notice, and no limit gives none`() {
        assertEquals(1, daysLeft(DAY, 2, 2 * DAY))
        assertNull(daysLeft(DAY, 0, 900 * DAY))
        // Never connected: the first page speaks of that.
        assertNull(daysLeft(0, 30, 900 * DAY))
    }

    @Test
    fun `the most pressing notice comes first`() {
        val ids = context.notices(everything, calm, NOW).map { it.id }
        assertEquals(listOf("refused", "clock", "update", "keys", "pin", "room", "earlier", "leftover"), ids)
        assertTrue(context.notices(Warnings(), calm, NOW).isEmpty())
    }

    @Test
    fun `a phone that is refused is not told to connect soon`() {
        val late = calm.copy(lastSync = NOW - 29 * DAY)
        val warnings = Warnings(mostDaysOffline = 30)
        assertEquals(listOf("offline"), context.notices(warnings, late, NOW).map { it.id })
        assertEquals(
            listOf("refused"),
            context.notices(warnings.copy(refused = "account_disabled"), late, NOW).map { it.id }
        )
    }

    @Test
    fun `a long text is shortened at the end of a word`() {
        assertEquals("Short and whole.", shortened("Short\n and  whole."))
        assertEquals("one two…", shortened("one two, three four", most = 10))
        assertEquals("aaaaaaaaaa…", shortened("a".repeat(30), most = 10))
    }
}
