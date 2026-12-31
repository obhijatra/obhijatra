// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import io.github.obhijatra.app.core.designsystem.RecordState
import java.util.TimeZone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What the app says about sending: never that something is safe with the office before it is. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB")
class SendingWordsTest {
    private val context: Context get() = RuntimeEnvironment.getApplication()
    private val calm = Sending(Connection.GOOD, lastSync = NOW)

    @Before
    fun inDhaka() = TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))

    private fun line(sending: Sending) = context.standing(sending)

    private fun waiting(
        arrived: Long = 0,
        size: Long = 1_000_000,
        reason: String = "",
        onTheWay: Boolean = false,
        nextTry: Long = 0,
        byHand: Boolean = false,
        hasLargeFile: Boolean = false
    ) = RecordItem(
        "r", "Record", null, Stage.WAITING, NOW,
        reason = reason, arrived = arrived, size = size, onTheWay = onTheWay, nextTry = nextTry, byHand = byHand,
        hasLargeFile = hasLargeFile
    )

    private fun of(record: RecordItem, sending: Sending = calm) = context.recordLine(record, sending, NOW)

    @Test
    fun `the line says first what the person has to do`() {
        val sending = Sending(Connection.OFFLINE, unsent = 3, attention = 1, lastSync = NOW)
        assertEquals(Standing(RecordState.ATTENTION, "1 record needs your attention"), line(sending))
    }

    @Test
    fun `the line does not say that everything is sent before the server has been reached`() {
        assertEquals(Standing(RecordState.SENT, "Everything is sent"), line(calm))
        assertEquals("Not connected with the server yet", line(calm.copy(lastSync = 0)).text)
        assertEquals("No connection. You can go on working", line(calm.copy(connection = Connection.OFFLINE)).text)
        assertEquals("Forms are being fetched", line(calm.copy(formsComing = true)).text)
    }

    @Test
    fun `the line does not say that forms are fetched while they wait for Wi-Fi`() {
        val held = calm.copy(formsComing = true, formsHeld = true)
        assertEquals(Standing(RecordState.WAITING, "Large files of forms wait for Wi-Fi"), line(held))
        assertEquals("No connection. You can go on working", line(held.copy(connection = Connection.OFFLINE)).text)
        assertEquals("1 record waiting to be sent", line(held.copy(unsent = 1)).text)
    }

    @Test
    fun `without a connection nothing is said to be fetched, and nobody without forms is told to go on`() {
        val offline = calm.copy(connection = Connection.OFFLINE, formsComing = true)
        assertEquals("No connection. You can go on working", line(offline).text)
        assertEquals(
            Standing(RecordState.OFFLINE, "Not connected with the server yet"),
            line(offline.copy(lastSync = 0))
        )
    }

    @Test
    fun `the line counts what waits, with and without a connection`() {
        assertEquals("2 records waiting to be sent", line(calm.copy(unsent = 2)).text)
        assertEquals(
            Standing(RecordState.OFFLINE, "No connection. 1 record waits safely on this device"),
            line(calm.copy(unsent = 1, connection = Connection.OFFLINE))
        )
    }

    @Test
    fun `the line says that it is sending only while it is`() {
        val sending = calm.copy(unsent = 2, onTheWay = 1, active = true)
        assertEquals(RecordState.SENDING, line(sending).state)
        assertEquals(RecordState.WAITING, line(sending.copy(active = false)).state)
    }

    @Test
    fun `why something waits names the connection, or when it is tried again`() {
        assertTrue("connection is weak" in context.whyWaiting(calm.copy(connection = Connection.WEAK)))
        assertTrue("tries again at 10:52" in context.whyWaiting(calm.copy(nextTry = NOW)))
        assertTrue("in a moment" in context.whyWaiting(calm))
        assertTrue("connection is slow" in context.whyWaiting(calm.copy(connection = Connection.FAIR)))
    }

    @Test
    fun `what waits for the person or for Wi-Fi does not blame the connection`() {
        val byHand = calm.copy(connection = Connection.OFFLINE, byHand = true)
        assertTrue("only when you press" in context.whyWaiting(byHand))
        assertTrue("wait for Wi-Fi" in context.whyWaiting(calm.copy(filesHeld = true, nextTry = NOW)))
        // Without any connection, Wi-Fi is not what is missing.
        val offline = calm.copy(filesHeld = true, connection = Connection.OFFLINE)
        assertTrue("There is no connection" in context.whyWaiting(offline))
    }

    @Test
    fun `a record is sent only when the server has signed for it`() {
        assertEquals("Files are still to be sent", of(waiting(arrived = 1_000_000)).text)
        val held = calm.copy(filesHeld = true)
        assertEquals("Large files wait for Wi-Fi", of(waiting(arrived = 250_000, hasLargeFile = true), held).text)
        // Another record holds the large file, and this one goes on.
        assertEquals("Files are still to be sent", of(waiting(arrived = 250_000), held).text)
        assertEquals("Ready to send", of(waiting(), held).text)
        assertEquals("Sent", of(waiting().copy(stage = Stage.SENT)).text)
    }

    @Test
    fun `a record shows how much of it has arrived`() {
        val sending = of(waiting(arrived = 250_000, onTheWay = true))
        assertEquals(RecordState.SENDING, sending.state)
        assertEquals(0.25f, sending.share)
        assertEquals("250 kB of 1 MB", sending.note)
        assertNull(of(waiting(onTheWay = true)).share)
        assertEquals("250 kB of 1 MB are already there.", of(waiting(arrived = 250_000)).note)
    }

    @Test
    fun `a record says why the server refused it`() {
        val line = of(waiting(reason = "not_allowed").copy(stage = Stage.ATTENTION))
        assertEquals(RecordState.ATTENTION, line.state)
        assertTrue("You may not fill in this form" in line.note)
    }

    @Test
    fun `a record waits for the person where the form says so`() {
        assertTrue("until you press" in of(waiting(byHand = true)).text)
        // Not a matter of the connection, so it does not look like one.
        val offline = of(waiting(byHand = true), calm.copy(connection = Connection.OFFLINE))
        assertEquals(RecordState.WAITING, offline.state)
        assertTrue("until you press" in offline.text)
    }

    @Test
    fun `a record says when it is tried again, but not once that time has passed`() {
        assertTrue("10:57" in of(waiting(nextTry = NOW + 5 * MINUTE)).text)
        assertEquals(of(waiting()).text, of(waiting(nextTry = NOW - MINUTE)).text)
    }

    @Test
    fun `what the office decided says more than that it was sent`() {
        val states = Review.entries.map { context.reviewLine(it).state }
        assertEquals(
            listOf(RecordState.SENT, RecordState.HAS_ISSUES, RecordState.APPROVED, RecordState.REJECTED),
            states
        )
        assertEquals(Review.HAS_ISSUES, Review.of("has_issues"))
        assertEquals(Review.NONE, Review.of("something new"))
    }

    @Test
    fun `what waits stands in the order in which it is sent, the rest with the newest first`() {
        fun one(id: String, stage: Stage, ago: Long) =
            waiting().copy(id = id, stage = stage, finishedAt = NOW - ago, sentAt = NOW - ago)
        val records = Stage.entries.flatMap { stage ->
            listOf(one("new", stage, HOUR), one("old", stage, 2 * DAY), one("middle", stage, DAY))
        }
        assertEquals(listOf("old", "middle", "new"), records.at(Stage.WAITING).map { it.id })
        assertEquals(listOf("new", "middle", "old"), records.at(Stage.ATTENTION).map { it.id })
        assertEquals(listOf("new", "middle", "old"), records.at(Stage.SENT).map { it.id })
    }
}
