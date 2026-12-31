// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.vault.json
import kotlin.random.Random
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Test

/** As many changes as the server carries out for one record (contracts/osp-v1.md, "Shared lists"). */
private const val MOST = 5000

/** One record can register a whole orchard. */
class ManyRowsTest {
    private val list = """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name"]}"""

    /** A form in which each entry of a repeat registers a tree. */
    private val orchard = """
        <h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
            xmlns:entities="http://www.opendatakit.org/xforms/entities">
          <h:head><model entities:entities-version="2024.1.0">
            <instance><data id="orchard" version="1">
              <tree><name/><meta><entity dataset="trees" create="1" id=""><label/></entity></meta></tree>
              <meta><instanceID/></meta>
            </data></instance>
            <bind nodeset="/data/tree/name" type="string" entities:saveto="tree_name"/>
          </model></h:head>
        </h:html>
    """.trimIndent()

    private fun trees(name: String, count: Int = MOST) = buildString {
        append("""<data id="orchard" version="1">""")
        for (n in (1..count).shuffled(Random(1))) {
            append("<tree><name>$name $n</name><meta>")
            append("""<entity dataset="trees" create="1" id="${rowOf(n)}"><label>$name $n</label></entity>""")
            append("</meta></tree>")
        }
        append("<meta><instanceID>uuid:1</instanceID></meta></data>")
    }

    private fun rowOf(n: Int) = "5f0c6a2e-0001-4000-8000-${n.toString().padStart(12, '0')}"

    @Test
    fun `a record with as many rows as the server takes is shown whole, and its correction adds only what is new`() =
        atWork({
            put("list", "list-1", json(list))
            addForm("orchard", """{"name":"Orchard"}""", orchard)
        }, timeout = 2.minutes) {
            line = noNetwork
            val first = record("orchard") { trees("Mango") }
            record("orchard", corrects = first.id) { trees("Lychee", MOST + 1) }
            val view = vault.rows.list("list-1")
            assertEquals(MOST + 1, view.size)
            assertEquals(
                "Mango 7" to "Lychee ${MOST + 1}",
                view.get(rowOf(7))?.label to view.get(rowOf(MOST + 1))?.label
            )
            direct()
            sync()
            assertEquals(2, server.packages.records.size)
        }

    @Test
    fun `measured again, they are all shown on what the server has`() = atWork({
        put("list", "list-1", json(list))
        for (n in 1..MOST) {
            val row = """{"list":"list-1","uuid":"${rowOf(n)}","label":"Mango $n","version":1,"owner":"","""
            put("entity", "id-$n", json(row + """"data":{"tree_name":"Mango $n"}}"""))
        }
        addForm("orchard", """{"name":"Orchard"}""", orchard.asksForUpdates())
    }, timeout = 2.minutes) {
        line = noNetwork
        record("orchard") { trees("Lychee").asksForUpdates() }
        val view = vault.rows.list("list-1")
        assertEquals("Lychee 7" to 2L, view.get(rowOf(7))?.run { label to version })
        assertEquals(MOST, view.find("lychee", limit = MOST).size)
    }

    private fun String.asksForUpdates() =
        replace("create=", """baseVersion="1" trunkVersion="1" branchId="b" update=""")
}
