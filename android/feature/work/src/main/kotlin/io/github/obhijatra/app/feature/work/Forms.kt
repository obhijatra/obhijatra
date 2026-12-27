// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.runtime.Immutable
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import java.text.Normalizer
import java.util.Locale

/** What the person has to be asked about the keys of a form that is encrypted end to end. */
enum class KeyQuestion {
    NONE,

    /** Nobody has accepted any keys yet; until then no record can be begun. */
    FIRST,

    /** The server names other keys. The accepted ones go on being used. */
    KEYS,

    /** The server says that it may read the records from now on. The accepted keys go on being used. */
    OPENED,

    /** The server names no key at all: nothing to accept, only to report. */
    NONE_LEFT;

    companion object {
        /** From the word of the device layer: "" is [NONE]. */
        fun of(code: String): KeyQuestion = entries.find { it.name.lowercase() == code } ?: NONE
    }
}

/**
 * A form that the person has been given.
 *
 * @property project the ID of its project.
 * @property version the version that is on this phone, as the office calls it.
 * @property open it takes new records; otherwise what was begun can still be finished.
 * @property ready a version is here in full.
 * @property missing bytes still to be fetched for the newest version.
 * @property lacksLargeFile among them is a file that is large enough to wait for Wi-Fi.
 * @property endToEnd only the holders of its keys can read its records.
 * @property hasKeys the person has accepted keys for it.
 */
@Immutable
data class FormItem(
    val id: String,
    val name: FormName,
    val project: String,
    val version: String,
    val open: Boolean = true,
    val ready: Boolean = true,
    val missing: Long = 0,
    val lacksLargeFile: Boolean = false,
    val endToEnd: Boolean = false,
    val keys: KeyQuestion = KeyQuestion.NONE,
    val hasKeys: Boolean = false
)

/**
 * What stands under the name of a form: what is wrong with it, or which version it is.
 *
 * @param held large files of forms wait for Wi-Fi now.
 */
internal fun Context.note(form: FormItem, held: Boolean = false): String = when {
    !form.ready && form.lacksLargeFile && held -> words(R.string.collect_state_wifi)

    !form.ready && form.missing > 0 -> words(R.string.collect_form_coming, "size" to formats.bytes(form.missing))

    !form.ready -> words(R.string.collect_form_coming_list)

    !form.open -> words(R.string.collect_form_closing)

    form.keys == KeyQuestion.FIRST -> words(R.string.collect_form_keys_first)

    form.keys == KeyQuestion.NONE_LEFT -> words(R.string.collect_form_keys_none)

    else -> listOfNotNull(
        words(R.string.collect_form_version, "version" to formats.digits(form.version.ifEmpty { "1" })),
        when {
            form.lacksLargeFile && held -> words(R.string.android_form_newer_wifi)
            form.missing > 0 -> words(R.string.collect_form_newer)
            else -> null
        },
        words(R.string.collect_form_e2ee).takeIf { form.endToEnd }
    ).joinToString(" · ")
}

/**
 * Where pressing a form leads: nowhere while nothing can be begun with it, or with an app that is [tooOld]. If large
 * files of forms are [held], the page of a form that lacks one offers to fetch it all the same.
 */
internal fun FormItem.leadsTo(tooOld: Boolean = false, held: Boolean = false): WorkPlace? = when {
    tooOld || !open || (!ready && !(lacksLargeFile && held)) -> null
    keys == KeyQuestion.FIRST -> WorkPlace.Keys(id)
    keys == KeyQuestion.NONE_LEFT && !hasKeys -> null
    else -> WorkPlace.NewRecord(id)
}

internal data class ProjectForms(val id: String, val name: String, val forms: List<FormItem>)

/**
 * Forms under the names of their projects, which [projects] holds by their ID. What can be filled in comes before
 * what is ending.
 */
internal fun byProject(forms: List<FormItem>, projects: Map<String, String>): List<ProjectForms> = forms
    .groupBy { it.project }
    .map { (id, theirs) -> ProjectForms(id, projects[id].orEmpty(), theirs.sortedBy { !it.open }) }
    .sortedBy { fold(it.name) }

/** Whether a name holds what somebody typed. Capitals do not matter, nor how a letter is put together. */
internal fun matches(name: String, search: String): Boolean = fold(search.trim()) in fold(name)

/** Whether a record is called by what somebody typed, or its form is. */
internal fun matches(title: String, form: FormName?, search: String, language: String): Boolean =
    matches("$title ${form?.calledIn(language).orEmpty()}", search)

internal fun Context.matches(title: String, form: FormName?, search: String): Boolean =
    matches(title, form, search, resources.configuration.locales[0].language)

private fun fold(text: String) = Normalizer.normalize(text, Normalizer.Form.NFC).lowercase(Locale.ROOT)
