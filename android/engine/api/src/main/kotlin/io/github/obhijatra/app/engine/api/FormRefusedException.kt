// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** Why a form was refused. The names are stable: tests and logs use them. */
enum class RefusalReason {
    /** A document type declaration or an entity declaration (ADR-18 D7.6a; test plan TM-03). */
    DOCTYPE,

    /** Not UTF-8 text: UTF-16 or UTF-32, invalid bytes, or a NUL character. */
    NOT_UTF8,

    /** The engine could not read it as an XForm. */
    NOT_AN_XFORM
}

/** A form was refused; [reason] says why. */
class FormRefusedException(val reason: RefusalReason, detail: String) : Exception("Refused (${reason.name}): $detail")
