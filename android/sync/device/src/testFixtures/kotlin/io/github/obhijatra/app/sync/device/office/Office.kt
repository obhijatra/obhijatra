// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.verifySelfSigned
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import io.github.obhijatra.app.sync.device.sync.readDescriptor
import java.io.ByteArrayOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonObjectBuilder
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import kotlinx.serialization.json.putJsonObject

/** What the server answers to somebody at the office. */
class Said(val status: Int, val cookie: String?, val body: ByteArray)

/** Without encryption, to a server on this same computer. */
private fun plainly(request: HttpRequest): Said {
    val connection = URL(request.url).openConnection() as HttpURLConnection
    try {
        connection.requestMethod = request.method
        request.headers.forEach(connection::setRequestProperty)
        request.body?.let { body ->
            connection.doOutput = true
            connection.outputStream.use { it.write(body) }
        }
        val status = connection.responseCode
        val answer = if (status in 200..299) connection.inputStream else connection.errorStream
        return Said(status, connection.getHeaderField("Set-Cookie"), answer?.use { it.readBytes() } ?: ByteArray(0))
    } finally {
        connection.disconnect()
    }
}

/**
 * To a server at [address] that has made its certificate itself, from a computer of the same office. There somebody has
 * installed the certificate; here it comes, every time, out of what the server says about itself.
 */
fun withItsOwnCertificate(http: Http, address: String): (HttpRequest) -> Said = { r ->
    runBlocking {
        val site = parseStrictObject(http.askUnchecked(address))["site"].asText().orEmpty()
        val tls = checkNotNull(verifySelfSigned(site, Kind.SITE)?.payload?.let(::readDescriptor)).tls
        val office = OfficeAuthorities("the office itself", tls)
        // The server may be started again at any time, and then a connection from before would break.
        val headers = r.headers + ("Connection" to "close")
        http.send(HttpRequest(r.method, r.url, headers, r.body, office)).use { answer ->
            val body = ByteArrayOutputStream()
            while (true) body.write(answer.read() ?: break)
            Said(answer.status, answer.header("Set-Cookie"), body.toByteArray())
        }
    }
}

/** Something that belongs to a form: a list of the project, or a file with this content. */
class OfficeFile private constructor(val name: String, val list: String?, val content: ByteArray?) {
    constructor(name: String, list: String) : this(name, list, null)
    constructor(name: String, content: ByteArray) : this(name, null, content)
}

/** A person who collects records, and what their phone can join with. */
class Collector(val id: String, val code: String, val link: String)

/** A record as the office sees it. */
class OfficeRecord(
    val id: String,
    val title: String,
    val revision: Long,
    /** The number of its files, and of those that have not arrived. */
    val files: Long,
    val filesMissing: Long,
    /** Why it was put aside; "" if it was not. */
    val quarantine: String,
    val sealed: Boolean
)

/**
 * The people at the office, for tests against the real server: they work through the server's own interface, as the
 * website does. Every call waits for the answer, and one that the server refuses throws. All names and passwords are
 * invented.
 *
 * On an emulator the server of the computer is reached under "localhost" after `adb reverse`.
 */
class Office private constructor(private val address: String, private val way: (HttpRequest) -> Said) {
    private var cookie = ""
    private var project = ""

    /** The same people after the server has moved: they go on at its new address. */
    fun movedTo(address: String, way: (HttpRequest) -> Said): Office = Office(address, way).also {
        it.cookie = cookie
        it.project = project
    }

    // ---- Preparing work ----

    /** Makes a shared list with these properties and gives its ID. */
    fun list(name: String, vararg properties: String): String = post("/projects/$project/lists") {
        put("name", name)
        put("title", name)
        texts("properties", properties.toList())
        putJsonObject("settings") {
            put("access", "all")
            put("property", "")
            put("person_property", "")
            put("approval", false)
            put("conflicts", "newest")
        }
    }.id

    fun addRow(list: String, label: String, data: Map<String, String>) {
        post("/lists/$list/rows") {
            put("label", label)
            putJsonObject("data") { data.forEach { (name, value) -> put(name, value) } }
        }
    }

    /** The rows of a list: their labels and what is in them. */
    fun rows(list: String): Map<String, Map<String, String>> = get("/lists/$list/rows").objects("rows").associate {
        val data = it.getValue("data").jsonObject
        it["label"].asText().orEmpty() to data.mapValues { (_, value) -> value.asText().orEmpty() }
    }

    /** Publishes a form and gives its ID. With [holders], only those who have these keys can read its records. */
    fun form(
        name: String,
        xform: String,
        files: List<OfficeFile> = emptyList(),
        holders: List<String> = emptyList()
    ): String {
        val definition = upload(xform.utf8())
        val uploaded = files.map { file -> file to file.content?.let(::upload) }
        val id = post("/projects/$project/forms") {
            put("name", name)
            putJsonObject("draft") {
                put("base", 0)
                put("xform", definition)
                putJsonObject("converter") {
                    put("name", "by hand")
                    put("version", "1")
                    putJsonArray("warnings") {}
                }
                putJsonArray("files") {
                    for ((file, sha256) in uploaded) {
                        addJsonObject {
                            put("name", file.name)
                            if (sha256 == null) put("list", file.list) else put("sha256", sha256)
                        }
                    }
                }
                put("notes", "")
            }
        }.id
        if (holders.isNotEmpty()) {
            val seen = get("/forms/$id")["revision"].asText()
            call("PUT", "/forms/$id/encryption") {
                put("mode", "e2ee")
                texts("recipients", holders)
                put("revision", seen)
            }
        }
        val saved = get("/forms/$id/draft").getValue("draft").jsonObject.getValue("version").jsonObject
        post("/forms/$id/publish") {
            put("base", saved.getValue("saved_at"))
            put("notes", "")
            put("accept_warnings", true)
            put("accept_dangers", true)
        }
        return id
    }

    private fun upload(content: ByteArray): String =
        json(request("POST", "/projects/$project/uploads", content, null))["sha256"].asText().orEmpty()

    /** Adds somebody who fills in every form of the project, with a code for their phone. */
    fun collector(name: String): Collector = newCode(
        post("/projects/$project/team") {
            put("name", name)
            put("email", "")
            put("language", "bn")
            putJsonObject("properties") {}
            putJsonArray("roles") {
                addJsonObject {
                    put("role", "collector")
                    putJsonObject("rows") { put("kind", "all") }
                }
            }
        }.id
    )

    /** Another code, for one more phone of the same person. */
    fun newCode(person: String): Collector {
        val made = post("/projects/$project/team/$person/enrolment") { put("hours", 24) }
        return Collector(person, made["code"].asText().orEmpty(), made["url"].asText().orEmpty())
    }

    fun sendMessage(title: String, body: String) {
        post("/projects/$project/messages") {
            put("to", "everyone")
            put("title", title)
            put("body", body)
        }
    }

    // ---- Looking at records ----

    /** The records of a form that count, or those that were put aside. */
    fun records(form: String, aside: Boolean = false): List<OfficeRecord> = post("/forms/$form/submissions/query") {
        putJsonObject("records") { if (aside) put("quarantined", "only") }
    }.objects("rows").map {
        OfficeRecord(
            id = it.id,
            title = it["title"].asText().orEmpty(),
            revision = it["revision"].asWhole() ?: 0,
            files = it["files"].asWhole() ?: 0,
            filesMissing = it["files_missing"].asWhole() ?: 0,
            quarantine = it["quarantine"].asText().orEmpty(),
            sealed = it["sealed"] == JsonPrimitive(true)
        )
    }

    /** What the phone sent: the answers as XML, or sealed bytes if the server cannot read them. */
    fun content(record: OfficeRecord, revision: Long = record.revision): ByteArray =
        request("GET", "/submissions/${record.id}/xml?revision=$revision")

    fun file(record: OfficeRecord, name: String, revision: Long = record.revision): ByteArray {
        val part = URLEncoder.encode(name, "UTF-8").replace("+", "%20")
        return request("GET", "/submissions/${record.id}/files/$part?revision=$revision")
    }

    /** Decides about a record: "approved", "rejected", or "has_issues" with a note for the collector. */
    fun review(record: OfficeRecord, state: String, note: String = "") {
        post("/submissions/${record.id}/review") {
            put("revision", record.revision)
            put("state", state)
            put("note", note)
        }
    }

    // ---- Phones ----

    /** The IDs of the phones that belong to the project. */
    fun devices(): List<String> = get("/projects/$project/devices").objects("devices").map { it.id }

    /** Takes a phone off the list. */
    fun revoke(device: String) {
        call("DELETE", "/projects/$project/devices/$device")
    }

    /** Gives a phone an order: "lock", "wipe" or "resend". */
    fun order(device: String, type: String) {
        post("/projects/$project/devices/$device/commands") { put("type", type) }
    }

    // ---- The way to the server ----

    private fun get(path: String) = call("GET", path)

    private fun post(path: String, body: JsonObjectBuilder.() -> Unit) = call("POST", path, body)

    private fun call(method: String, path: String, body: (JsonObjectBuilder.() -> Unit)? = null): JsonObject =
        json(request(method, path, body?.let { buildJsonObject(it).toString().utf8() }))

    private fun json(answer: ByteArray) = if (answer.isEmpty()) JsonObject(emptyMap()) else parseStrictObject(answer)

    private fun request(
        method: String,
        path: String,
        body: ByteArray? = null,
        type: String? = "application/json"
    ): ByteArray {
        val headers = mapOf("X-Obhijatra" to "1", "Cookie" to cookie, "Content-Type" to type)
        val sent = headers.mapNotNull { (name, value) -> value?.let { name to it } }.toMap()
        val said = way(HttpRequest(method, "$address/api/v1$path", sent, body))
        check(said.status in 200..299) { "$method $path: ${said.status} ${said.body.decodeToString()}" }
        said.cookie?.let { cookie = it.substringBefore(';') }
        return said.body
    }

    private val JsonObject.id: String get() = this["id"].asText().orEmpty()

    private fun JsonObject.objects(name: String): List<JsonObject> =
        (this[name] as? JsonArray).orEmpty().map { it.jsonObject }

    private fun JsonObjectBuilder.texts(name: String, values: List<String>) =
        put(name, JsonArray(values.map(::JsonPrimitive)))

    companion object {
        const val NAME = "Riverside field office"

        /**
         * Sets up a server that has just been started for the first time: [code] is what it wrote in its log. The
         * office has one project then.
         */
        fun setUp(address: String, code: String, way: (HttpRequest) -> Said = ::plainly): Office =
            Office(address, way).apply {
                post("/setup") {
                    put("code", code)
                    put("name", "Made-up Administrator")
                    put("email", "office@example.org")
                    put("password", "made-up words for a test 47")
                    put("organisation", NAME)
                    put("language", "en")
                }
                project = post("/projects") {
                    put("name", "Trees and homes")
                    put("description", "")
                    put("colour", "teal")
                }.id
            }
    }
}
