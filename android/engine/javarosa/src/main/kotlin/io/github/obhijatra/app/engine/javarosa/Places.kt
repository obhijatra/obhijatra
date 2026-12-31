// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.instance.TreeReference
import org.javarosa.model.xform.XPathReference

/** Writes the engine's references as the ODK format does. */
internal class Places(private val repeats: Set<String>) {
    /** `/data/hh[2]/name`: with positions in repeats, where there can be more than one. */
    fun path(ref: TreeReference): String = write(ref, hasPositions = true)

    private fun write(ref: TreeReference, hasPositions: Boolean): String {
        val path = StringBuilder()
        val plain = if (hasPositions) StringBuilder() else path
        for (i in 0 until ref.size()) {
            val name = if (ref.getMultiplicity(i) ==
                TreeReference.INDEX_ATTRIBUTE
            ) {
                "@${ref.getName(i)}"
            } else {
                ref.getName(i)
            }
            path.append('/').append(name)
            if (!hasPositions) continue
            plain.append('/').append(name)
            if (plain.toString() in repeats) path.append('[').append(ref.getMultiplicity(i) + 1).append(']')
        }
        return path.toString()
    }

    companion object {
        private val NONE = Places(emptySet())

        /** `/data/hh/name`: the place in the form, whatever the entry. */
        fun generic(ref: TreeReference): String = NONE.write(ref, hasPositions = false)

        /** The engine's reference for `/data/hh/name`. */
        fun refOf(path: String): TreeReference = XPathReference(path).reference as TreeReference

        /** `hh/name`: without the root, as the server names it. */
        fun field(path: String): String = path.substringAfter('/').substringAfter('/', "")
    }
}
