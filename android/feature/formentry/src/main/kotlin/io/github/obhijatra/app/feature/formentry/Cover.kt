// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.engine.api.NodeId

/** What covers the form for a moment, with the way back to it. It is kept here so that turning the phone keeps it. */
internal sealed interface Cover {
    /** All questions, to jump to one. */
    data object Contents : Cover

    sealed interface OfQuestion : Cover {
        val question: NodeId
    }

    /** The choices of a long list, to search. */
    data class Choices(override val question: NodeId) : OfQuestion

    data class Camera(override val question: NodeId) : OfQuestion

    data class Scanner(override val question: NodeId) : OfQuestion

    /** A drawing, a signature or marks on a photo. */
    class Sketch(override val question: NodeId) : OfQuestion {
        val sheet = Sheet()
    }
}
