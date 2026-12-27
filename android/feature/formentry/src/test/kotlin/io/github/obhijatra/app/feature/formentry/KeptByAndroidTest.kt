// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.designsystem.testing.assertNotKept
import io.github.obhijatra.app.core.designsystem.testing.keptByAndroid
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertThrows
import org.junit.Test

/** Android keeps what screens save outside the encrypted store. No part of an answer may be in it. */
internal class KeptByAndroidTest : FormTest() {
    @OptIn(ExperimentalTestApi::class)
    private fun ComposeUiTest.kept(): List<Any> {
        val activity = (this as AndroidComposeUiTest<*>).activity!!
        return runOnUiThread { activity.keptByAndroid() }
    }

    private fun Walk.keepsNothingOf(vararg answers: Any) = assertNotKept(ui.kept(), *answers)

    @Test
    fun `this test finds what is saved, also in a sheet`() = runComposeUiTest {
        setContent {
            DsTheme {
                rememberTextFieldState("Rahima Khatun")
                DsSheet("Year", {}) {
                    val year by rememberSaveable { mutableIntStateOf(1987) }
                    Text("$year")
                }
            }
        }
        waitForIdle()
        val kept = kept()
        assertThrows(AssertionError::class.java) { assertNotKept(kept, "Rahima") }
        assertThrows(AssertionError::class.java) { assertNotKept(kept, 1987) }
        assertNotKept(kept, "Karim", 1988)
    }

    @Test
    fun `the date and the time in an open sheet`() {
        val form = TestForm()
            .ask("born", "When were you born?", "আপনার জন্ম কবে?", "date")
            .ask("start", "When does the market open?", "বাজার কখন খোলে?", "time")
            .ask("moved", "When did you move here?", "কবে এখানে এসেছেন?", "date", appearance = "month-year")
        show(open(form)) {
            type("03/04/1987")
            sign(R.string.common_date_choose)
            sees("April 1987")
            keepsNothingOf(1987, "1987")
            sign(R.string.common_month_previous)
            sees("March 1987")
            keepsNothingOf(1987, "1987")
            openList("29 March 1987")
            next()
            type("21:35")
            sign(R.string.fill_time_choose)
            sees(R.string.android_time_hour)
            keepsNothingOf(21, 35)
            openList("17")
            openList("55")
            keepsNothingOf(17, 55)
            press(R.string.common_done)
            next()
            type("1987")
            openList("Month")
            keepsNothingOf(1987, "1987")
        }
    }

    @Test
    fun `everything that is typed, chosen or looked for`() {
        val state = open(Household.form())
        show(state, TestPhone.with()) {
            goTo("head")
            type("Rahima Khatun")
            goTo("story")
            type("The river took the kitchen")
            goTo("people")
            // Nothing that can be read: it waits for the person to put it right.
            type("44444x")
            goTo("rice")
            type("1250.75")
            goTo("built")
            type("1998")
            goTo("village")
            type("village 59")
            later(1_000)
            keepsNothingOf("Village 59")
            press("Village 59")
            goTo("month")
            openList("In which month?")
            press("Rainwater")
            goTo("place")
            press(R.string.fill_place_type)
            type("23.81234")
            type("90.41234", field = 1)
            goTo("card")
            press(R.string.fill_scan)
            press("Read")
            menu()
            press(R.string.fill_contents)
            // The list begins where the person is, which is below the search.
            ui.onNode(hasScrollToNodeAction()).performScrollToNode(hasSetTextAction())
            type("Bicycle")
            later(1_000)
            keepsNothingOf(
                "Rahima", "river", "44444", "1250", 1998, "1998", "Village 59", "v58", "Rainwater", "23.8", "90.4",
                "HH-0101", "Bicycle"
            )
        }
        state.close()
    }
}
