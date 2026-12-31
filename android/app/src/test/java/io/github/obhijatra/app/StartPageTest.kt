// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.showIn
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class StartPageTest {
    @Test
    fun aFailedStartCanBeReadByEveryone() {
        for (look in Look.All) showIn(look, "start-failed") { StartFailedPage("storage_full") {} }
    }

    @Test
    fun soCanASlowOne() {
        for (look in listOf(Look.English, Look.BanglaSmallLarge)) showIn(look, "starting") { StartingPage() }
    }
}
