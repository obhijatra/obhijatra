// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/** Reading what was finished. */
@OptIn(ExperimentalTestApi::class)
internal class AnswersTest : FillTest() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private lateinit var place: Shown

    private fun read(record: String, language: String = "en"): AnswersHolder {
        // The place only stands for the app around it here.
        place = Shown(Task.New("form-1"), "reading").apply {
            close()
            this.language = language
        }
        return AnswersHolder(engine, scope, place, record, forms).also { holder ->
            until("The record") { holder.stage.value !is AnswersStage.Opening }
        }
    }

    private fun look(holder: AnswersHolder, walk: Hand.() -> Unit) = runComposeUiTest {
        setContent { DsTheme { AnswersScreen(holder) } }
        Hand(this, this@AnswersTest).walk()
    }

    @Test
    fun `answers, photo and what the office wrote`() {
        join(publish())
        val instance = sendOne()
        val record = finished().single().summary.id
        look(read(record)) {
            // Called as in the lists, and not as the form calls itself.
            sees("Household visit")
            misses("Water points")
            sees("Name of the place")
            sees("Three Palms")
            misses(R.string.collect_office_wrote)
            sees("How deep is it?")
            sees("A photo of the well")
            seesPicture(R.string.fill_photo_given)
            sign(R.string.common_back)
        }
        assertEquals(listOf("answers", "back", "no answers"), place.led)

        review(instance, "Is it really 12 metres deep?")
        look(read(record)) {
            sees(R.string.collect_office_asks)
            sees("Is it really 12 metres deep?")
            shoot("answers")
        }
    }

    @Test
    fun `what the office writes appears while somebody is reading, and the answers stay when they are cleared away`() {
        join(publish(change = """{"settings":{"auto_send":true,"keep_sent_days":1,"allow_edit_sent":true}}"""))
        val instance = sendOne()
        look(read(finished().single().summary.id)) {
            sees("Three Palms")
            review(instance, "Is it really 12 metres deep?")
            sees(R.string.collect_office_asks)
            sees("Is it really 12 metres deep?")
            app.server.review(instance, "approved", """{"note":"Well done."}""")
            sync()
            sees(R.string.collect_office_wrote)
            sees("Well done.")
            // A long day for a reader who never puts the phone down.
            repeat(150) {
                later(10 * 60_000)
                engine.used()
            }
            sync()
            assertTrue(finished().isEmpty())
            sees("Three Palms")
            sees("Well done.")
        }
    }

    @Test
    fun `answers are read in the language in which they were given`() {
        join(publish())
        sendOne()
        val record = finished().single().summary.id
        // This person has filled in the form in English, whatever the app speaks.
        look(read(record, language = "bn")) { sees("Name of the place") }
        wait { vault.library.setSetting("language|form-1", "") }
        look(read(record, language = "bn")) { sees("জায়গার নাম") }
    }

    @Test
    fun `a record that is gone is said to be gone, and a lock shows nothing`() {
        join(publish())
        sendOne()
        val record = finished().single().summary.id
        look(read("nothing")) {
            sees(RuntimeEnvironment.getApplication().errorWords("not_found", false))
            press(R.string.common_back)
        }
        assertEquals(listOf("back"), place.led)
        val holder = AnswersHolder(engine, scope, place, record, forms)
        wait { app.session.lock() }
        later(1_000)
        assertTrue(holder.stage.value is AnswersStage.Opening)
        scope.cancel()
    }
}
