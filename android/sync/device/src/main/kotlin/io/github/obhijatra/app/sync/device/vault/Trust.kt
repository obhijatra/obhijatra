// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.sync.device.sync.Encryption
import io.github.obhijatra.app.sync.device.sync.FormItem
import io.github.obhijatra.app.sync.device.unlessDamaged
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer

// For an end-to-end encrypted form the person decides which keys to trust, not the server: a server that
// somebody has taken over could name a key of its own (contracts/osp-v1.md, "form"). What was accepted is kept
// for the account, outside of its store, so that it outlasts the form's deletion, a new ID of the form, and the
// store itself.

/** What the person has to be asked about the keys of a form before they are used. */
enum class KeyQuestion {
    NOTHING,

    /** Nobody has accepted any yet, and until then no record can be begun or finished. */
    FIRST,

    /** The server names other keys. The accepted ones go on being used. */
    KEYS,

    /**
     * The server says that it may open the records from now on. The accepted keys go on being used. The person
     * asks the key holder whether this is intended.
     */
    OPENED,

    /** The server names no key at all. There is nothing to accept, only to report. */
    NONE_LEFT
}

internal data class Decision(
    /** The keys that records are sealed for now; null as long as the server's own keys do. */
    val accepted: List<String>?,
    val question: KeyQuestion
)

/** What the person has to be asked, now that the server names these keys. */
internal fun decide(accepted: List<String>?, now: Encryption): Decision {
    val named = recipientsOf(now)
    if (accepted == null) {
        if (now.mode != E2EE) return Decision(null, KeyQuestion.NOTHING)
        return Decision(null, if (named.isEmpty()) KeyQuestion.NONE_LEFT else KeyQuestion.FIRST)
    }
    if (now.mode == SEALED) return Decision(accepted, KeyQuestion.OPENED)
    // A later version of the server may know more ways than this app does.
    if (now.mode != E2EE) return Decision(accepted, KeyQuestion.NOTHING)
    val left = accepted.filter { it in named }
    val question = when {
        named.any { it !in accepted } -> KeyQuestion.KEYS
        left.isEmpty() -> KeyQuestion.NONE_LEFT
        else -> KeyQuestion.NOTHING
    }
    // A key that is taken away gives nobody more than they had.
    return Decision(left.ifEmpty { accepted }, question)
}

/** What makes a form the same form, whatever ID the server gives it: its project and its name there. */
@Serializable
internal data class FormName(val project: String, val xmlFormId: String)

internal val FormItem.formName: FormName get() = FormName(project, xmlFormId)

internal const val E2EE = "e2ee"
internal const val SEALED = "sealed"

/** The keys that the server names for a form. */
internal fun recipientsOf(e: Encryption): List<String> = if (e.mode == E2EE) e.recipients else emptyList()

private val listOfKeys = ListSerializer(String.serializer())

internal class Trust(private val registry: Registry, private val person: String) {
    /**
     * The keys that count for a form, and what has to be asked. What cannot be read any more had been accepted once,
     * so then the person is asked in any case: also when the server says that it may open the records.
     *
     * [begun] is what the form was called when a record of it was begun. What was accepted under that name counts for
     * the record: a server that somebody has taken over may put a form of another name in its place.
     */
    suspend fun decide(form: FormItem, begun: FormName? = null): Decision {
        val before = begun?.let { known(it) }?.takeIf { it.keys != null || it.isDamaged }
        val known = before ?: known(form.formName)
        val decision = decide(known.keys, form.encryption)
        val asks = !known.isDamaged || decision.question != KeyQuestion.NOTHING
        return if (asks) decision else decision.copy(question = KeyQuestion.OPENED)
    }

    /** What the person has accepted. */
    private class Known(val keys: List<String>?, val isDamaged: Boolean)

    private suspend fun known(form: FormName): Known {
        val key = keyOf(form)
        val row = registry.db.read { Tables.accepted.get(it, key.site, key.account, key.form) }
            ?: return Known(null, isDamaged = false)
        val keys = unlessDamaged { registry.open(placeOf(row), listOfKeys, row.box) }
        return Known(keys, isDamaged = keys == null)
    }

    /** The person trusts these keys, or with null the server itself. */
    suspend fun accept(form: FormItem, keys: List<String>?) = registry.trusting.withLock { store(form.formName, keys) }

    /** Forgets a key that the server has taken away. If it ever comes back, it is a new one. */
    suspend fun noteTaken(form: FormItem) = registry.trusting.withLock {
        val old = known(form.formName).keys
        val left = decide(old, form.encryption).accepted
        if (left != null && left.size != old?.size) store(form.formName, left)
    }

    /** Takes over what the same person accepted under another account. What is known here stays. */
    suspend fun takeOver(from: PersonRow) = registry.trusting.withLock {
        val me = registry.person(person)
        for (old in registry.db.read { Tables.accepted.all(it, from.site, from.account) }) {
            val keys = unlessDamaged { registry.open(placeOf(old), listOfKeys, old.box) }
            val row = old.copy(site = me.site, account = me.account)
            // What cannot be read any more cannot be read there either, so the person is asked again; see decide().
            val box = keys?.let { registry.lock(placeOf(row), listOfKeys, it) } ?: old.box
            registry.db.write { tx ->
                if (!Tables.accepted.has(tx, row.site, row.account, row.form)) {
                    Tables.accepted.put(tx, row.copy(box = box))
                }
            }
        }
    }

    /** Forgets what the person accepted, once no store of their account is left on this phone. */
    suspend fun forget() {
        val me = registry.person(person)
        registry.db.write { tx ->
            val all = Tables.people.all(tx)
            val other = all.any { it.id != person && it.wrapping != null && isSamePerson(it, me) }
            if (!other) Tables.accepted.delete(tx, me.site, me.account)
        }
    }

    private suspend fun store(form: FormName, keys: List<String>?) {
        val key = keyOf(form)
        val box = keys?.let { registry.lock(placeOf(key), listOfKeys, it) }
        registry.db.write { tx ->
            if (box != null) {
                Tables.accepted.put(tx, key.copy(box = box))
            } else {
                Tables.accepted.delete(tx, key.site, key.account, key.form)
            }
        }
    }

    private suspend fun keyOf(form: FormName): AcceptedRow {
        val me = registry.person(person)
        return AcceptedRow(me.site, me.account, sha256("${form.project}|${form.xmlFormId}"))
    }

    private fun placeOf(row: AcceptedRow) = "accepted|${row.site}|${row.account}|${row.form}"
}
