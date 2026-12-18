// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.engine.api.FormRefusedException
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RefusalReason
import java.io.ByteArrayInputStream
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.javarosa.core.model.FormDef
import org.javarosa.core.model.instance.InstanceInitializationFactory
import org.javarosa.core.services.PropertyManager
import org.javarosa.form.api.FormEntryController
import org.javarosa.form.api.FormEntryModel
import org.javarosa.model.xform.XFormsModule
import org.javarosa.xform.parse.XFormParseException
import org.javarosa.xform.parse.XFormParser
import org.javarosa.xform.util.XFormUtils

/**
 * The facade's JavaRosa implementation (ADR-18 D2, D7.1). Every JavaRosa call runs through
 * [EngineDispatcher], one at a time. Rule for this module: name every JavaRosa type explicitly
 * (no inferred JavaRosa types), so the import list is the touchpoint list (ENGINE-TOUCHPOINTS.md).
 */
class JavaRosaFormEngine : FormEngine {
    override suspend fun open(formXml: ByteArray): FormSession {
        // A private copy: the bytes JavaRosa parses are exactly the bytes the safety checks passed,
        // even if the caller changes its own array afterwards.
        val bytes = formXml.copyOf()
        // The safety checks never touch JavaRosa, and run off the caller's thread.
        withContext(Dispatchers.Default) { FormGuard.check(bytes) }
        return EngineDispatcher.run {
            registerOnce()
            val formDef: FormDef = parse(bytes)
            val controller = FormEntryController(FormEntryModel(formDef))
            try {
                formDef.initialize(true, InstanceInitializationFactory())
            } catch (e: RuntimeException) {
                // For example a calculation calling a function the engine does not support. The block
                // never pauses, so no coroutine cancellation can be caught here.
                throw FormRefusedException(RefusalReason.CANNOT_START, e.message ?: e.javaClass.name, e)
            }
            JavaRosaFormSession(controller)
        }
    }

    private fun parse(formXml: ByteArray): FormDef {
        try {
            // JavaRosa reads the bytes as UTF-8, which is what FormGuard checked.
            return XFormUtils.getFormFromInputStream(ByteArrayInputStream(formXml))
                ?: throw FormRefusedException(RefusalReason.NOT_AN_XFORM, "the engine returned no form")
        } catch (e: XFormParser.ParseException) {
            throw FormRefusedException(RefusalReason.NOT_AN_XFORM, e.message ?: "parse error", e)
        } catch (e: XFormParseException) {
            throw FormRefusedException(RefusalReason.NOT_AN_XFORM, e.message ?: "parse error", e)
        } catch (e: RuntimeException) {
            // JavaRosa reports some unreadable documents with other errors: for example well-formed XML
            // that is not an XForm ends in a NullPointerException inside its parser.
            throw FormRefusedException(RefusalReason.NOT_AN_XFORM, e.message ?: e.javaClass.name, e)
        }
    }

    private companion object {
        /** Read and written only inside EngineDispatcher.run, which runs one task at a time. */
        @Volatile
        private var registered = false

        /**
         * Once per process: JavaRosa's serialisation helpers (as its own test helper registers them),
         * and [NoDeviceProperties], so that a form asking for device details (jr:preload="property",
         * or property()) opens with those left empty instead of failing for want of a storage factory.
         */
        fun registerOnce() {
            if (!registered) {
                PropertyManager.setPropertyManager(NoDeviceProperties)
                XFormsModule().registerModule()
                registered = true
            }
        }
    }
}
