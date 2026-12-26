// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

import java.io.InputStream
import java.util.ServiceLoader

/**
 * Forms as the screens see them (ADR-18 D7.1). The rest of the app knows only this facade; the form engine
 * behind it stays inside android/engine/javarosa (ADR-18 D2.2).
 *
 * Every `suspend` function here and on what it returns may be called from any thread, also from the main thread:
 * the work is done elsewhere, one call at a time. Everything returned is immutable.
 */
interface FormEngine {
    /**
     * Reads a form and its lists.
     *
     * @throws FormException when the form cannot be filled in; its code and details say why.
     */
    suspend fun load(source: FormSource): FormDefinition

    companion object {
        /** The engine that is built into the app. */
        fun find(): FormEngine = ServiceLoader.load(FormEngine::class.java, FormEngine::class.java.classLoader)
            .iterator()
            .next()
    }
}

/** A form as it came from the server. */
class FormSource(
    /** The form's XML. Not changed here, and must not be changed by others while the definition is in use. */
    val xform: ByteArray,
    val files: FormFiles = FormFiles.NONE,
    /** The record of this form that was finalised last on this phone, for forms that begin with its answers. */
    val lastSaved: String? = null
)

/** The files that came with a form, such as lists of choices. */
fun interface FormFiles {
    /**
     * Opens the file with exactly this name, or gives null when there is none. The name comes from the form, so
     * it must be looked up among the form's own files and never be used as a path. Called on a thread that may
     * wait; the stream is read and closed there.
     */
    fun open(name: String): InputStream?

    companion object {
        val NONE = FormFiles { null }
    }
}
