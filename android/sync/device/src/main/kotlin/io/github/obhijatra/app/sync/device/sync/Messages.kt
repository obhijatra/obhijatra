// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Digest
import io.github.obhijatra.app.core.crypto.Jwk
import kotlinx.serialization.json.JsonObject

// The messages of contracts/osp-v1.md that a device receives. Everything is checked before use, even when it
// is signed: a fault on the server must not break the store on the phone. What is checked is in
// MessageReaders.kt and ItemReaders.kt.

data class Hello(
    val osp: List<Long>,
    val site: String,
    val name: String,
    /** Of every key the server still signs with: more than one while it changes its key. */
    val fingerprints: List<String>,
    val time: Long,
    val nonce: String
)

data class SiteDescriptor(
    val id: String,
    val name: String,
    /** The address that the administrator has set; "" if none. */
    val url: String,
    val jwk: Jwk,
    /** The signing key that will take the place of [jwk]. */
    val nextJwk: Jwk?,
    /** Public sealing keys of the server. */
    val seal: List<String>,
    val iat: Long,
    /** The authorities that the server has made itself, for addresses inside an office. */
    val tls: List<String> = emptyList()
)

/** The administrator's rules. The defaults count where nothing is set. */
data class Policy(
    val pinMin: Int = 6,
    val lockAfterSeconds: Int = 900,
    /** 0 means no limit. */
    val maxOfflineDays: Int = 0,
    /** Large files wait for a network that is not metered. */
    val wifiOnly: Boolean = false,
    // Sealed, a file of this size still fits the fixed limit of 500 MiB.
    val maxFileBytes: Long = 499L shl 20,
    /** "" means that any version may begin new records. */
    val minApp: String = ""
)

/** One change in a page of the pull. [data] is what the server sent, checked for what this app relies on. */
data class PageItem(
    val kind: String,
    val id: String,
    /** False when the item was deleted; [data] is empty then. */
    val put: Boolean,
    val data: JsonObject
)

data class Page(
    val site: String,
    val device: String,
    val reset: Boolean,
    val more: Boolean,
    val cursor: String,
    /** The server's clock when it made the page. */
    val time: Long,
    val items: List<PageItem>
)

data class CommandItem(
    val type: String,
    /** For "resend": only records finished after this time, in milliseconds; 0 for all. */
    val since: Long,
    /** For "wipe": "drop" also deletes finished records that have not been sent. */
    val records: String
)

data class Receipt(
    /** The device whose request was answered. */
    val device: String,
    val packageId: String,
    val manifest: String,
    /** "accepted", "duplicate", "quarantined" or "rejected". */
    val status: String,
    val reason: String,
    /** The server's clock when it was signed. */
    val at: Long
)

data class Missing(val sha256: String, val have: Long)

data class PackageResult(
    val packageId: String,
    val state: String,
    val receipt: String,
    /** Why the server could not deal with it now; only when it "failed". */
    val code: String,
    val missing: List<Missing>
)

/** What the server says after it has taken in a device's keys. */
data class Enrolled(val device: String, val account: String, val name: String)

// ---- What the pages carry. Each has the server's ID for it. ----

data class SiteItem(
    val id: String,
    val name: String,
    val languages: List<String>,
    val policy: Policy,
    val descriptor: String
)

data class AccountItem(
    val id: String,
    val name: String,
    val capabilities: List<String>,
    val properties: Map<String, String>
)

data class ProjectItem(
    val id: String,
    val name: String,
    val description: String,
    val colour: String,
    /** What the person may do in this project. */
    val capabilities: List<String>
)

data class FormItem(
    val id: String,
    val project: String,
    val xmlFormId: String,
    val name: String,
    /** The name in other languages, by language code. */
    val titles: Map<String, String>,
    val versionId: String,
    val version: String,
    /** "open", or "closing" when it takes no new records. */
    val state: String,
    val xform: Digest,
    val attachments: List<FormAttachment>,
    val encryption: Encryption,
    val settings: FormSettings
)

data class FormAttachment(
    val name: String,
    val type: String,
    /** A file to download … */
    val file: Digest?,
    /** … or the ID of a list whose rows are on this phone. */
    val list: String?
)

/** [recipients] count only for "e2ee"; a "sealed" form uses the site's own keys. */
data class Encryption(val mode: String, val recipients: List<String> = emptyList())

data class FormSettings(val autoSend: Boolean, val keepSentDays: Int, val allowEditSent: Boolean)

data class ListItem(
    val id: String,
    val project: String,
    val name: String,
    val title: String,
    val properties: List<String>
)

data class SubmissionItem(
    val id: String,
    val instance: String,
    val form: String,
    val state: String,
    val note: String,
    /** How many revisions the server has, from 1. */
    val revision: Long,
    val mayEdit: Boolean,
    /**
     * "waiting" while a change of a shared list in it has not been dealt with; otherwise "done". "" from a
     * server that does not say.
     */
    val lists: String
)

data class MessageItem(val id: String, val title: String, val body: String, val from: String, val at: Long)
