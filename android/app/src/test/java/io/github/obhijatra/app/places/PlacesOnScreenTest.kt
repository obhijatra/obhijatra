// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.places

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class PlacesOnScreenTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()
    private val restoring = StateRestorationTester(compose)
    private var places = Places(Dispatchers.Unconfined)
    private var covered by mutableStateOf(false)

    /** A made-up screen: the name of its place, and a list long enough to be moved. */
    @Composable
    private fun Screen(entry: Entry) {
        var visits by rememberSaveable { mutableStateOf("first visit") }
        Column {
            Text(entry.place.toString())
            Text(visits)
            LazyColumn(Modifier.height(300.dp).testTag("list")) {
                items(List(100) { it }) { Text("row $it", Modifier.height(48.dp)) }
            }
        }
        if (entry.place == Place.Working(WorkPlace.Lists)) visits = "been here"
    }

    @Before
    fun show() {
        restoring.setContent {
            // A new start of the app begins with what the old one has left behind.
            val shown = remember { Places(Dispatchers.Unconfined, places.toText()).also { places = it } }
            DsTheme { PlacesOnScreen(shown, covered) { Screen(it) } }
        }
    }

    private fun act(what: Places.() -> Unit) {
        compose.runOnUiThread { places.what() }
        compose.waitForIdle()
    }

    private fun go(to: WorkPlace) = act { go(Place.Working(to)) }

    private fun assertAt(place: Place) = compose.onNodeWithText(place.toString()).assertIsDisplayed()

    private fun moveListTo(row: Int) = compose.onNodeWithTag("list").performScrollToIndex(row)

    private fun back() {
        compose.runOnUiThread { compose.activity.onBackPressedDispatcher.onBackPressed() }
        compose.waitForIdle()
    }

    @Test
    fun aListIsWhereItWasWhenThePersonComesBack() {
        act { works("a") }
        moveListTo(40)
        go(WorkPlace.Record("r"))
        assertAt(Place.Working(WorkPlace.Record("r")))
        compose.onNodeWithText("row 0").assertIsDisplayed()
        back()
        assertAt(Place.Forms)
        compose.onNodeWithText("row 40").assertIsDisplayed()
        go(Main.OUTBOX)
        compose.onNodeWithText("row 0").assertIsDisplayed()
        go(Main.FORMS)
        compose.onNodeWithText("row 40").assertIsDisplayed()
    }

    @Test
    fun aPlaceThatWasLeftBeginsAnew() {
        act { works("a") }
        go(WorkPlace.Lists)
        moveListTo(40)
        back()
        go(WorkPlace.Lists)
        compose.onNodeWithText("row 0").assertIsDisplayed()
    }

    @Test
    fun theLockTakesEverythingOffTheScreenAtOnce() {
        act { works("a") }
        go(WorkPlace.Lists)
        moveListTo(40)
        compose.mainClock.autoAdvance = false
        compose.runOnUiThread { places.works(null) }
        // One picture later, not after an animation.
        compose.mainClock.advanceTimeByFrame()
        assertAt(Place.Lock)
        compose.onAllNodesWithText(Place.Working(WorkPlace.Lists).toString()).assertCountEquals(0)
        compose.mainClock.autoAdvance = true

        assertFalse("back goes out of the app", compose.activity.onBackPressedDispatcher.hasEnabledCallbacks())
        act { works("a") }
        assertAt(Place.Working(WorkPlace.Lists))
        compose.onNodeWithText("row 40").assertIsDisplayed()
        compose.onNodeWithText("been here").assertIsDisplayed()
    }

    @Test
    fun somebodyElseSeesNothingOfIt() {
        act { works("a") }
        moveListTo(40)
        act { works(null) }
        act { works("b") }
        assertAt(Place.Forms)
        compose.onNodeWithText("row 0").assertIsDisplayed()
    }

    @Test
    fun afterTheAppWasEndedTheScreenIsAsItWas() {
        act { works("a") }
        moveListTo(20)
        go(WorkPlace.Lists)
        moveListTo(40)
        restoring.emulateSavedInstanceStateRestore()
        assertAt(Place.Lock)
        act { works("a") }
        assertAt(Place.Working(WorkPlace.Lists))
        compose.onNodeWithText("row 40").assertIsDisplayed()
        back()
        compose.onNodeWithText("row 20").assertIsDisplayed()
    }

    @Test
    fun coveredShowsNothingAndLeadsNowhere() {
        act { works("a") }
        go(WorkPlace.Lists)
        assertTrue(compose.activity.onBackPressedDispatcher.hasEnabledCallbacks())
        moveListTo(40)
        covered = true
        compose.waitForIdle()
        compose.onAllNodes(hasAnyAncestor(isRoot()) and hasText("", substring = true)).assertCountEquals(0)
        assertFalse(compose.activity.onBackPressedDispatcher.hasEnabledCallbacks())
        covered = false
        compose.waitForIdle()
        compose.onNodeWithText("row 40").assertIsDisplayed()
    }

    @Test
    fun aNewRecordThatBecomesADraftStaysOnTheScreen() {
        act { works("a") }
        go(WorkPlace.NewRecord("f"))
        moveListTo(40)
        act { became(now.value.entry!!, Place.Working(WorkPlace.Draft("d"))) }
        assertAt(Place.Working(WorkPlace.Draft("d")))
        compose.onNodeWithText("row 40").assertIsDisplayed()
    }

    @Test
    fun joiningStandsInFrontOfTheLock() {
        act { begin(Place.Forms) }
        assertAt(Place.Lock)
        act { join(EnrolDestination.Join) }
        assertAt(Place.Joining(EnrolDestination.Join))
        back()
        assertAt(Place.Lock)
    }
}
