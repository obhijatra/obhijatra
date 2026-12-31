// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import android.icu.text.BreakIterator
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDivider
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import java.util.Locale

/**
 * Whose PIN is asked for. [onChange] is there when others use this phone too.
 *
 * @param middle for above the keys; otherwise this stands at the left edge, as the text below it does.
 */
@Composable
internal fun Who(person: PersonName, middle: Boolean, onChange: (() -> Unit)?) {
    Column(
        Modifier.fillMaxWidth().padding(bottom = if (middle) DsTokens.space8 else 0.dp),
        Arrangement.spacedBy(DsTokens.space8),
        if (middle) Alignment.CenterHorizontally else Alignment.Start
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Initials(person.name)
            Column {
                Text(person.toRead(), style = DsType.titleS)
                Text(person.site, color = Ds.colours.muted, style = DsType.caption)
            }
        }
        if (onChange != null) DsButton(words(R.string.collect_someone_else), onChange, icon = DsIcons.Group)
    }
}

@Composable
private fun PersonName.toRead(): String = if (damaged) words(R.string.collect_damaged_name) else name

@Composable
private fun Initials(name: String) {
    val letters = remember(name) { initials(name) }
    val size = 44.dp * LocalDensity.current.fontScale.coerceIn(1f, 1.6f)
    Box(
        Modifier.size(size).background(Ds.colours.tonal, DsShapes.full).clearAndSetSemantics {},
        contentAlignment = Alignment.Center
    ) {
        if (letters.isEmpty()) {
            DsIcon(DsIcons.Person, colour = Ds.colours.onTonal)
        } else {
            Text(letters, color = Ds.colours.onTonal, softWrap = false, style = DsType.label)
        }
    }
}

/**
 * The first letters of the first and the last name. What people read as one letter is often several characters in
 * Bangla, such as "রা" and "ক্ষ".
 */
internal fun initials(name: String): String {
    val parts = name.trim().split(Regex("\\s+")).filter(String::isNotEmpty)
    val letters = BreakIterator.getCharacterInstance(Locale.ROOT)
    return listOfNotNull(parts.firstOrNull(), parts.lastOrNull().takeIf { parts.size > 1 }).joinToString("") {
        letters.setText(it)
        it.substring(0, letters.next())
    }.uppercase(Locale.ROOT)
}

@Composable
internal fun PeopleSheet(
    people: List<PersonName>,
    chosen: String,
    onChoose: (String) -> Unit,
    onAdd: () -> Unit,
    onDismiss: () -> Unit
) {
    DsSheet(words(R.string.collect_who), onDismiss) {
        Column {
            for (person in people) {
                val here = person.id == chosen
                DsRow(
                    person.toRead(),
                    supporting = person.site,
                    icon = DsIcons.Person,
                    onClick = { onChoose(person.id) },
                    margin = 0.dp,
                    end = if (here) ({ Chosen() }) else null
                )
                DsDivider()
            }
            DsRow(
                words(R.string.collect_add_person),
                Modifier.padding(top = DsTokens.space8),
                supporting = words(R.string.collect_add_person_note),
                icon = DsIcons.PersonAdd,
                onClick = onAdd,
                margin = 0.dp
            )
        }
    }
}

@Composable
private fun Chosen() {
    val said = words(R.string.collect_chosen)
    DsIcon(DsIcons.Check, Modifier.semantics { contentDescription = said }, colour = Ds.colours.primary)
}
