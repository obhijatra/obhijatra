// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/**
 * Opens forms for filling (ADR-18 D7.1). The rest of the app sees only this facade; the form
 * engine behind it (JavaRosa today) stays inside android/engine/javarosa (ADR-18 D2.2).
 *
 * Wave 1 step 1 offers only what the first engine tests need: open a form from its XML, move
 * forward and back, and answer a select-one question. Drafts, editing, validation, repeats and
 * languages come with S-18-2.
 */
interface FormEngine {
    /**
     * Checks [formXml] (the form's XML, as bytes), parses it and starts a new, empty record.
     *
     * @throws FormRefusedException if the form is refused. A refusal by the safety checks happens
     *   before the engine sees any of the form.
     */
    suspend fun open(formXml: ByteArray): FormSession
}
