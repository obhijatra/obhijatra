// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormSource
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.fail
import org.junit.Test

/** Forms refused BEFORE JavaRosa sees them (ADR-18 D7.6a; test plan TM-03), and controls that open. */
class FormGuardTest {
    private val utf8Bom = byteArrayOf(0xEF.toByte(), 0xBB.toByte(), 0xBF.toByte())

    /** Opens [bytes] and returns the refusal; also proves JavaRosa ran no task for it. */
    private fun refusal(bytes: ByteArray): FormErrorCode {
        // A session that an earlier test closed is tidied up later, but before this.
        runBlocking { EngineDispatcher.run {} }
        val before = EngineDispatcher.probe.calls
        val refused = refusalByAnyone(bytes)
        assertEquals("JavaRosa must not see a refused form", before, EngineDispatcher.probe.calls)
        return refused.code
    }

    private fun refusalByAnyone(bytes: ByteArray): FormException {
        try {
            runBlocking { JavaRosaFormEngine().load(FormSource(bytes)) }
        } catch (refused: FormException) {
            return refused
        }
        fail("The form was opened; it must be refused.")
        error("unreachable")
    }

    @Test
    fun trapDoctypeIsRefused() {
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(TestForms.consentWithDoctype.toByteArray()))
    }

    @Test
    fun trapLowerCaseDoctypeIsRefused() {
        // No entity declaration here, so only the DOCTYPE check can catch it.
        val text = TestForms.consent.replaceFirst("<h:html", "<!doctype h:html>\n<h:html")
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapMixedCaseDoctypeIsRefused() {
        val text = TestForms.consent.replaceFirst("<h:html", "<!DocType h:html>\n<h:html")
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapLowerCaseEntityIsRefused() {
        // No DOCTYPE here, so only the entity check can catch it.
        val text = TestForms.consent.replaceFirst("<h:html", "<!entity x \"y\">\n<h:html")
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapDoctypeAfterUtf8ByteOrderMarkIsRefused() {
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(utf8Bom + TestForms.consentWithDoctype.toByteArray()))
    }

    @Test
    fun trapDoctypeInsideACommentIsRefused() {
        val text = TestForms.consent.replaceFirst("<h:html", "<!-- <!DOCTYPE x> -->\n<h:html")
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapEntityDeclarationWithoutDoctypeIsRefused() {
        val text = TestForms.consent.replaceFirst("<h:html", "<!ENTITY x \"y\">\n<h:html")
        assertEquals(FormErrorCode.FORM_HAS_DOCTYPE, refusal(text.toByteArray()))
    }

    @Test
    fun trapUtf16WithByteOrderMarkIsRefused() {
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16)))
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(TestForms.consent.toByteArray(Charsets.UTF_16)))
    }

    @Test
    fun trapUtf16LittleEndianWithByteOrderMarkIsRefused() {
        val bytes = byteArrayOf(0xFF.toByte(), 0xFE.toByte()) +
            TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16LE)
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(bytes))
    }

    @Test
    fun trapUtf16WithoutByteOrderMarkIsRefused() {
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16LE)))
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(TestForms.consentWithDoctype.toByteArray(Charsets.UTF_16BE)))
    }

    @Test
    fun trapUtf32IsRefused() {
        val utf32 = charset("UTF-32BE")
        val bom = byteArrayOf(0, 0, 0xFE.toByte(), 0xFF.toByte())
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(bom + TestForms.consentWithDoctype.toByteArray(utf32)))
    }

    @Test
    fun trapInvalidUtf8IsRefused() {
        val bytes = TestForms.consent.toByteArray() + byteArrayOf(0xC3.toByte(), 0x28)
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(bytes))
    }

    @Test
    fun trapFormThatWasCutOffIsRefused() {
        val whole = TestForms.consent.toByteArray()
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(whole.copyOf(whole.size / 2)))
        // Here every tag that was opened is closed again, except for the outermost.
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(whole.copyOf(whole.size - "</h:html>".length)))
    }

    @Test
    fun trapFormThatIsTooLargeIsRefused() {
        val large = ByteArray(Xml.MOST_BYTES + 1) { ' '.code.toByte() }
        TestForms.consent.toByteArray().copyInto(large)
        assertEquals(FormErrorCode.FORM_TOO_LARGE, refusal(large))
    }

    @Test
    fun trapFormThatIsNestedTooDeeplyIsRefused() {
        val groups = "<group>".repeat(10_000) + "</group>".repeat(10_000)
        val text = TestForms.consent.replaceFirst("<h:body>", "<h:body>$groups")
        assertEquals(FormErrorCode.FORM_TOO_DEEP, refusal(text.toByteArray()))
    }

    @Test
    fun controlBrokenXmlIsRefusedByTheXmlReaderNotByTheGuard() {
        val broken = "<h:html xmlns:h=\"http://www.w3.org/1999/xhtml\">".toByteArray()
        FormGuard.check(broken)
        assertEquals(FormErrorCode.FORM_NOT_XML, refusal(broken))
    }

    @Test
    fun controlWellFormedXmlThatIsNotAnXFormIsRefusedByTheEngine() {
        val refused = refusalByAnyone("<?xml version=\"1.0\"?><data id=\"x\"/>".toByteArray())
        assertEquals(FormErrorCode.FORM_INCOMPLETE, refused.code)
    }

    @Test
    fun controlUnsupportedFunctionCannotStart() {
        val refused = refusalByAnyone(TestForms.unsupportedFunction.toByteArray())
        assertEquals(FormErrorCode.FORM_FUNCTION_MISSING, refused.code)
        assertEquals("invented-lookup()", refused.details["functions"])
    }

    @Test
    fun controlPlainUtf8FormOpens() = runBlocking<Unit> {
        JavaRosaFormEngine().load(FormSource(TestForms.consent.toByteArray())).open().close()
        JavaRosaFormEngine().load(FormSource(utf8Bom + TestForms.consent.toByteArray())).open().close()
    }
}
