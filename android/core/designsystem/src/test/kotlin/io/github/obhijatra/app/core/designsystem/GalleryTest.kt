// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.runtime.Composable
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.showIn
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Shows every part in every look and checks it for everyone. The pictures are in build/outputs/roborazzi/: look at
 * them after a change.
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class GalleryTest {
    /** As a phone shows it. */
    private fun screen(name: String, before: ComposeUiTest.() -> Unit = {}, content: @Composable () -> Unit) {
        for (look in Look.All) showIn(look, name, before = before, content = content)
    }

    /** On a screen so long that nothing has to be scrolled. */
    private fun parts(name: String, content: @Composable () -> Unit) {
        for (look in Look.All) {
            showIn(
                look.copy(height = if (look.fontScale > 1) 3200 else 1500),
                name,
                content = content
            )
        }
    }

    @Test
    fun type() = parts("type") { TypeGallery() }

    @Test
    fun buttons() = parts("buttons") { ButtonGallery() }

    @Test
    fun choices() = parts("choices") { ChoiceGallery() }

    @Test
    fun fields() = parts("fields") { FieldGallery() }

    @Test
    fun notices() = parts("notices") { NoticeGallery() }

    @Test
    fun home() = screen("home") { HomeGallery() }

    @Test
    fun homeScrolledToItsEnd() = screen("home-end", { onNodeWithTag("last").performScrollTo() }) { HomeGallery() }

    @Test
    fun menu() = screen(
        "menu",
        { onNode(hasContentDescription("More options") or hasContentDescription("আরও বিকল্প")).performClick() }
    ) { HomeGallery() }

    @Test
    fun fieldInUse() =
        screen("field-in-use", { onAllNodes(hasSetTextAction())[0].performClick() }) { QuestionGallery() }

    @Test
    fun empty() = screen("empty") { EmptyGallery() }

    @Test
    fun question() = screen("question") { QuestionGallery() }

    @Test
    fun pin() = screen("pin") { PinGallery(confirm = false) }

    @Test
    fun longPin() = screen("pin-long") { PinGallery(confirm = true) }

    @Test
    fun sheet() = screen("sheet") { SheetGallery() }

    @Test
    fun dialog() = screen("dialog") { DialogGallery() }

    @Test
    fun snackbar() = screen("snackbar") { SnackbarGallery() }
}
