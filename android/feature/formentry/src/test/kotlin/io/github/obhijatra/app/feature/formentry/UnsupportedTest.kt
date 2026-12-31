// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@Config(sdk = [36])
internal class UnsupportedTest : FormTest() {
    private val context = RuntimeEnvironment.getApplication()

    private fun saysOf(form: TestForm): String? = context.notYet(unsupported(wait { form.load(host::formFile) }))

    @Test
    fun `a form that can be filled in needs no words`() = assertEquals(null, saysOf(Household.form()))

    @Test
    fun `what is missing is named before the form is started`() {
        val area = TestForm().ask("field", "The field", "জমি", "geoshape")
        val said = saysOf(area).orEmpty()
        assertTrue(said, context.words(R.string.android_question_area) in said)
        assertTrue(said, context.words(R.string.android_form_not_yet_optional) in said)
        val needed = TestForm().ask("field", "The field", "জমি", "geoshape", rules = "required=\"true()\"")
        assertTrue(context.words(R.string.android_form_not_yet_required) in saysOf(needed).orEmpty())
    }

    private fun assertSaidAt(name: String, type: String, appearance: String, words: Int) {
        val form = TestForm().ask(name, "How long is it?", "এটি কত লম্বা?", type, appearance = appearance)
        show(open(form)) { ui.onNodeWithText(word(words)).assertIsDisplayed() }
    }

    @Test
    fun `where another app should give the answer the person is told to type it`() {
        for (type in listOf("string", "int", "decimal")) {
            assertSaidAt("length", type, "ex:org.example.measure(unit='m')", R.string.fill_other_app)
        }
    }

    @Test
    fun `where the compass should be read the person is told which number to type`() =
        assertSaidAt("direction", "decimal", "bearing", R.string.fill_compass_none)
}
