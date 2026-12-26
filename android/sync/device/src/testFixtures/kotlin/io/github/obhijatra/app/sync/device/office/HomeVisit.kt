// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

/** A small form with a photo, for tests against the real server: a definition, and records as an engine writes them. */
class HomeVisit(private val id: String) {
    val xform: String = checkNotNull(javaClass.getResourceAsStream("/office/home-visit.xml")).use { it.readBytes() }
        .decodeToString().replace("home-visit", id)

    /** A record with a photo called photo.jpg; [replaces] is the instance that it corrects. */
    fun record(instance: String, name: String, age: Int, replaces: String? = null): String =
        """<data id="$id" version="1"><name>$name</name><age>$age</age><photo>photo.jpg</photo><meta>""" +
            "<instanceID>$instance</instanceID>" +
            replaces?.let { "<deprecatedID>$it</deprecatedID>" }.orEmpty() +
            "<instanceName>$name</instanceName></meta></data>"
}
