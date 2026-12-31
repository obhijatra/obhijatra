// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/** Everything that few people need every day. */
internal class MoreHolder(desk: Desk, scope: CoroutineScope) : MainHolder {
    override val frame = desk.frame

    val state: StateFlow<MoreState> =
        desk.state(scope, MoreState("", ""), desk.session.now, desk.forms.shown, desk.earlier) { now, forms, earlier ->
            MoreState(
                person = now.person?.name.orEmpty(),
                site = now.person?.siteName.orEmpty(),
                lists = forms.orNull()?.lists == true,
                earlier = earlier.isNotEmpty(),
                others = now.people.size > 1
            )
        }
}
