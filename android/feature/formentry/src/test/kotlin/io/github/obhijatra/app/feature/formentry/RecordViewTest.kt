// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.showIn
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.Heading
import io.github.obhijatra.app.engine.api.Page
import io.github.obhijatra.app.engine.api.SavedRecord
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test
import org.robolectric.annotation.Config

/** Finished records, to read. */
@Config(sdk = [36])
internal class RecordViewTest : FormTest() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val form = TestForm("Household survey").named("/data/head")
        .ask("head", "Name of the head of the household", "খানার প্রধানের নাম")
        .ask("visit", "Date of the visit", "পরিদর্শনের তারিখ", "date")
        .ask("income", "Income", "আয়", "int")
        .ask("place", "Location", "অবস্থান", "geopoint")
        .group("animals", "Animals", "পশুপাখি") {
            ask("cows", "Cows", "গরু", "int")
            ask("goats", "Goats", "ছাগল", "int")
        }
        .repeat("member", "Household member", "খানার সদস্য") {
            ask("name", "Name", "নাম")
            ask("age", "Age in years", "বয়স (বছর)", "int")
        }
    private val record = SavedRecord(
        """<data id="test" version="1"><head>Rahima Khatun</head><visit>2026-12-16</visit><income/>""" +
            "<place>25.3287123 89.5431456 21 4</place><animals><cows>2</cows><goats/></animals>" +
            "<member><name>Karim</name><age>41</age></member><member><name>Sumaiya</name><age>9</age></member>" +
            "<meta><instanceID>uuid:1</instanceID><instanceName>Rahima Khatun</instanceName></meta></data>",
        emptyList()
    )

    @After
    fun stop() = scope.cancel()

    private fun read(language: String? = null): RecordReader =
        wait { RecordReader.open(form.load(), record, host, scope, language) }

    @Composable
    private fun Page(reader: RecordReader) {
        val list = rememberLazyListState()
        DsScreen(
            { DsTopBar(reader.definition.title, subtitle = reader.recordName, leave = Leave.BACK) },
            scroll = list
        ) {
            RecordView(reader, list = list) { DsNotice("Waiting in the Outbox.") }
        }
    }

    @Test
    fun `a record is read from top to bottom`() {
        val reader = read()
        assertEquals("Rahima Khatun", reader.recordName)
        assertEquals(
            "head visit place Animals cows Household-member 1 name age 2 name age",
            reader.lines.joinToString(" ") { line ->
                when (line) {
                    is ReadLine.Heading -> (line.node as? EntryNode)?.position?.toString()
                        ?: line.label!!.plain.replace(" ", "-")

                    is ReadLine.Answered -> line.question.field.substringAfterLast('/')

                    is ReadLine.Shown -> line.note.field
                }
            }
        )
        assertEquals(reader.lines.size, reader.lines.map { it.key }.toSet().size)
        reader.showAll(true)
        until { reader.lines.size == 14 }
        reader.speak("বাংলা (bn)")
        until { reader.language == "বাংলা (bn)" }
        until { (reader.lines.first() as ReadLine.Answered).question.label?.plain == "খানার প্রধানের নাম" }
    }

    @Test
    fun `everyone can read it`() = Look.All.forEach { look ->
        val reader = read(if (look.language.startsWith("bn")) "bn" else "en")
        showIn(look, "record") { Page(reader) }
        reader.close()
    }
}
