// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** The app's mark: a way with a beginning and an end. The name stands beside it, so it says nothing itself. */
@Composable
fun DsMark(modifier: Modifier = Modifier, size: Dp = 72.dp) {
    Box(
        modifier.size(size).background(Ds.colours.primary, RoundedCornerShape(percent = 22)),
        contentAlignment = Alignment.Center
    ) {
        Icon(painterResource(R.drawable.ds_mark), null, Modifier.size(size), tint = Ds.colours.onPrimary)
    }
}
