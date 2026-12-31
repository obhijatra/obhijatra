// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.CalendarKind
import io.github.obhijatra.app.engine.api.CaptureStyle
import io.github.obhijatra.app.engine.api.Columns
import io.github.obhijatra.app.engine.api.DateStyle
import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.MapUse
import io.github.obhijatra.app.engine.api.RangeStyle
import org.junit.Assert.assertEquals
import org.junit.Test

/** The words of `appearance`, as the browser app reads them. */
class AppearanceTest {
    private val none = Appearance()

    @Test
    fun wordsAskForWhatTheySay() {
        val known = mapOf(
            "numbers" to none.copy(numbers = true),
            "multiline" to none.copy(multiline = true),
            "url" to none.copy(url = true),
            "masked" to none.copy(masked = true),
            "thousands-sep" to none.copy(thousandsSeparator = true),
            "bearing" to none.copy(bearing = true),
            "counter" to none.copy(counter = true),
            "hidden-answer" to none.copy(hidden = true),
            "vertical no-ticks" to none.copy(range = RangeStyle.VERTICAL, noTicks = true),
            "picker" to none.copy(range = RangeStyle.PICKER),
            "rating" to none.copy(range = RangeStyle.RATING),
            "new" to none.copy(capture = CaptureStyle.NEW),
            "new-front" to none.copy(capture = CaptureStyle.FRONT),
            "front" to none.copy(capture = CaptureStyle.FRONT),
            "annotate" to none.copy(capture = CaptureStyle.ANNOTATE),
            "draw" to none.copy(capture = CaptureStyle.DRAW),
            "signature" to none.copy(capture = CaptureStyle.SIGNATURE),
            "no-calendar" to none.copy(date = DateStyle.SPINNER),
            "month-year" to none.copy(date = DateStyle.MONTH_YEAR),
            "year" to none.copy(date = DateStyle.YEAR),
            "ethiopian" to none.copy(calendar = CalendarKind.ETHIOPIAN),
            "coptic" to none.copy(calendar = CalendarKind.COPTIC),
            "islamic" to none.copy(calendar = CalendarKind.ISLAMIC),
            "bikram-sambat" to none.copy(calendar = CalendarKind.BIKRAM_SAMBAT),
            "myanmar" to none.copy(calendar = CalendarKind.MYANMAR),
            "persian" to none.copy(calendar = CalendarKind.PERSIAN),
            "buddhist month-year" to none.copy(calendar = CalendarKind.BUDDHIST, date = DateStyle.MONTH_YEAR),
            "placement-map" to none.copy(map = MapUse.PLACE),
            "maps" to none.copy(map = MapUse.SHOW),
            "minimal" to none.copy(minimal = true),
            "autocomplete" to none.copy(autocomplete = true),
            "minimal search" to none.copy(minimal = true, autocomplete = true, search = null),
            "quick" to none.copy(quick = true),
            "columns" to none.copy(columns = Columns.Automatic),
            "columns-3 quick" to none.copy(columns = Columns.Fixed(3), quick = true),
            "columns-pack" to none.copy(columns = Columns.Packed),
            "columns-99" to none.copy(columns = Columns.Fixed(12)),
            "no-buttons columns-2" to none.copy(noButtons = true, columns = Columns.Fixed(2)),
            "image-map" to none.copy(imageMap = true),
            "likert" to none.copy(likert = true),
            "label" to none.copy(list = ListPart.LABELS),
            "list-nolabel" to none.copy(list = ListPart.BUTTONS),
            "field-list" to none.copy(fieldList = true),
            "table-list" to none.copy(tableList = true),
            "w4 multiline" to none.copy(width = 4, multiline = true),
            // Words of older forms.
            "compact-2" to none.copy(columns = Columns.Fixed(2), noButtons = true),
            "quickcompact" to none.copy(columns = Columns.Automatic, noButtons = true, quick = true),
            "horizontal" to none.copy(columns = Columns.Automatic),
            "horizontal-compact" to none.copy(columns = Columns.Packed),
            "" to none
        )
        for ((text, expected) in known) assertEquals(expected.copy(text = text), AppearanceReader.read(text))
    }

    @Test
    fun whatIsInBracketsStaysTogether() {
        val search = "search('a (b)', 'matches', 'kind', /data/kind)"
        val read = AppearanceReader.read("w2 $search minimal")
        val expected = none.copy(text = read.text, width = 2, search = search, minimal = true, autocomplete = true)
        assertEquals(expected, read)
        val app = "ex:org.example.app(name='a b', n=1)"
        assertEquals(none.copy(text = app, external = app), AppearanceReader.read(app))
    }

    @Test
    fun unknownWordsAreKept() {
        val read = AppearanceReader.read("Minimal my-own")
        assertEquals(none.copy(text = "Minimal my-own", minimal = true, others = listOf("my-own")), read)
        assertEquals(listOf("broken("), AppearanceReader.read("broken(").others)
    }
}
