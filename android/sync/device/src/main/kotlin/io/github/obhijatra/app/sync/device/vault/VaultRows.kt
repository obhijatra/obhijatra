// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.Digest
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient

// The rows of a database "vault-<person>", which holds one person's data.
//
// Every field called "box" is encrypted under the person's data key. The other fields can be read without the
// PIN. They are random IDs, states, counts, sizes and times, and exist so that records which are already sealed
// can be sent while the store is locked. (On top of that the whole file is encrypted by the phone.)

private val none = ByteArray(0)

/** Where the pull has got to. */
@Serializable
internal data class PullState(
    val cursor: String = "",
    /** Counts complete states. Whatever carries an older number when one ends is removed. */
    val generation: Long = 0,
    /** A complete state is arriving. */
    val resetting: Boolean = false,
    /** A complete state has arrived in full at least once. */
    val whole: Boolean = false,
    /** Number of the pull that began last. One that was broken off goes on under its number. */
    val number: Long = 0,
    /** That pull has not ended yet. */
    val open: Boolean = false,
    /** Number of the pull that brought the newest complete state; 0 for none. */
    val wholeIn: Long = 0,
    /** Something here is damaged, and a complete state is wanted because of that; see VaultContext.fetchAllAgain. */
    val again: Boolean = false,
    /** Number of the next block of list rows. */
    val nextBlock: Long = 1
)

/** The end of the chain of packages this device has made. */
@Serializable
internal data class ChainState(
    val seq: Long = 0,
    /** The hash of the newest manifest, without its signature. */
    val last: String = ""
)

/** The result of a command. */
@Serializable
internal data class Report(val id: String, val result: String)

/** An order to send again that has been begun, and when. There may be no room yet for all of it. */
@Serializable
internal data class Resending(val command: String, val at: Long)

/** An order to wipe that has not been carried out yet. */
@Serializable
internal data class WipeState(
    val command: String,
    /** What becomes of finished records: "send" or "drop". */
    val records: String
)

/** What was learned about the size of requests, for an app that starts again; see Pace. */
@Serializable
internal data class LearnedSizes(
    val limit: Long,
    val lost: Long,
    /** By the phone's clock. */
    val lostUntil: Long,
    val most: Long
)

/** Those of the administrator's rules that also count while the store is locked. */
@Serializable
internal data class Rules(val wifiOnly: Boolean, val maxOfflineDays: Int)

/** An encrypted setting made on this phone, or the key for the names of files. */
@Serializable
internal data class SettingRow(val name: String, @Transient val box: ByteArray = none)

/** An object from the server. */
@Serializable
internal data class ObjectRow(
    val kind: String,
    val id: String,
    val generation: Long,
    /** For messages: the person has seen it. */
    val read: Boolean = false,
    @Transient val box: ByteArray = none
)

@Serializable
internal data class VersionRow(
    val id: String,
    val form: String,
    /** Grows, so that the newest version of a form can be told. */
    val order: Long,
    @Transient val box: ByteArray = none
)

/** What a finished record of this phone does to one row of a shared list; see Changes. */
@Serializable
internal data class ChangeRow(
    val record: String,
    /** The place of the change in its record. */
    val n: Int,
    /** The place of the record in the chain of packages: later changes lie on top of earlier ones. */
    val seq: Long,
    /** From the record, which may be deleted before its changes; see [RecordRow]. */
    val group: String,
    val instance: String,
    /** The instances of the corrections that were finished here since. The server's item may name one of them. */
    val later: List<String> = emptyList(),
    val item: String = "",
    val receivedIn: Long = 0,
    /** The server refused the record for good, and not only because it does not know the form now. */
    val refused: Boolean = false,
    @Transient val box: ByteArray = none
)

/** Many rows of one list, whose boxes stand in two other tables; see Rows. */
@Serializable
internal data class BlockRow(val list: String, val n: Long, val generation: Long, val count: Int)

@Serializable
internal data class FileRow(
    val id: String,
    /** The record the file belongs to, or "library" for files of forms. */
    val owner: String,
    /** Bytes stored so far, and how many there will be. */
    val have: Long = 0,
    val size: Long,
    val complete: Boolean = false,
    /** For a file copied from an earlier revision of the record: the instance of that revision. */
    val from: String = "",
    @Transient val box: ByteArray = none
)

@Serializable
internal enum class RecordState {
    @SerialName("draft")
    DRAFT,

    @SerialName("final")
    FINAL,

    @SerialName("sent")
    SENT;

    /** As the column holds it. */
    val key: String get() = name.lowercase()
}

@Serializable
internal data class RecordRow(
    val id: String,
    val state: RecordState,
    val form: String,
    val version: String,
    /** "uuid:…", as in the record's own meta/instanceID. */
    val instance: String,
    val createdAt: Long,
    val updatedAt: Long,
    val finalAt: Long = 0,
    val sentAt: Long = 0,
    /** When the copy on this phone is deleted; 0 while it is not decided. */
    val purgeAt: Long = 0,
    val keepDays: Int = 0,
    /** From the receipt. */
    val status: String = "",
    val reason: String = "",
    /** What the office decided about it: the state of its "submission" item; "" while unknown. */
    val review: String = "",
    /** How it was sealed; "" for a draft. */
    val mode: String = "",
    /** The first record of a row of corrections: on the server they are all one record. */
    val group: String,
    /** The server's ID of the "submission" item that tells about it; "" while unknown. */
    val item: String = "",
    /** The device ID that handed it in; "" while it is not sent. */
    val sentBy: String = "",
    /** One more than the number of the pull before its receipt came; 0 until there is a receipt. */
    val receivedIn: Long = 0,
    /** The server does not have it any more. */
    val gone: Boolean = false,
    @Transient val box: ByteArray = none
)

@Serializable
internal data class BodyRow(val id: String, @Transient val box: ByteArray = none)

/** A part of a package: the content or a file. [have] counts what the server is known to hold. */
@Serializable
internal data class Part(val sha256: String, val size: Long, val have: Long = 0) {
    constructor(sealed: Digest) : this(sealed.sha256, sealed.size)

    val digest: Digest get() = Digest(sha256, size)
}

/** What the server made of a package. */
@Serializable
internal data class Outcome(
    val status: String,
    val reason: String,
    /** When the receipt came, by the phone's clock. */
    val at: Long
)

@Serializable
internal enum class PackageState {
    @SerialName("waiting")
    WAITING,

    /** After a signed refusal: a person must decide. */
    @SerialName("attention")
    ATTENTION,

    /** The server has it, and only the store that holds the record has to hear about it. */
    @SerialName("done")
    DONE
}

@Serializable
internal data class PackageRow(
    val id: String,
    /** The device that signed the manifest. Only that one can send it. */
    val device: String,
    val seq: Long,
    val record: String,
    /** The person whose store holds the record; "" for this one. */
    val recordIn: String = "",
    val instance: String,
    val replaces: String = "",
    val form: String,
    val version: String,
    val mode: String,
    /** The signed manifest, and its hash without the signature. */
    val manifest: String,
    val hash: String,
    /** The name of the sealed bytes. A new manifest around them has another ID than this. */
    val bytes: String,
    /** The first is the content. */
    val parts: List<Part>,
    val state: PackageState = PackageState.WAITING,
    val reason: String = "",
    /** For [PackageState.DONE]. */
    val outcome: Outcome? = null,
    /** The form version for which a new manifest was made because the server did not know the first. */
    val triedVersion: String = "",
    /** False for forms that are sent only when the person asks. */
    val auto: Boolean = true,
    val attempts: Int = 0,
    /** How often the server threw away a file of it that had arrived in full. */
    val thrownAway: Int = 0,
    /** A request with it and others failed. It goes in one of its own until the server has answered for it. */
    val alone: Boolean = false,
    /** The server may have more of it than is noted here, or less. It is asked about it before any file goes. */
    val inDoubt: Boolean = false,
    val nextAt: Long = 0,
    /** When the record was finished. */
    val createdAt: Long,
    /** The form's project, name and version, for a server that knows it under another ID; see Registry. */
    @Transient val about: ByteArray = none
)
