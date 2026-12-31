// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.onAllNodesWithText
import io.github.obhijatra.app.capture.place.PlaceState
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.annotation.Config

@Config(sdk = [36])
internal class PlaceWithoutAskingTest : FormTest() {
    private val form = TestForm().notePlace("where").ask("name", "Name", "নাম")

    private fun Walk.record(): String {
        type("Rahima")
        next()
        press(R.string.fill_finalise)
        return host.finished!!.xml
    }

    @Test
    fun `the first place that is exact enough is noted while the person goes on`() {
        val state = open(form)
        show(state, TestPhone.with()) {
            await { !state.needsPlace }
            assertTrue("<where>25.3287123 89.5431456 21.0 12.0</where>" in record())
        }
    }

    @Test
    fun `without the permission the person decides`() {
        val state = open(form)
        show(state, TestPhone.with(PlaceState.NotAllowed)) {
            await { ui.onAllNodesWithText(word(R.string.android_place_go_without)).fetchSemanticsNodes().isNotEmpty() }
            press(R.string.android_place_go_without)
            await { !state.needsPlace }
            assertFalse("<where>2" in record())
        }
    }

    @Test
    fun `a phone that has no place to give does not hold anyone up`() {
        val state = open(form)
        show(state, TestPhone.with(PlaceState.NotPossible)) {
            await { !state.needsPlace }
            misses(R.string.android_place_go_without)
        }
    }
}
