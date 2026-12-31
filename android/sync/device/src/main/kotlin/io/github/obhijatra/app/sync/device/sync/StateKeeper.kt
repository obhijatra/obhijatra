// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.Ledger
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** While much changes, what is shown follows only this often. */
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
        val ledger = vault.ledger()
        val last = vault.db.read { Meta.lastSync.get(it) }
        val offlineTooLong = vault.offlineTooLong()
        val refused = vault.personRow().refused
        val holdsLargeFiles = vault.holdsLargeFiles()
        set { old ->
            old.copy(
                locked = !vault.unlocked.value,
                unsent = ledger.unsent,
                attention = ledger.attention,
                drafts = ledger.drafts,
                progress = ledger.progress.with(onTheirWay(ledger)),
                lastSync = last ?: 0,
                offlineTooLong = offlineTooLong,
                refused = refused,
                holdsLargeFiles = holdsLargeFiles
            )
        }
    }

    /** The few of which bytes are on their way at this moment. */
    private fun onTheirWay(ledger: Ledger): Map<String, RecordProgress> =
        sending.mapNotNull { ledger.packages[it] }.filter { it.isUnsent }
            .associate { it.record to it.progress.copy(state = RecordProgress.State.SENDING) }

    /** What can be known only while the store is open. Takes a while, so it is read only when it may have changed. */
    private suspend fun readForms() {
        if (!formsChanged || !vault.unlocked.value) return
        formsChanged = false
        try {
            val updateNeeded = vault.records.appTooOld()
            val changed = vault.library.forms()
                .filter { it.question == KeyQuestion.KEYS || it.question == KeyQuestion.OPENED }
                .map { it.id }
            val missing = vault.library.missingFiles()
            set {
                it.copy(
                    updateNeeded = updateNeeded,
                    keysChanged = changed,
                    formFilesMissing = missing.size,
                    largeFormFileMissing = missing.any { file -> cargoOf(file.size) == Cargo.LARGE_FILE }
                )
            }
        } catch (e: DeviceError) {
            formsChanged = true
            throw e
        }
    }
}
