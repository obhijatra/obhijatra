// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.BAD_PAGE
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.ObjectRow
import io.github.obhijatra.app.sync.device.vault.PreparedBlocks
import io.github.obhijatra.app.sync.device.vault.PullState
import io.github.obhijatra.app.sync.device.vault.PulledRow
import io.github.obhijatra.app.sync.device.vault.Rules
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.VersionRow

/** Far more than a page of the server holds, which ends it at about 256 KiB. */
private const val LARGEST_PAGE = 16 shl 20
private const val USUAL_PAGE = 256L shl 10

/** So many items are asked for first on a line that gives no trouble. */
private const val USUAL_ITEMS = 100
private const val MOST_ITEMS = 1000

private const val SITE = "site"
private const val FORM = "form"
private const val LIST = "list"
private const val ENTITY = "entity"
private const val COMMAND = "command"

/** Kinds that are kept as they came. Others, from a newer server, are passed over. */
private val kept = setOf(SITE, "account", "project", FORM, LIST, "submission", "message")

private val topics = mapOf(
    ENTITY to Topic.ROWS,
    LIST to Topic.ROWS,
    "message" to Topic.MESSAGES,
    SITE to Topic.SETTINGS,
    "account" to Topic.SETTINGS,
    "submission" to Topic.RECORDS
)

/**
 * Fetches everything that changed. Needs the open store. Returns the orders of the last page. [progress] is told of
 * every page that brought something new.
 */
internal suspend fun pull(vault: Vault, client: Client, progress: () -> Unit): List<Order> {
    var limit = firstLimit(vault)
    var most = MOST_ITEMS
    // A page of so few items is not lost because of its size.
    var few = 1
    var gotThrough = false
    begin(vault)
    while (true) {
        val state = readState(vault)
        val fetched = try {
            fetchPage(vault, client, state.cursor, limit)
        } catch (e: DeviceError) {
            if (!gotThrough || !e.isTooSlow) throw e
            // A smaller page has a better chance, and so have those after it: a line that cuts every long answer would
            // lose one of two for ever.
            if (limit > few) most = maxOf(few, limit / 2)
            limit = minOf(most, USUAL_ITEMS)
            gotThrough = false
            continue
        }
        gotThrough = true
        val (page, orders) = fetched
        if (page.items.isNotEmpty()) few = maxOf(1, (SMALLEST_CHUNK * page.items.size / fetched.bytes).toInt())
        if (noteWipe(vault, orders)) return orders
        if (page.items.size > orders.size) vault.ensureRoomForNotes(USUAL_PAGE)
        if (!apply(vault, state, page)) {
            begin(vault)
            continue
        }
        if (page.items.size > orders.size) progress()
        if (!page.more) return orders
        noteLimit(vault, limit * 2)
        limit = minOf(most, limit * 2)
    }
}

/**
 * Looks for orders while news cannot be stored: the store is locked, or full. So a lost phone obeys as well. They are
 * on every page, so one page is enough. Nothing else of it is used; it is fetched again.
 */
internal suspend fun lookForOrders(vault: Vault, client: Client): List<Order> {
    val (_, orders) = fetchPage(vault, client, readState(vault).cursor, limit = 1)
    noteWipe(vault, orders)
    ifRoom { vault.heard() }
    return orders
}

/**
 * Whether files go before the news this time. A page that is more than the line carries breaks off every exchange that
 * begins with it, and no file would ever have its turn. So after a pull that was broken off they take turns: a file may
 * be too much for the line as well.
 */
internal suspend fun filesGoFirst(vault: Vault): Boolean {
    if (!readState(vault).open) return false
    var isTheirTurn = false
    ifRoom {
        isTheirTurn = vault.db.write { tx ->
            (Meta.filesWentFirst.get(tx) != true).also { Meta.filesWentFirst.put(tx, it) }
        }
    }
    return isTheirTurn
}

/**
 * How many items to ask for first: half as many after every pull that was broken off. It makes no difference how that
 * came about, because the app may have been ended before a line that stands still was given up.
 */
private suspend fun firstLimit(vault: Vault): Int {
    val last = vault.db.read { Meta.pageItems.get(it) } ?: USUAL_ITEMS
    val first = if (readState(vault).open) maxOf(1, last / 2) else USUAL_ITEMS
    noteLimit(vault, first)
    return first
}

/** Remembers what the first page is to be half of if this pull is broken off. */
private suspend fun noteLimit(vault: Vault, items: Int) {
    val limit = minOf(items, 2 * USUAL_ITEMS)
    if (vault.db.read { Meta.pageItems.get(it) } != limit) ifRoom { vault.db.write { Meta.pageItems.put(it, limit) } }
}

private data class Fetched(val page: Page, val orders: List<Order>, val bytes: Int)

/** Counts the pulls, so that a receipt can be told to have come before one. */
private suspend fun begin(vault: Vault) = vault.db.write { tx ->
    val now = Meta.pull.get(tx) ?: PullState()
    if (!now.open) Meta.pull.put(tx, now.copy(number = now.number + 1, open = true))
}

private suspend fun readState(vault: Vault): PullState = vault.db.read { Meta.pull.get(it) } ?: PullState()

/** Fetches one page and checks that the site made exactly this page for this request. */
private suspend fun fetchPage(vault: Vault, client: Client, cursor: String, limit: Int): Fetched {
    val askedAt = vault.phone.now()
    val from = if (cursor.isEmpty()) "" else "cursor=${percentEncoded(cursor)}&"
    val (signed, bytes) = client.send(Request("GET", "/osp/v1/pull?${from}limit=$limit")) { answer ->
        val body = answer.bytes(LARGEST_PAGE)
        believePage(vault.personRow(), answer.j, answer.header("Obhijatra-Page").orEmpty(), body) to body.size
    }
    val page = signed.page
    // Without progress this would go on for ever.
    if (page.more && page.cursor == cursor) throw DeviceError(BAD_PAGE)
    forgetOldKey(vault, signed.signedBy)
    val orders = page.items.filter { it.kind == COMMAND && it.put }
        .map { Order(it.id, readCommand(it.data), ahead = askedAt - page.time) }
    return Fetched(page, orders, bytes)
}

private fun percentEncoded(text: String): String = text.utf8().joinToString("") { byte ->
    val c = (byte.toInt() and 0xff).toChar()
    if (c in 'a'..'z' || c in 'A'..'Z' || c in '0'..'9' || c in "-._~") "$c" else "%%%02X".format(byte)
}

/** A page made ready to be stored: everything encrypted, so that the transaction itself is short. */
private class Prepared(
    val generation: Long,
    val blocks: PreparedBlocks,
    val objects: List<ObjectRow>,
    val versions: List<VersionRow>,
    val rules: Rules?,
    /** Number of the next block after this page. */
    val nextBlock: Long
)

/**
 * Stores a page and the new cursor in one transaction. False if the pull was made to start again meanwhile, so that
 * this page is of no use.
 */
private suspend fun apply(vault: Vault, state: PullState, page: Page): Boolean {
    val ready = prepare(vault, state, page)
    val resetting = page.reset || state.resetting
    val ends = resetting && !page.more
    val stored = vault.db.write { tx ->
        val now = Meta.pull.get(tx) ?: PullState()
        if (now.cursor != state.cursor || now.nextBlock != state.nextBlock) return@write false
        store(tx, vault, ready, page.items.filter { !it.put })
        if (ends) dropOlder(tx, vault, ready.generation)
        Meta.pull.put(
            tx,
            now.copy(
                cursor = page.cursor,
                generation = ready.generation,
                resetting = resetting && page.more,
                whole = now.whole || ends,
                wholeIn = if (ends) now.number else now.wholeIn,
                open = page.more,
                again = now.again && !ends,
                nextBlock = ready.nextBlock
            )
        )
        true
    }
    if (!stored) return false
    vault.heard()
    val changed = page.items.filter { it.kind != COMMAND }.map { topics[it.kind] ?: Topic.FORMS }.toSet()
    vault.changed(*(if (ends) changed + topics.values + Topic.FORMS else changed).toTypedArray())
    return true
}

private suspend fun prepare(vault: Vault, state: PullState, page: Page): Prepared {
    // Everything a complete state mentions gets its number; what has an older one is removed at its end. When one
    // begins again before it ended, what was mentioned so far has an older one too.
    val generation = if (page.reset) state.generation + 1 else state.generation
    val (put, gone) = page.items.partition { it.put }
    val goneRows = gone.filter { it.kind == ENTITY }.map { it.id }
    val blocks = vault.rows.prepare(state.nextBlock, generation, rowsByList(put), goneRows)
    var next = blocks.next
    val versions = mutableListOf<VersionRow>()
    var rules: Rules? = null
    val objects = put.filter { it.kind in kept }.map { item ->
        when (item.kind) {
            SITE -> {
                val site = ItemKind.SITE.read(item.id, item.data)
                learnSite(vault, site.descriptor)
                rules = Rules(site.policy.wifiOnly, site.policy.maxOfflineDays)
            }

            FORM -> {
                versions += vault.library.prepareVersion(item.id, item.data, next++)
                vault.library.trust.noteTaken(ItemKind.FORM.read(item.id, item.data))
            }
        }
        vault.library.prepare(item.kind, item.id, generation, item.data)
    }
    return Prepared(generation, blocks, objects, versions, rules, next)
}

private fun store(tx: Writer, vault: Vault, ready: Prepared, gone: List<PageItem>) {
    for (row in ready.objects) {
        val read = Tables.objects.get(tx, row.kind, row.id)?.read ?: false
        Tables.objects.put(tx, row.copy(read = read))
    }
    ready.versions.forEach { Tables.versions.put(tx, it) }
    vault.rows.put(tx, ready.blocks)
    for (item in gone) {
        Tables.objects.delete(tx, item.kind, item.id)
        if (item.kind == LIST) vault.rows.drop(tx, item.id)
    }
    ready.rules?.let { Meta.rules.put(tx, it) }
}

/** Removes what a complete state did not mention. */
private fun dropOlder(tx: Writer, vault: Vault, generation: Long) {
    Tables.objects.deleteBelow(tx, "generation", generation)
    vault.rows.dropOlder(tx, generation)
}

private fun rowsByList(items: List<PageItem>): Map<String, List<PulledRow>> =
    items.filter { it.kind == ENTITY }.groupBy({ it.data["list"].asText().orEmpty() }) { (_, id, _, data) ->
        PulledRow(
            id = id,
            uuid = data["uuid"].asText().orEmpty(),
            label = data["label"].asText().orEmpty(),
            version = data["version"].asSize() ?: 0,
            data = textValues(data["data"])
        )
    }
