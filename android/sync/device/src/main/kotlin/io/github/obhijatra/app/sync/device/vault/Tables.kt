// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.Databases
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlinx.serialization.KSerializer
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer

internal object Tables {
    // ---- registry ----

    val people = Table("people", PersonRow.serializer(), listOf(Column("id")), boxes = PersonRow.boxes)
    val enrolments = Table("enrolments", EnrolmentRow.serializer(), listOf(Column("id")))
    val accepted = Table(
        "accepted",
        AcceptedRow.serializer(),
        listOf(Column("site"), Column("account"), Column("form")),
        boxes = box({ it.box }) { row, box -> row.copy(box = box) }
    )

    // ---- vault-<person> ----

    val settings = Table(
        "settings",
        SettingRow.serializer(),
        listOf(Column("name")),
        boxes = box({ it.box }) { row, box -> row.copy(box = box) }
    )
    val objects = Table(
        "objects",
        ObjectRow.serializer(),
        listOf(Column("kind"), Column("id")),
        listOf(Column("generation", whole = true)),
        box({ it.box }) { row, box -> row.copy(box = box) },
        copied = true
    )
    val versions = Table(
        "versions",
        VersionRow.serializer(),
        listOf(Column("id")),
        listOf(Column("form")),
        box({ it.box }) { row, box -> row.copy(box = box) }
    )
    val changes = Table(
        "changes",
        ChangeRow.serializer(),
        listOf(Column("record"), Column("n", whole = true)),
        boxes = box({ it.box }) { row, box -> row.copy(box = box) },
        copied = true
    )

    /** What is in them is in [blockIndexes] and [blockBodies]: too much of a long list to be read at once. */
    val blocks = Table(
        "blocks",
        BlockRow.serializer(),
        listOf(Column("list"), Column("n", whole = true)),
        listOf(Column("generation", whole = true))
    )
    val blockIndexes = Pieces("block_indexes", "list", "n")
    val blockBodies = Pieces("block_bodies", "list", "n")
    val files = Table(
        "files",
        FileRow.serializer(),
        listOf(Column("id")),
        listOf(Column("owner")),
        box({ it.box }) { row, box -> row.copy(box = box) }
    )
    val chunks = Pieces("chunks", "id", "n")
    val records = Table(
        "records",
        RecordRow.serializer(),
        listOf(Column("id")),
        listOf(Column("state"), Column("version")),
        box({ it.box }) { row, box -> row.copy(box = box) },
        copied = true
    )
    val bodies = Table(
        "bodies",
        BodyRow.serializer(),
        listOf(Column("id")),
        boxes = box({ it.box }) { row, box -> row.copy(box = box) }
    )
    val outbox = packages("outbox", copied = true)

    /**
     * Packages of end-to-end encrypted records that the server has. Sealed again they would be other records,
     * so they stay for as long as the record does.
     */
    val kept = packages("kept")

    /** Sealed bytes: their name, number of the part, number of the piece. */
    val sealed = Pieces("sealed", "name", "part", "piece")

    private fun packages(name: String, copied: Boolean = false) = Table(
        name,
        PackageRow.serializer(),
        listOf(Column("id")),
        listOf(Column("record")),
        Boxes(listOf("about"), { listOf(it.about) }) { row, (about) -> row.copy(about = checkNotNull(about)) },
        copied
    )

    private fun <T> box(of: (T) -> ByteArray, put: (T, ByteArray) -> T) =
        Boxes<T>(listOf("box"), { listOf(of(it)) }) { row, (box) -> put(row, checkNotNull(box)) }
}

/** A value of which each vault has one, readable without the PIN. */
internal class Meta<T>(private val name: String, private val serializer: KSerializer<T>) {
    fun get(tx: Reader): T? = tx.query("SELECT plain FROM meta WHERE name = ?", name) {
        rowJson.decodeFromString(serializer, it.text(0))
    }.firstOrNull()

    fun put(tx: Writer, value: T) {
        tx.execute(
            "INSERT OR REPLACE INTO meta (name, plain) VALUES (?, ?)",
            name,
            rowJson.encodeToString(serializer, value)
        )
    }

    companion object {
        val pull = Meta("pull", PullState.serializer())
        val chain = Meta("chain", ChainState.serializer())

        /** Results that the server has not heard about yet. */
        val reports = Meta("reports", ListSerializer(Report.serializer()))

        /** Commands already carried out, newest last, so that none is carried out twice. */
        val commands = Meta("commands", ListSerializer(Report.serializer()))

        /** Counts how often own changes of lists were dropped; see Rows. */
        val runs = Meta("runs", Long.serializer())
        val lastSync = Meta("lastSync", Long.serializer())
        val lastCheckIn = Meta("lastCheckIn", Long.serializer())

        /** When the server was last asked about packages that lack only files, whether they have their turn or not. */
        val lastAskedAll = Meta("lastAskedAll", Long.serializer())
        val sizes = Meta("sizes", LearnedSizes.serializer())

        /** After a pull that was broken off: whether files had the first turn the last time, or the news. */
        val filesWentFirst = Meta("filesWentFirst", Boolean.serializer())

        /** How many items the last pages with news were asked for with; see pull(). */
        val pageItems = Meta("pageItems", Int.serializer())
        val rules = Meta("rules", Rules.serializer())

        /** The person's own wish that large files wait for Wi-Fi. What the administrator asks for stands above it. */
        val wifiOnly = Meta("wifiOnly", Boolean.serializer())
        val wipe = Meta("wipe", WipeState.serializer())
        val resending = Meta("resending", Resending.serializer())

        fun clear(tx: Writer) {
            tx.execute("DELETE FROM meta")
        }
    }
}

internal val registryMigrations: List<Migration> = listOf(
    statements(
        "CREATE TABLE people (id TEXT PRIMARY KEY NOT NULL, plain TEXT NOT NULL, names BLOB NOT NULL, " +
            "salt BLOB, wrapped BLOB)",
        "CREATE TABLE enrolments (id TEXT PRIMARY KEY NOT NULL, plain TEXT NOT NULL)",
        "CREATE TABLE accepted (site TEXT NOT NULL, account TEXT NOT NULL, form TEXT NOT NULL, " +
            "plain TEXT NOT NULL, box BLOB NOT NULL, PRIMARY KEY (site, account, form))"
    )
)

internal val vaultMigrations: List<Migration> = listOf(
    statements(
        "CREATE TABLE meta (name TEXT PRIMARY KEY NOT NULL, plain TEXT NOT NULL)",
        "CREATE TABLE settings (name TEXT PRIMARY KEY NOT NULL, plain TEXT NOT NULL, box BLOB NOT NULL)",
        "CREATE TABLE objects (kind TEXT NOT NULL, id TEXT NOT NULL, generation INTEGER NOT NULL, " +
            "plain TEXT NOT NULL, box BLOB NOT NULL, PRIMARY KEY (kind, id))",
        "CREATE INDEX objects_generation ON objects (generation)",
        "CREATE TABLE versions (id TEXT PRIMARY KEY NOT NULL, form TEXT NOT NULL, plain TEXT NOT NULL, " +
            "box BLOB NOT NULL)",
        "CREATE INDEX versions_form ON versions (form)",
        "CREATE TABLE changes (record TEXT NOT NULL, n INTEGER NOT NULL, plain TEXT NOT NULL, " +
            "box BLOB NOT NULL, PRIMARY KEY (record, n))",
        "CREATE TABLE blocks (list TEXT NOT NULL, n INTEGER NOT NULL, generation INTEGER NOT NULL, " +
            "plain TEXT NOT NULL, PRIMARY KEY (list, n))",
        "CREATE TABLE block_indexes (list TEXT NOT NULL, n INTEGER NOT NULL, box BLOB NOT NULL, " +
            "PRIMARY KEY (list, n))",
        "CREATE TABLE block_bodies (list TEXT NOT NULL, n INTEGER NOT NULL, box BLOB NOT NULL, " +
            "PRIMARY KEY (list, n))",
        "CREATE TABLE files (id TEXT PRIMARY KEY NOT NULL, owner TEXT NOT NULL, plain TEXT NOT NULL, " +
            "box BLOB NOT NULL)",
        "CREATE INDEX files_owner ON files (owner)",
        "CREATE TABLE chunks (id TEXT NOT NULL, n INTEGER NOT NULL, box BLOB NOT NULL, PRIMARY KEY (id, n))",
        "CREATE TABLE records (id TEXT PRIMARY KEY NOT NULL, state TEXT NOT NULL, version TEXT NOT NULL, " +
            "plain TEXT NOT NULL, box BLOB NOT NULL)",
        "CREATE INDEX records_state ON records (state)",
        "CREATE INDEX records_version ON records (version)",
        "CREATE TABLE bodies (id TEXT PRIMARY KEY NOT NULL, plain TEXT NOT NULL, box BLOB NOT NULL)",
        "CREATE TABLE outbox (id TEXT PRIMARY KEY NOT NULL, record TEXT NOT NULL, plain TEXT NOT NULL, " +
            "about BLOB NOT NULL)",
        "CREATE INDEX outbox_record ON outbox (record)",
        "CREATE TABLE kept (id TEXT PRIMARY KEY NOT NULL, record TEXT NOT NULL, plain TEXT NOT NULL, " +
            "about BLOB NOT NULL)",
        "CREATE INDEX kept_record ON kept (record)",
        "CREATE TABLE sealed (name TEXT NOT NULL, part INTEGER NOT NULL, piece INTEGER NOT NULL, " +
            "box BLOB NOT NULL, PRIMARY KEY (name, part, piece))"
    )
)

private fun statements(vararg sql: String): Migration = { tx -> sql.forEach { tx.execute(it) } }

internal fun openRegistry(databases: Databases) = Store(databases, "registry", registryMigrations)

private const val VAULT = "vault-"

internal fun openVaultStore(databases: Databases, person: String) = Store(databases, VAULT + person, vaultMigrations)

/** The person whose store has this name, or null for another database. */
internal fun personOf(database: String): String? =
    if (database.startsWith(VAULT)) database.removePrefix(VAULT) else null
