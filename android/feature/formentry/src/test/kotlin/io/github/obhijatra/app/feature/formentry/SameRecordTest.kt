// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.performSemanticsAction
import io.github.obhijatra.app.core.strings.R
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/**
 * Two people give the same answers, one with the app in English, one with the app in Bangla and in Bangla digits.
 * The office gets the same record from both.
 */
internal class SameRecordTest : FormTest() {
    private val form = TestForm("Water points").named("concat(/data/name, ' ', /data/people)")
        .ask("name", "Name", "নাম")
        .ask("people", "How many people?", "কতজন মানুষ?", "int", appearance = "thousands-sep")
        .ask("rice", "How much rice?", "কত চাল?", "decimal", appearance = "thousands-sep")
        .ask("visit", "Last visit", "শেষ পরিদর্শন", "date")
        .ask("moved", "Moved in", "আসার মাস", "date", appearance = "month-year")
        .ask("harvest", "Harvest", "ফসল কাটা", "date", appearance = "bangla")
        .ask("start", "Start", "শুরু", "time")
        .ask("depth", "Depth", "গভীরতা", "decimal", "range", attributes = "start=\"0\" end=\"2\" step=\"0.25\"")
        .ask("place", "Place", "জায়গা", "geopoint")
        .calculate("each", "/data/rice div /data/people")
        .calculate("half", "round(/data/rice div 3, 2)")
        .calculate("said", "concat(/data/visit, ' ', /data/start, ' ', /data/depth, ' ', /data/people + 1)")
        .calculate("written", "format-date(/data/visit, '%d/%n/%Y')")
        .calculate("later", "date(/data/visit + 30)")

    private fun fill(language: String): String {
        RuntimeEnvironment.setQualifiers("$language-w411dp-h891dp-xhdpi")
        val isBangla = Locale.getDefault().language == "bn"
        assertEquals(language.startsWith("bn"), isBangla)

        fun own(text: String) =
            if (isBangla) text.map { if (it in '0'..'9') '০' + (it - '0') else it }.joinToString("") else text
        show(open(form)) {
            type("Rahima")
            next()
            type(own("12500"))
            next()
            type(own("1250.75"))
            next()
            type(own("03/11/2026"))
            next()
            openList(word(R.string.common_month))
            press(if (isBangla) "মার্চ" else "March")
            type(own("2019"))
            next()
            openList(word(R.string.fill_day))
            openList(own("16"))
            openList(word(R.string.common_month))
            press(R.string.fill_month_bangla_11)
            type(own("1430"))
            next()
            type(own("14:05"))
            next()
            // The fifth step of 0.25.
            ui.onNode(SemanticsMatcher.keyIsDefined(SemanticsActions.SetProgress))
                .performSemanticsAction(SemanticsActions.SetProgress) { assertTrue(it(5f)) }
            settle()
            next()
            press(R.string.fill_place_type)
            type(own("25.3287, 89.5431"))
            next()
            // Whoever looks at them once more changes nothing.
            for (field in listOf("people", "rice", "visit", "moved", "harvest", "start", "depth", "place")) goTo(field)
            next()
            press(R.string.fill_finalise)
        }
        return host.finished!!.xml.replace(Regex("uuid:[0-9a-f-]+"), "uuid:")
    }

    @Test
    fun `the language of the app does not change what a record holds`() {
        val before = Locale.getDefault()
        try {
            val english = fill("en-rGB")
            assertTrue(english, "<people>12500</people><rice>1250.75</rice><visit>2026-11-03</visit>" in english)
            assertTrue(english, "<moved>2019-03-01</moved><harvest>2024-02-29</harvest>" in english)
            assertTrue(english, "<depth>1.25</depth><place>25.3287 89.5431" in english)
            assertTrue(english, "<written>03/11/2026</written><later>2026-12-03</later>" in english)
            assertEquals(english, fill("bn-rBD"))
        } finally {
            Locale.setDefault(before)
        }
    }
}
