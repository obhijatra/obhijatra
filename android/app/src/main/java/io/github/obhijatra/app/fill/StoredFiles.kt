// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.feature.formentry.RecordFiles
import io.github.obhijatra.app.sync.device.vault.StoredFile
import io.github.obhijatra.app.sync.device.vault.Vault
import java.io.File
import java.io.InputStream
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext

/**
 * The files of one version of a form, and those of one record, read from the encrypted store in pieces while they are
 * used. Nothing is copied, and nothing readable is written anywhere.
 */
internal class StoredFiles(
    private val vault: Vault,
    private val version: String,
    /** Whose files they are now: a correction takes over those of the record it corrects. */
    private val record: () -> String?
) : RecordFiles {
    /** The name is looked up among those that the form came with. It never becomes a path. */
    override fun formFile(name: String): InputStream? = runBlocking { vault.library.attachment(version, name) }

    override suspend fun openFile(file: AnswerFile): InputStream? =
        find(file.name)?.let { vault.files.content(it.id).stream() }

    suspend fun find(name: String): StoredFile? =
        record()?.let { vault.files.list(it) }.orEmpty().find { it.name == name }
}

/** Reads a form as the engine wants it. */
internal suspend fun FormEngine.load(vault: Vault, version: String, files: RecordFiles, last: String? = null) =
    // Some forms have one and a half million characters.
    withContext(Dispatchers.Default) {
        load(FormSource(vault.library.xform(version).toByteArray(), files::formFile, last))
    }

/** The files of a record that are here, as the engine wants them. */
internal suspend fun Vault.answerFiles(record: String): List<AnswerFile> =
    files.list(record).map { AnswerFile(it.name, it.type, it.size) }

/** Under this name the language is kept in which the person filled in a form last. */
private fun languageOf(form: String) = "language|$form"

internal suspend fun Vault.languageFor(form: String): String? =
    library.setting(languageOf(form))?.takeIf(String::isNotEmpty)

internal suspend fun Vault.setLanguageFor(form: String, language: String) {
    if (languageFor(form) != language) library.setSetting(languageOf(form), language)
}

/** The form's own language that is the one of the app, for people who have not filled in this form yet. */
internal fun FormDefinition.languageLike(app: Locale): String? =
    languages.find { it.tag?.take(2)?.lowercase(Locale.ROOT) == app.language }?.name

/**
 * Empties the app's cache folder; for the start of the app, on a thread that may wait. Nothing here writes answers or
 * photos there, but nobody can promise that for every part of Android. After a crash nothing else would remove it.
 */
fun forgetCache(folder: File) {
    folder.listFiles()?.forEach { it.deleteRecursively() }
}
