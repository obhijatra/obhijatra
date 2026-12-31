// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.files

import android.content.ContentResolver
import android.net.Uri
import android.provider.OpenableColumns
import android.webkit.MimeTypeMap
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.TooLargeHere
import io.github.obhijatra.app.capture.picture.PictureElsewhere
import io.github.obhijatra.app.capture.picture.PictureWish
import io.github.obhijatra.app.capture.picture.UnknownPicture
import io.github.obhijatra.app.capture.picture.cleanPicture
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** What came of choosing a file. */
sealed interface Choice {
    /**
     * The file stays where it is and can be read as long as the app is running; what the record needs of it has to be
     * copied soon.
     */
    class Chosen(val file: CapturedFile) : Choice

    class Refused(val problem: FileProblem) : Choice
}

enum class FileProblem {
    WrongKind,
    Empty,
    TooLarge,

    /** A picture that has to be made smaller, and has no room in the memory of this phone for that. */
    TooLargeHere,

    /** A picture that this phone cannot read, so what is hidden in it cannot be taken out either. */
    UnknownPicture,

    /** The app that keeps the file did not give it: no connection, or the file is gone. */
    Unreadable,

    /** The phone has no window for choosing files. */
    NoWindow
}

/** What a question wants of a file. */
internal class FileWish(val accept: Accept, val picture: PictureWish?, val maxBytes: Long?)

/** Looks at the file that the person chose and, if it is a photo and that is wished, cleans it. */
internal suspend fun look(resolver: ContentResolver, uri: Uri, wish: FileWish): Choice = withContext(Dispatchers.IO) {
    try {
        val found = found(resolver, uri)
        if (!wish.accept.takes(found.name, found.type)) return@withContext Choice.Refused(FileProblem.WrongKind)
        val file = if (wish.picture != null && found.type.startsWith("image/")) {
            cleanPicture(PictureElsewhere(resolver, uri), wish.picture, found.name)
        } else {
            found
        }
        val size = file.size
        when {
            size == 0L -> Choice.Refused(FileProblem.Empty)
            size != null && wish.maxBytes != null && size > wish.maxBytes -> Choice.Refused(FileProblem.TooLarge)
            else -> Choice.Chosen(file)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (_: UnknownPicture) {
        Choice.Refused(FileProblem.UnknownPicture)
    } catch (_: TooLargeHere) {
        Choice.Refused(FileProblem.TooLargeHere)
    } catch (_: IOException) {
        Choice.Refused(FileProblem.Unreadable)
    } catch (_: RuntimeException) {
        // Another app answers these questions, and its mistakes arrive here as any kind of exception.
        Choice.Refused(FileProblem.Unreadable)
    }
}

private class FoundFile(
    private val resolver: ContentResolver,
    private val uri: Uri,
    override val name: String?,
    override val type: String,
    override val size: Long?
) : CapturedFile {
    override fun open() = PictureElsewhere(resolver, uri).open()
}

private fun found(resolver: ContentResolver, uri: Uri): FoundFile {
    var name: String? = null
    var size: Long? = null
    val columns = arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE)
    resolver.query(uri, columns, null, null, null)?.use { row ->
        if (row.moveToFirst()) {
            fun column(of: String) = row.getColumnIndex(of).takeIf { it >= 0 && !row.isNull(it) }
            name = column(OpenableColumns.DISPLAY_NAME)?.let(row::getString)
            size = column(OpenableColumns.SIZE)?.let(row::getLong)
        }
    }
    val type = resolver.getType(uri) ?: name?.let { typeOf(it.substringAfterLast('.', "")) }
    return FoundFile(resolver, uri, name, type ?: "application/octet-stream", size)
}

internal fun typeOf(extension: String): String? =
    MimeTypeMap.getSingleton().getMimeTypeFromExtension(extension.lowercase())
