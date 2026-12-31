// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.MemoryKey
import io.github.obhijatra.app.core.crypto.StretchCost
import io.github.obhijatra.app.core.crypto.hex
import io.github.obhijatra.app.core.crypto.hmacSha256
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.lockBytes
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.stretch
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.wrapDataKey
import io.github.obhijatra.app.sync.device.phone.TestPhone
import io.github.obhijatra.app.sync.device.phone.Writer

/**
 * What the first version of the app leaves on a phone: one person with a form, a list, a draft with a file, and a
 * finished record. Rows and places are written out here and do not come from the code that is tested, so that a
 * change of either which would make old data unreadable is noticed.
 *
 * Once that version is released, nothing here may be changed.
 */
internal class VersionOne(private val phone: TestPhone) {
    private val data = MemoryKey.of(ByteArray(32) { it.toByte() })
    private val index = ByteArray(32) { (it + 100).toByte() }
    private val photo = madeUp(PIECE + 1)

    suspend fun make() {
        val me = person()
        write("registry", registryMigrations) { me(it) }
        write("vault-$PERSON", vaultMigrations) { vault(it) }
    }

    private suspend fun write(name: String, migrations: List<Migration>, rows: (Writer) -> Unit) {
        val database = phone.databases.open(name)
        database.write { tx ->
            migrations.first()(tx)
            tx.execute("PRAGMA user_version = 1")
            rows(tx)
        }
        database.close()
    }

    private fun person(): (Writer) -> Unit {
        val salt = ByteArray(16) { 7 }
        val secret = stretch(GOOD_PIN, salt, StretchCost(memory = 64, passes = 1, lanes = 1))
        phone.keys.createFactor("$PERSON/pin")
        val answer = checkNotNull(phone.keys.factor("$PERSON/pin", secret))
        val wrapped = wrapDataKey(data, PERSON, secret, answer, salt)
        phone.keys.createSigningKey("$PERSON/request")
        val key = phone.keys.createSigningKey("$PERSON/record").jwk.toJson()
        val plain = """{"site":"site-1","url":"https://survey.example.org","firstUrl":"","announced":"",
            "siteKeys":[$key],"laterKeys":[],"seal":["${siteIdentity.recipient}"],"siteIat":0,"device":"device-1",
            "account":"account-1","requestKey":"$PERSON/request","recordKey":"$PERSON/record","wrongPins":0,
            "lastWrongAt":0,"lastWrongElapsed":0,"refused":"","lastPull":0,"heir":"","strangers":[],"order":1,
            "createdAt":1796104800000,"cost":[64,1,1]}"""
        return { it.execute("INSERT INTO people VALUES (?, ?, x'', ?, ?)", PERSON, plain, salt, wrapped) }
    }

    private fun box(place: String, plain: ByteArray) = lockBytes(data, "obhijatra-vault/1|$PERSON|$place", plain)

    private fun box(place: String, plain: String) = box(place, plain.utf8())

    private fun vault(tx: Writer) {
        tx.execute("INSERT INTO settings VALUES ('key:index', '{}', ?)", box("settings|key:index|box", index))
        tx.execute("INSERT INTO settings VALUES ('language', '{}', ?)", box("settings|language|box", "\"bn\""))
        tx.execute(
            "INSERT INTO meta VALUES ('chain', ?), ('pull', ?)",
            """{"seq":1,"last":"${sha256("manifest")}"}""",
            """{"cursor":"c","generation":1,"resetting":false,"whole":true,"number":1,"open":false,"wholeIn":1,
                "nextBlock":2}"""
        )
        form(tx)
        list(tx)
        records(tx)
    }

    private fun form(tx: Writer) {
        val xform = "<h:html/>"
        val form = """{"project":"project-1","xml_form_id":"trees","name":"Trees","titles":{},"version_id":"v1",
            "version":"1","state":"open","xform":{"sha256":"${sha256(xform)}","size":9},"attachments":[],
            "encryption":{"mode":"sealed"},"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}}"""
        tx.execute(
            "INSERT INTO objects VALUES ('form', 'form-1', 1, '{\"read\":false}', ?)",
            box("objects|form|form-1|box", form)
        )
        tx.execute("INSERT INTO versions VALUES ('v1', 'form-1', '{\"order\":1}', ?)", box("versions|v1|box", form))
        val name = hex(hmacSha256(MemoryKey.of(index), sha256(xform).utf8()))
        file(tx, name, "library", "form.xml", xform.utf8())
    }

    private fun file(tx: Writer, id: String, owner: String, name: String, content: ByteArray) {
        val size = content.size
        tx.execute(
            "INSERT INTO files VALUES (?, ?, ?, ?)",
            id,
            owner,
            """{"have":$size,"size":$size,"complete":true,"from":""}""",
            box("files|$id|box", """{"name":"$name","type":""}""")
        )
        val pieces = content.asList().chunked(1 shl 20)
        pieces.forEachIndexed { n, piece ->
            val column = if (n == pieces.size - 1) "last" else "more"
            tx.execute("INSERT INTO chunks VALUES (?, ?, ?)", id, n, box("chunks|$id|$n|$column", piece.toByteArray()))
        }
    }

    private fun list(tx: Writer) {
        val index = """{"id":["row-1","row-2"],"uuid":["oak",""],"label":["Oak","Palm"]}"""
        tx.execute("INSERT INTO blocks VALUES ('list-1', 1, 1, '{\"count\":2}')")
        tx.execute("INSERT INTO block_indexes VALUES ('list-1', 1, ?)", box("block_indexes|list-1|1|box", index))
        tx.execute(
            "INSERT INTO block_bodies VALUES ('list-1', 1, ?)",
            box("block_bodies|list-1|1|box", """{"version":[3,1],"data":[{"height":"12"},{}]}""")
        )
    }

    private fun records(tx: Writer) {
        for ((id, state) in listOf("draft-1" to "draft", "record-1" to "final")) {
            val finalAt = if (state == "final") 1_796_104_800_000 else 0
            tx.execute(
                "INSERT INTO records VALUES (?, ?, 'v1', ?, ?)",
                id,
                state,
                """{"form":"form-1","instance":"uuid:$id","createdAt":1796104800000,"updatedAt":1796104800000,
                    "finalAt":$finalAt,"sentAt":0,"purgeAt":0,"keepDays":30,"status":"","reason":"","review":"",
                    "mode":"","group":"$id","item":"","receivedIn":0,"gone":false}""",
                box("records|$id|box", """{"title":"$id","replaces":"","rows":[]}""")
            )
            tx.execute(
                "INSERT INTO bodies VALUES (?, '{}', ?)",
                id,
                box("bodies|$id|box", """{"xml":"<data>$id</data>","place":"page 2"}""")
            )
        }
        file(tx, "photo-1", "draft-1", "a.jpg", photo)
        tx.execute(
            "INSERT INTO outbox VALUES ('p-1', 'record-1', ?, ?)",
            """{"device":"device-1","seq":1,"recordIn":"","instance":"uuid:record-1","replaces":"","form":"form-1",
                "version":"v1","mode":"sealed","manifest":"signed","hash":"${sha256("manifest")}","bytes":"p-1",
                "parts":[{"sha256":"${sha256("sealed")}","size":6,"have":2}],"state":"waiting","reason":"",
                "outcome":null,"triedVersion":"","auto":true,"attempts":1,"nextAt":5,"createdAt":1796104800000}""",
            ByteArray(3)
        )
        tx.execute("INSERT INTO sealed VALUES ('p-1', 0, 0, ?)", "sealed".toByteArray())
        tx.execute(
            "INSERT INTO changes VALUES ('record-1', 0, ?, ?)",
            """{"seq":1,"group":"record-1","instance":"uuid:record-1","item":"","receivedIn":0,"refused":false}""",
            box(
                "changes|record-1|0|box",
                """{"project":"project-1","list":"trees","row":"oak","label":null,"values":{"height":"13"},"base":3,
                    "trunk":3,"branch":"b","on":{"label":"Oak","version":3,"data":{"height":"12"}}}"""
            )
        )
        val list = """{"project":"project-1","name":"trees","title":"Trees","properties":["height"]}"""
        tx.execute(
            "INSERT INTO objects VALUES ('list', 'list-1', 1, '{\"read\":false}', ?)",
            box("objects|list|list-1|box", list)
        )
    }

    companion object {
        const val PERSON = "somebody"
    }
}
