// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.isUnsent
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** While much changes, the store is read again only this often. */
private const val BETWEEN_READS_MS = 500L

/** Changes of these may change what the state says about forms. */
private val aboutForms = setOf(Topic.LOCK, Topic.FORMS, Topic.SETTINGS)

/** Keeps what screens show about sending in step with the store. Everything here runs on one thread at a time. */
internal class StateKeeper(private val vault: Vault) {
    private val shown = MutableStateFlow(SyncState())
    val state: StateFlow<SyncState> = shown.asStateFlow()

    private val stale = Channel<Unit>(Channel.CONFLATED)
    private val reading = Mutex()
    private var formsChanged = true
    private var sending = emptySet<String>()

    fun set(change: (SyncState) -> SyncState) = shown.update(change)

    /** Notes which packages have bytes on their way now. */
    fun sending(packages: Set<String>) {
        sending = packages
        stale.trySend(Unit)
    }

    fun noticed(topics: Set<Topic>) {
        if (topics.any { it in aboutForms }) formsChanged = true
        stale.trySend(Unit)
    }

    /** Reads again whenever something has changed, until it is cancelled. */
    suspend fun run() {
        for (change in stale) {
            read()
            delay(BETWEEN_READS_MS)
        }
    }

    suspend fun read() = reading.withLock {
        try {
            readForms()
            readStore()
        } catch (_: DeviceError) {
            // The store is being locked or deleted, or cannot be read; whoever uses it next reports that.
        }
    }

    private suspend fun readStore() {
        val (outbox, finished) = vault.db.read { tx ->
            Tables.outbox.all(tx).filter { it.isUnsent } to
                tx.query("SELECT id FROM records WHERE state = ?", RecordState.FINAL.key) { it.text(0) }
        }
        val (drafts, last) = vault.db.read { tx ->
            Tables.records.countBy(tx, "state", RecordState.DRAFT.key) to Meta.lastSync.get(tx)
        }
        // The store of an earlier enrolment may hand some in for this one. They count only here.
        val counted = outbox.filter { it.recordIn.isEmpty() || it.state == PackageState.ATTENTION }
        val offlineTooLong = vault.offlineTooLong()
        val refused = vault.personRow().refused
        set { old ->
            old.copy(
                locked = !vault.unlocked.value,
                unsent = (finished + counted.map { it.record }).toSet().size,
                attention = outbox.count { it.state == PackageState.ATTENTION },
                drafts = drafts.toInt(),
                progress = outbox.associate { it.record to progressOf(it) },
                lastSync = last ?: 0,
                offlineTooLong = offlineTooLong,
                refused = refused
            )
        }
    }

    /** What can be known only while the store is open. Takes a while, so it is read only when it may have changed. */
    private suspend fun readForms() {
        if (!formsChanged || !vault.unlocked.value) return
        formsChanged = false
        try {
            val updateNeeded = vault.records.appTooOld()
            val changed = vault.library.forms()
                .filter { it.question == KeyQuestion.KEYS || it.question == KeyQuestion.OPENED }
                .map { it.id }
            val missing = vault.library.missingFiles().size
            set { it.copy(updateNeeded = updateNeeded, keysChanged = changed, formFilesMissing = missing) }
        } catch (e: DeviceError) {
            formsChanged = true
            throw e
        }
    }

    private fun progressOf(p: PackageRow) = RecordProgress(
        state = when {
            p.id in sending -> RecordProgress.State.SENDING
            p.state == PackageState.ATTENTION -> RecordProgress.State.ATTENTION
            else -> RecordProgress.State.WAITING
        },
        sent = p.parts.sumOf { it.have },
        size = p.parts.sumOf { it.size },
        reason = p.reason,
        nextAt = p.nextAt,
        byHand = !p.auto
    )
}
