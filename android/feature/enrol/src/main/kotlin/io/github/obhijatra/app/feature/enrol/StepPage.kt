// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/**
 * Where somebody is on the way to their first form. The first person on a phone has four steps: language, joining,
 * PIN and fetching the forms; everyone after them has three.
 */
data class Step(val n: Int, val of: Int)

@Composable
internal fun Step.text(): String = words(R.string.android_step, "n" to n, "of" to of)

/**
 * A page of joining: the bar says how far one has come, and the page begins with what it is about.
 *
 * @param onBack for the arrow and for Android's own way back; null where nothing lies behind.
 */
@Composable
internal fun StepPage(
    step: Step,
    heading: String,
    onBack: (() -> Unit)?,
    actions: (@Composable () -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit
) {
    val scroll = rememberScrollState()
    BackHandler(onBack != null) { onBack?.invoke() }
    DsScreen(
        topBar = {
            DsTopBar(step.text(), screen = heading, leave = onBack?.let { Leave.BACK }, onLeave = { onBack?.invoke() })
        },
        scroll = scroll,
        actions = actions
    ) {
        DsPage(scroll = scroll) {
            Text(heading, Modifier.semantics { heading() }, style = DsType.headlineS)
            content()
        }
    }
}
