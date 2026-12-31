// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsMark
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/**
 * @property site the name of the organisation, [address] that of its server.
 * @property fingerprint of the server's key, as long as it is; the beginning is enough to compare.
 * @property device the ID by which the server knows this phone.
 * @property lastSync in milliseconds; 0 for never.
 */
@Immutable
data class AboutState(
    val version: String,
    val site: String = "",
    val address: String = "",
    val fingerprint: String = "",
    val device: String = "",
    val lastSync: Long = 0
)

@Composable
fun AboutScreen(state: AboutState, actions: PageActions) {
    val scroll = rememberLazyListState()
    SubScreen(words(R.string.collect_about), actions.back, scroll) {
        RowsPage(scroll) {
            part("name") { Name() }
            part("audit") {
                DsNotice(
                    words(R.string.android_audit_text),
                    tone = Tone.WARNING,
                    heading = words(R.string.android_audit)
                )
            }
            part("facts", below = DsTokens.space8, above = DsTokens.space8) {
                Facts(facts(state), spelt = words(R.string.collect_fingerprint))
            }
            rows(listOf(WorkPlace.NewVersion), { "new version" }) {
                DsRow(words(R.string.collect_update_look), onClick = { actions.go(it) }, margin = DsTokens.spacePage)
            }
            part("privacy", above = DsTokens.space16) {
                DsHeading(words(R.string.android_privacy))
                Text(words(R.string.android_privacy_text), style = DsType.body)
            }
            part("licence", below = DsTokens.space8, above = DsTokens.space8) {
                DsHeading(words(R.string.android_own_licence))
                Text(words(R.string.android_own_licence_text), style = DsType.body)
            }
            rows(listOf(WorkPlace.Licences), { "licences" }) {
                DsRow(
                    words(R.string.android_licences_others),
                    supporting = words(R.string.collect_licences_show),
                    icon = DsIcons.Description,
                    onClick = { actions.go(it) }
                )
            }
        }
    }
}

@Composable
private fun Name() = Row(
    Modifier.padding(vertical = DsTokens.space8).semantics(mergeDescendants = true) {},
    Arrangement.spacedBy(DsTokens.space16),
    Alignment.CenterVertically
) {
    DsMark(size = 64.dp)
    Column(Modifier.weight(1f)) {
        Text(words(R.string.common_product_name), style = DsType.headlineS)
        Quiet(words(R.string.collect_about_what))
    }
}

@Composable
private fun facts(state: AboutState): List<Pair<String, String>> {
    val lastSync = if (state.lastSync == 0L) {
        words(R.string.collect_never)
    } else {
        formats().dateTime(state.lastSync, DateStyle.SHORT)
    }
    return listOf(
        words(R.string.collect_version) to state.version,
        words(R.string.collect_organisation) to state.site,
        words(R.string.collect_server_address) to state.address,
        words(R.string.collect_fingerprint) to state.fingerprint.take(12).chunked(4).joinToString(" "),
        words(R.string.collect_device_id) to state.device,
        words(R.string.collect_last_exchange) to lastSync
    ).filter { it.second.isNotEmpty() }
}

/** A piece of a long text, which is slow to draw as a whole. @property heading the name of what follows. */
@Immutable
data class Paragraph(val text: String, val heading: Boolean = false)

/** @param notices what the licences of others ask to show. */
@Composable
fun LicencesScreen(notices: Loaded<List<Paragraph>>, actions: PageActions) {
    val scroll = rememberLazyListState()
    SubScreen(words(R.string.android_licences_others), actions.back, scroll) {
        RowsPage(scroll) {
            part("intro") { Quiet(words(R.string.collect_licences_text)) }
            when (notices) {
                is Loaded.Here -> items(notices.it.size, { it }) { i -> Notice(notices.it[i]) }

                is Loaded.Failed -> part("failed") {
                    DsNotice(
                        words(R.string.collect_licences_failed),
                        tone = Tone.WARNING,
                        action = words(R.string.common_try_again),
                        onAction = actions.retry
                    )
                }

                Loaded.Soon -> item("soon") { WhenHere(notices, actions.retry) {} }
            }
        }
    }
}

@Composable
private fun Notice(piece: Paragraph) = Column(
    Modifier.pageWidth().padding(horizontal = DsTokens.spacePage).padding(bottom = DsTokens.space12)
) {
    if (piece.heading) {
        DsHeading(piece.text, Modifier.padding(top = DsTokens.space16))
    } else {
        Text(piece.text, style = DsType.caption)
    }
}
