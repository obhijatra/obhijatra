// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsMenu
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.MenuItem
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.RepeatNode

/** The name of a repeat, how many entries it has, and what can be done with them. */
@Composable
internal fun AboutRepeat(form: FillState, repeat: RepeatNode, isAlone: Boolean, focuses: Focuses, modifier: Modifier) {
    val context = LocalContext.current
    val count = repeat.entries.size
    val to = if (isAlone) focuses.top else focuses.words(repeat.id)
    Column(modifier, Arrangement.spacedBy(DsTokens.space8)) {
        val named = Modifier.readable(focuses, to).semantics { heading() }
        val label = repeat.label?.takeIf { it.said() != null }
        if (label == null) {
            Text(context.entryName(null), named, style = DsType.title)
        } else {
            FormWords(label, named, DsType.title)
        }
        MediaBlock(form.gallery, repeat.media, label?.plain.orEmpty())
        val about = when {
            !isAlone && count > 0 -> null
            repeat.canChange -> if (count > 0) R.string.fill_entries_how else R.string.fill_entries_none
            else -> if (count > 0) R.string.fill_entries_fixed else R.string.fill_entries_none_fixed
        }
        about?.let { Text(words(it, "n" to count), color = Ds.colours.muted, style = DsType.body) }
        if (repeat.setAside > 0) DsNotice(words(R.string.fill_entries_aside, "n" to repeat.setAside))
    }
}

/** One entry in the overview: its name, its first answers and how it stands. [button] is for what is pressed. */
@Composable
internal fun EntryCard(form: FillState, repeat: RepeatNode, entry: EntryNode, modifier: Modifier, button: Modifier) {
    val context = LocalContext.current
    val title = context.entryTitle(entry, repeat.label)
    val details = form.entries.details(entry)
    LaunchedEffect(entry.id) { if (details == null) form.entries.look(entry.id) }
    Box(modifier) {
        DsCard(button, onClick = { form.goTo(entry.id) }) {
            // The menu stands beside the title, over the card: a button inside a button confuses screen readers.
            val besideMenu = if (repeat.canChange) Modifier.padding(end = DsTokens.space32) else Modifier
            Text(title, besideMenu, style = DsType.titleS)
            val said = details?.let { summary(context, it, entry.label.said()) }
            if (!said.isNullOrEmpty()) Text(said, color = Ds.colours.muted, style = DsType.body)
            details?.let { EntryStatus(it) }
        }
        if (repeat.canChange) {
            EntryMenu(
                form,
                repeat,
                entry,
                title,
                Modifier.align(Alignment.TopEnd).padding(DsTokens.space4)
            )
        }
    }
}

/** The title often holds the first answer. */
private fun summary(context: Context, details: EntryDetails, title: String?): String = details.first
    .map(context::said)
    .filter { it.isNotEmpty() && title?.contains(it) != true }
    .take(3)
    .joinToString(" · ")

@Composable
private fun EntryStatus(details: EntryDetails) = when {
    details.problems > 0 -> DsStatus(
        words(R.string.fill_entry_problems, "n" to details.problems),
        tone = Tone.ERROR,
        icon = DsIcons.Error
    )

    details.missing > 0 || details.answers == 0 ->
        DsStatus(words(R.string.fill_entry_unfinished), icon = DsIcons.HourglassEmpty)

    else -> DsStatus(
        words(R.string.fill_entry_complete, "n" to details.answers),
        tone = Tone.SUCCESS,
        icon = DsIcons.CheckCircle
    )
}

@Composable
private fun EntryMenu(form: FillState, repeat: RepeatNode, entry: EntryNode, title: String, modifier: Modifier) =
    DsMenu(
        listOfNotNull(
            MenuItem(words(R.string.fill_entry_change), DsIcons.Edit) { form.goTo(entry.id) }.takeUnless {
                form.isShared
            },
            MenuItem(words(R.string.fill_entry_delete, "title" to title), DsIcons.Delete, dangerous = true) {
                form.entries.askToRemove(entry, repeat.label)
            }
        ),
        modifier,
        words(R.string.fill_entry_options, "title" to title)
    )

/** The heading of an entry whose questions stand on the page themselves. */
@Composable
internal fun EntryHeading(form: FillState, repeat: RepeatNode, entry: EntryNode, focuses: Focuses, modifier: Modifier) {
    val title = LocalContext.current.entryTitle(entry, repeat.label)
    Row(modifier, verticalAlignment = Alignment.CenterVertically) {
        val named = Modifier.weight(1f).readable(focuses, focuses.words(entry.id)).semantics { heading() }
        Text(title, named, style = DsType.titleS)
        if (repeat.canChange) EntryMenu(form, repeat, entry, title, Modifier)
    }
}

@Composable
internal fun AddEntry(form: FillState, repeat: RepeatNode, modifier: Modifier, button: Modifier) = Box(modifier) {
    val name = LocalContext.current.entryName(repeat.label)
    DsButton(
        words(R.string.fill_entry_add, "label" to name),
        { form.entries.add(repeat.id) },
        button,
        kind = ButtonKind.TONAL,
        icon = DsIcons.Add,
        wide = true
    )
}
