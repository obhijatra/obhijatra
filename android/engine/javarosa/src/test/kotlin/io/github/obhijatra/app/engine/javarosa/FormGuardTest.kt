// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormRefusedException
import io.github.obhijatra.app.engine.api.RefusalReason
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.fail
import org.junit.Test

/** Forms refused BEFORE JavaRosa sees them (ADR-18 D7.6a; test plan TM-03), and controls that open. */
class FormGuardTest {
    private val utf8Bom = byteArrayOf(0xEF.toByte(), 0xBB.toByte(), 0xBF.toByte())

    /** Opens [bytes] and returns the refusal; also proves JavaRosa ran no task for it. */
    private fun refusal(bytes: ByteArray): RefusalReason {
        val before = EngineDispatcher.probe.calls
        try {
            runBlocking { JavaRosaFormEngine().open(bytes).close() }
        } catch (refused: FormRefusedException) {
            assertEquals("JavaRosa must not see a refused form", before, EngineDispatcher.probe.calls)
            return refused.reason
        }
        fail("The form was opened; it must be refused.")
        error("unreachable")
    }

    @Test
    fun trapDoctypeIsRefused() {
        assertEquals(RefusalReason.DOCTYPE, refusal(TestForms.consentWithDoctype.toByteArray()))
    }

    @Test
    fun trapLowerCaseDoctypeIsRefused() {
        // No entity declaration here, so only the DOCTYPE check can catch it.
        val text = TestForms.consent.replaceFirst("<h:html", "<!doctype h:html>\n<h:html")
        assertEquals(RefusalReason.DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapMixedCaseDoctypeIsRefused() {
        val text = TestForms.consent.replaceFirst("<h:html", "<!DocType h:html>\n<h:html")
        assertEquals(RefusalReason.DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapLowerCaseEntityIsRefused() {
        // No DOCTYPE here, so only the entity check can catch it.
        val text = TestForms.consent.replaceFirst("<h:html", "<!entity x \"y\">\n<h:html")
        assertEquals(RefusalReason.DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapDoctypeAfterUtf8ByteOrderMarkIsRefused() {
        assertEquals(RefusalReason.DOCTYPE, refusal(utf8Bom + TestForms.consentWithDoctype.toByteArray()))
    }

    @Test
    fun trapDoctypeInsideACommentIsRefused() {
        val text = TestForms.consent.replaceFirst("<h:html", "<!-- <!DOCTYPE x> -->\n<h:html")
        assertEquals(RefusalReason.DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapEntityDeclarationWithoutDoctypeIsRefused() {
        val text = TestForms.consent.replaceFirst("<h:html", "<!ENTITY x \"y\">\n<h:html")
        assertEquals(RefusalReason.DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapUtf16WithByteOrderMarkIsRefused() {
        assertEquals(RefusalReason.NOT_UTF8, refusal(TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16)))
        assertEquals(RefusalReason.NOT_UTF8, refusal(TestForms.consent.toByteArray(Charsets.UTF_16)))
    }

    @Test
    fun trapUtf16LittleEndianWithByteOrderMarkIsRefused() {
        val bytes = byteArrayOf(0xFF.toByte(), 0xFE.toByte()) +
            TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16LE)
        assertEquals(RefusalReason.NOT_UTF8, refusal(bytes))
    }

    @Test
    fun trapUtf16WithoutByteOrderMarkIsRefused() {
        assertEquals(RefusalReason.NOT_UTF8, refusal(TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16LE)))
        assertEquals(RefusalReason.NOT_UTF8, refusal(TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16BE)))
    }

    @Test
    fun trapUtf32IsRefused() {
        val utf32 = charset("UTF-32BE")
        val bom = byteArrayOf(0, 0, 0xFE.toByte(), 0xFF.toByte())
        assertEquals(RefusalReason.NOT_UTF8, refusal(bom + TestForms.consentWithDoctype.toByteArray(utf32)))
    }

    @Test
    fun trapInvalidUtf8IsRefused() {
        val bytes = TestForms.consent.toByteArray() + byteArrayOf(0xC3.toByte(), 0x28)
        assertEquals(RefusalReason.NOT_UTF8, refusal(bytes))
    }

    @Test
    fun controlBrokenXmlIsRefusedByTheEngineNotByTheGuard() = runBlocking<Unit> {
        try {
            JavaRosaFormEngine().open("<h:html xmlns:h=\"http://www.w3.org/1999/xhtml\">".toByteArray()).close()
            fail("Broken XML must be refused.")
        } catch (refused: FormRefusedException) {
            assertEquals(RefusalReason.NOT_AN_XFORM, refused.reason)
        }
    }

    @Test
    fun controlWellFormedXmlThatIsNotAnXFormIsRefusedByTheEngine() = runBlocking<Unit> {
        try {
            JavaRosaFormEngine().open("<?xml version=\"1.0\"?><data id=\"x\"/>".toByteArray()).close()
            fail("XML that is not an XForm must be refused.")
        } catch (refused: FormRefusedException) {
            assertEquals(RefusalReason.NOT_AN_XFORM, refused.reason)
        }
    }

    @Test
    fun controlUnsupportedFunctionCannotStart() = runBlocking<Unit> {
        try {
            JavaRosaFormEngine().open(TestForms.unsupportedFunction.toByteArray()).close()
            fail("A form whose calculation calls an unsupported function must be refused.")
        } catch (refused: FormRefusedException) {
            assertEquals(RefusalReason.CANNOT_START, refused.reason)
        }
    }

    @Test
    fun controlPlainUtf8FormOpens() = runBlocking<Unit> {
        JavaRosaFormEngine().open(TestForms.consent.toByteArray()).close()
    }
}
