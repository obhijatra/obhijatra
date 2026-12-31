// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.offset
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/** A quiet button has no edge to see, so its words stand where the text above them begins. */
@Composable
internal fun QuietButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: DsIcon? = null,
    trailing: DsIcon? = null,
    isDangerous: Boolean = false
) = DsButton(
    text,
    onClick,
    modifier.offset(x = -DsTokens.space12),
    if (isDangerous) ButtonKind.QUIET_DANGER else ButtonKind.QUIET,
    icon,
    trailing
)
