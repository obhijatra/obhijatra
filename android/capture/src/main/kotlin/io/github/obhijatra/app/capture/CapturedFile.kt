// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import java.io.ByteArrayInputStream
import java.io.IOException
import java.io.InputStream

/**
 * A photo that was taken or a file that was chosen, ready to go into a record. Nothing of it is written to the phone's
 * memory unencrypted, so nothing has to be deleted when it is not wanted after all.
 */
interface CapturedFile {
    /** The name the file had where it was chosen; null for a photo taken here. */
    val name: String?

    /** For example image/jpeg; application/octet-stream when nobody knows. */
    val type: String

    /** In bytes; null when the app that keeps the file does not say. */
    val size: Long?

    /** Opens it from its beginning, as often as needed. Never on the main thread. */
    @Throws(IOException::class)
    fun open(): InputStream
}

internal class FileInMemory(val bytes: ByteArray, override val type: String, override val name: String? = null) :
    CapturedFile {
    override val size = bytes.size.toLong()

    override fun open() = ByteArrayInputStream(bytes)
}

internal const val JPEG = "image/jpeg"
internal const val PNG = "image/png"
