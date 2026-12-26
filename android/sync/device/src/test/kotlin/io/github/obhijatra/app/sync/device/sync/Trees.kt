// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

// Two forms that share a list of trees: one registers a tree, the other measures it again.

internal const val OAK = "5f0c6a2e-0001-4000-8000-00000000000a"
internal const val PALM = "5f0c6a2e-0001-4000-8000-00000000000b"

internal val newTreeForm: String by lazy { form("entity-new") }
internal val visitForm: String by lazy { form("entity-change") }

private fun form(name: String): String =
    checkNotNull(object {}.javaClass.getResource("/forms/$name.xml")) { name }.readText()

/** What a form showed of a row: its __version, __trunkVersion and __branchId. */
internal data class ShownRow(val base: String = "1", val trunk: String = "1", val branch: String = "x")

/** A record of the form for new trees, as the form engine writes it. */
internal fun newTree(row: String, name: String, height: String, create: String = "1") =
    """<data xmlns:orx="http://openrosa.org/xforms" id="entity-new" version="1"><name>$name</name>""" +
        """<height>$height</height><keep>yes</keep><meta><entity dataset="trees" create="$create" id="$row">""" +
        "<label>$name $height m</label></entity><instanceID>uuid:1</instanceID></meta></data>"

/** A record of the form that measures a tree again. */
internal fun visit(row: String, height: String, shown: ShownRow = ShownRow()) =
    """<data id="entity-change" version="1"><tree>$row</tree><height>$height</height><meta>""" +
        """<entity dataset="trees" update="1" baseVersion="${shown.base}" trunkVersion="${shown.trunk}" """ +
        """branchId="${shown.branch}" id="$row"/><instanceID>uuid:1</instanceID></meta></data>"""
