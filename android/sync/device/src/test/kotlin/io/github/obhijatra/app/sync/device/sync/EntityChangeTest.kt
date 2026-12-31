// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class EntityChangeTest {
    @Test
    fun `what a record does to lists is read from the record and the form`() {
        assertEquals(
            listOf(
                EntityChange(
                    list = "trees",
                    row = OAK,
                    create = true,
                    update = false,
                    label = "Oak 3 m",
                    values = mapOf("tree_name" to "Oak", "height" to "3"),
                    base = 0,
                    trunk = null,
                    branch = ""
                )
            ),
            readEntities(newTreeForm, newTree("UUID:${OAK.uppercase()} ", "Oak", "3"))
        )
        val visited = readEntities(visitForm, visit(OAK, "13")).single()
        assertEquals(listOf(OAK, false, true, ""), visited.run { listOf(row, create, update, label) })
        assertEquals(mapOf("height" to "13"), visited.values)

        fun versions(shown: ShownRow) =
            readEntities(visitForm, visit(OAK, "13", shown)).single().run { Triple(base, trunk, branch) }
        assertEquals(Triple(4L, 3L, "b-1"), versions(ShownRow("4", "3", "b-1")))
        assertEquals(Triple(1L, 0L, "b-1"), versions(ShownRow("1", "", "b-1")))
        assertEquals(Triple(0L, 0L, ""), versions(ShownRow("one", "-1", "")))
    }

    @Test
    fun `it does nothing when the form says so or knows no lists`() {
        val nothing = emptyList<EntityChange>()
        assertEquals(nothing, readEntities(newTreeForm, newTree(OAK, "Oak", "3", create = "0")))
        assertEquals(nothing, readEntities(newTreeForm, newTree("", "Oak", "3")))
        assertEquals(nothing, readEntities("<h:html>no lists</h:html>", "<data>not even XML"))
        assertThrows(BadXmlException::class.java) { readEntities(newTreeForm, "<data>not even XML") }
    }

    @Test
    fun `it is no more than the form itself declares, as on the server`() {
        fun String.asks(attributes: String) = replace(Regex(""" (create|update)="1""""), attributes)
        val made = newTree(OAK, "Oak", "3")
        val visited = visit(OAK, "13")

        fun read(form: String, record: String) =
            readEntities(form, record).map { Triple(it.create, it.update, it.base) }
        val nothing = emptyList<Triple<Boolean, Boolean, Long>>()
        assertEquals(nothing, read(newTreeForm, made.asks(""" update="1" baseVersion="4"""")))
        val both = made.asks(""" create="1" update="1" baseVersion="4"""")
        assertEquals(listOf(Triple(true, false, 0L)), read(newTreeForm, both))
        assertEquals(nothing, read(visitForm, visited.asks(""" create="1"""")))
        assertEquals(listOf(Triple(false, true, 1L)), read(visitForm, visited.asks(" create='1' update='1'")))
        // Whether it does so this time is for the record to say.
        val upsert = visitForm.replace("""update="1"""", "create='' update=''")
        assertEquals(listOf(Triple(true, false, 0L)), read(upsert, visited.asks(" create='1' update=''")))
        assertEquals(listOf(Triple(false, true, 1L)), read(upsert, visited.asks(" create='' update='1'")))
    }

    @Test
    fun `it is read for every part of a form that describes a row`() {
        val xform = """<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
                xmlns:entities="http://www.opendatakit.org/xforms/entities"><h:head><model>
            <instance><data id="many"><house><name/><person><name/><meta><entity dataset="people" id=""
                create="1"><label/></entity></meta></person><meta><entity dataset="houses" id="" create="1">
                <label/></entity></meta></house><meta><instanceID/></meta></data></instance>
            <bind nodeset="/data/house/name" entities:saveto="address"/>
            <bind nodeset="/data/house/person/name" entities:saveto="full_name"/>
        </model></h:head></h:html>"""

        fun entity(list: String, id: String) =
            """<meta><entity dataset="$list" id="$id" create="1"><label>$id</label></entity></meta>"""

        fun person(name: String) = "<person><name>$name</name>${entity("people", name)}</person>"
        val record = """<data id="many"><house><name>Road 1</name>${person("ana")}${person("bela")}
            ${entity("houses", "one")}</house>
            <house><name/>${person("chitra")}${entity("houses", "two")}</house><meta/></data>"""
        assertEquals(
            listOf(
                Triple("houses", "one", mapOf("address" to "Road 1")),
                Triple("houses", "two", mapOf("address" to "")),
                Triple("people", "ana", mapOf("full_name" to "ana")),
                Triple("people", "bela", mapOf("full_name" to "bela")),
                Triple("people", "chitra", mapOf("full_name" to "chitra"))
            ),
            readEntities(xform, record).map { Triple(it.list, it.row, it.values) }
        )
    }

    @Test
    fun `a record cannot make the phone read other files or fill its memory`() {
        val outside = """<!DOCTYPE data [<!ENTITY x SYSTEM "file:///etc/hostname">]><data>&x;</data>"""
        val bomb = """<!DOCTYPE data [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;">]><data>&b;</data>"""
        for (text in listOf(outside, bomb, "", "<a></b>")) {
            assertThrows(text, BadXmlException::class.java) { parseXml(text) }
        }

        fun levels(n: Int) = "<a>".repeat(n) + "</a>".repeat(n)
        assertEquals("a", parseXml(levels(100)).localName)
        assertThrows(BadXmlException::class.java) { parseXml(levels(101)) }
        assertThrows(BadXmlException::class.java) { parseXml(levels(200_000)) }
    }
}
