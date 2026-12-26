// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormFiles
import java.io.ByteArrayInputStream
import java.io.IOException
import java.io.InputStream
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/** Lists as people make them in spreadsheets, and lists that somebody made to do harm. */
class ListFilesTest {
    private fun files(name: String, bytes: ByteArray) =
        ListFiles { if (it == name) ByteArrayInputStream(bytes) else null }

    private fun csv(text: String): ListTable = files("list.csv", text.toByteArray()).table("list.csv")

    private fun ListTable.lines(): List<Map<String, String>> = (0 until size).map(::rowAt)

    private fun refusal(work: () -> Unit): FormException {
        try {
            work()
        } catch (refused: FormException) {
            return refused
        }
        fail("The list must be refused.")
        error("unreachable")
    }

    @Test
    fun quotesHoldCommasLineBreaksAndQuotes() {
        val table = csv("name,label\r\n1,\"Rice, paddy\"\r\n2,\"Two\nlines\"\r\n3,\"The \"\"big\"\" one\"\r\n")
        assertEquals(listOf("Rice, paddy", "Two\nlines", "The \"big\" one"), table.lines().map { it["label"] })
    }

    @Test
    fun theMarkOfAByteOrderAndEmptyLinesAreNotPartOfTheList() {
        val table = csv("\uFEFFname,label\n\n1,One\n\n\n2,Two")
        assertEquals(
            listOf(mapOf("name" to "1", "label" to "One"), mapOf("name" to "2", "label" to "Two")),
            table.lines()
        )
    }

    @Test
    fun semicolonsTabsAndBarsSeparateToo() {
        for (sign in listOf(";", "\t", "|")) {
            assertEquals(listOf(mapOf("name" to "1", "label" to "a, b")), csv("name${sign}label\n1${sign}a, b").lines())
        }
    }

    @Test
    fun aShortLineHasEmptyCellsAndALongOneKeepsWhatFits() {
        assertEquals(listOf("", "b"), csv("name,label\n1\n2,b,c").lines().map { it["label"].orEmpty() })
    }

    @Test
    fun anEmptyFileIsAnEmptyList() = assertEquals(0, csv("").size)

    @Test
    fun aListIsReadByColumnAndKey() {
        val table = csv("name,label,name\n1,One,x\n2,Two,y\n2,Second,z")
        assertEquals("Two", table.look("label", "name", "2"))
        assertNull(table.look("label", "name", "9"))
        assertNull(table.look("nothing", "name", "1"))
    }

    @Test
    fun aQuoteThatIsNotClosedIsRefused() {
        val refused = refusal { csv("name,label\n1,\"One\n2,Two") }
        assertEquals(FormErrorCode.FORM_FILE_UNREADABLE, refused.code)
        assertEquals("list.csv", refused.details["name"])
    }

    @Test
    fun aListThatIsNotUtf8IsRefused() {
        val bytes = "name,label\n1,".toByteArray() + byteArrayOf(0xE9.toByte(), 0x20)
        assertEquals(FormErrorCode.FORM_FILE_UNREADABLE, refusal { files("a.csv", bytes).table("a.csv") }.code)
    }

    @Test
    fun aListWithoutEndIsRefusedAndClosed() {
        var isClosed = false
        val endless = object : InputStream() {
            override fun read(): Int = 'a'.code

            override fun read(b: ByteArray, off: Int, len: Int): Int =
                len.also { b.fill('a'.code.toByte(), off, off + len) }

            override fun close() {
                isClosed = true
            }
        }
        val refused = refusal { ListFiles { endless }.table("endless.csv") }
        assertEquals("it is larger than 50 MiB", refused.details["reason"])
        assertTrue(isClosed)
    }

    @Test
    fun aFileThatCannotBeReadIsNamed() {
        val broken = FormFiles { throw IOException("the storage is gone") }
        val refused = refusal { ListFiles(broken).table("list.csv") }
        assertEquals(mapOf("name" to "list.csv", "reason" to "the storage is gone"), refused.details)
        assertEquals(FormErrorCode.FORM_FILE_MISSING, refusal { ListFiles(FormFiles.NONE).table("list.csv") }.code)
    }

    @Test
    fun aMapIsAListOfItsPlaces() {
        val text = """
            {"type": "FeatureCollection", "name": "wells", "features": [
              {"type": "Feature", "id": "w1", "properties": {"title": "Old \u0995\"well\"", "depth": 12.5, "none": null},
               "geometry": {"type": "Point", "coordinates": [90.5, 23.25]}}
            ]}
        """
        val row = files("wells.geojson", text.toByteArray()).table("wells.geojson").lines().single()
        assertEquals("23.25 90.5 0 0", row["geometry"])
        assertEquals("Old ক\"well\"", row["title"])
        assertEquals("12.5", row["depth"])
        assertEquals("w1", row["id"])
    }

    @Test
    fun aDamagedOrEndlesslyNestedMapIsRefused() {
        val nested = "{\"features\": " + "[".repeat(100_000)
        for (text in listOf("", "[]", "{", "{\"features\": 1}", "{\"type\": \"Feature\"}", nested)) {
            val refused = refusal { files("a.geojson", text.toByteArray()).table("a.geojson") }
            assertEquals(text.take(30), FormErrorCode.FORM_FILE_UNREADABLE, refused.code)
        }
    }

    @Test
    fun aListInXmlIsRowsAndColumnsWhenItCanBe() {
        val table =
            files("a.xml", "<root><item><name>1</name><label>One</label></item></root>".toByteArray()).tree("a.xml")
        assertTrue(table is TableRoot)
        val tree = files("a.xml", "<root><place id=\"1\"><name>One</name></place></root>".toByteArray()).tree("a.xml")
        assertEquals("1", Values.written(tree.getChildAt(0).getAttribute(null, "id")))
    }

    @Test
    fun aListInXmlWithADocumentTypeIsRefused() {
        val declaration = "<!DOCTYPE root [<!ENTITY a SYSTEM \"file:///etc/hosts\">]>"
        val text = "$declaration<root><item><name>&a;</name></item></root>"
        assertEquals(
            FormErrorCode.FORM_FILE_UNREADABLE,
            refusal { files("a.xml", text.toByteArray()).tree("a.xml") }.code
        )
    }

    @Test
    fun theAddressOfAFileIsNeverAPath() {
        assertEquals("village.csv", fileName("jr://file-csv/village.csv"))
        assertEquals("Tin roof+.jpg", fileName("jr://images/Tin%20roof+.jpg"))
        assertEquals("../secret.csv", fileName("jr://file/../secret.csv"))
        assertEquals("100%.csv", fileName("100%.csv"))
    }
}
