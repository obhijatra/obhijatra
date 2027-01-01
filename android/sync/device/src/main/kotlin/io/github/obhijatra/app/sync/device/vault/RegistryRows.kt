// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.StretchCost
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.JsonObject

// The rows of the database "registry": the people who use this phone, and the names of their keys in the
// phone's key store.

/** The data key, wrapped by the PIN and the key store together. */
internal class Wrapping(val salt: ByteArray, val cost: StretchCost, val box: ByteArray)

@Serializable
internal data class PersonRow(
    val id: String,
    val site: String,
    /** Where the server is, for example https://survey.example.org. */
    val url: String,
    /** The address the server gives for itself, when the person joined and now; "" if none. */
    val firstUrl: String,
    val announced: String,
    /** The site's signing keys: one, or the old and then the new one while the server changes it. */
    val siteKeys: List<
        @Serializable(JwkSerializer::class)
        Jwk
        >,
    /** Keys of later enrolments at this site. They count for receipts only. */
    val laterKeys: List<
        @Serializable(JwkSerializer::class)
        Jwk
        > = emptyList(),
    /** The site's sealing keys, for every form that is not end-to-end encrypted. */
    val seal: List<String>,
    /** When the newest description of the site was signed. */
    val siteIat: Long,
    val device: String,
    val account: String,
    /** The name of the key for requests in the phone's key store. */
    val requestKey: String,
    /** The same for signing packages. Null once nothing new can be made here. What waits is signed already. */
    val recordKey: String?,
    val wrongPins: Int = 0,
    /** By the phone's clock, and by the time that does not follow the clock. */
    val lastWrongAt: Long = 0,
    val lastWrongElapsed: Long = 0,
    /** Set while the server does not accept this device any more: "unknown_device" and so on. */
    val refused: String = "",
    /** When a signed page last showed that this device may go on, by the phone's clock. */
    val lastPull: Long = 0,
    /** The later enrolment to which the person has taken what was here; "" if none. */
    val heir: String = "",
    /** Earlier enrolments of which the person has said that they are somebody else's. */
    val strangers: List<String> = emptyList(),
    /** Grows with every enrolment on this phone, whatever its clock says. */
    val order: Long,
    val createdAt: Long,
    /** The same for everybody at one site; see [Registry.settle] and [Registry.changeOffice]. */
    val office: OfficeRow = OfficeRow(siteKeys, siteIat),
    /** Names for the lock screen, encrypted with the phone's own key; see Registry. */
    @Transient val names: ByteArray = none,
    private val cost: List<Int> = emptyList(),
    @Transient private val salt: ByteArray? = null,
    @Transient private val wrapped: ByteArray? = null
) {
    /**
     * Null in a store that is only an outbox: after a wipe, or when the person has taken everything else along
     * to a later enrolment.
     */
    val wrapping: Wrapping?
        get() {
            val (memory, passes, lanes) = cost.ifEmpty { return null }
            return Wrapping(salt ?: return null, StretchCost(memory, passes, lanes), wrapped ?: return null)
        }

    fun with(wrapping: Wrapping?): PersonRow = copy(
        cost = wrapping?.cost?.run { listOf(memory, passes, lanes) }.orEmpty(),
        salt = wrapping?.salt,
        wrapped = wrapping?.box
    )

    companion object {
        val none = ByteArray(0)

        val boxes = Boxes<PersonRow>(
            columns = listOf("names", "salt", "wrapped"),
            of = { listOf(it.names, it.salt, it.wrapped) },
            put = { row, (names, salt, wrapped) -> row.copy(names = names ?: none, salt = salt, wrapped = wrapped) }
        )
    }
}

/**
 * Whom this phone believes at an address inside an office, for all enrolments at one site (contracts/osp-v1.md, "A
 * server with a certificate of its own"). It is apart from what one enrolment trusts, because a new code replaces it
 * for the older ones as well: the code may have been given because the key before was stolen.
 *
 * It is not encrypted by a PIN, like all of this database: records are sent before anybody has unlocked their store.
 */
@Serializable
internal data class OfficeRow(
    /** The keys that may name authorities: that of the newest enrolment, and those that followed it. */
    val keys: List<
        @Serializable(JwkSerializer::class)
        Jwk
        >,
    /** When the description was signed from which this comes. An older one counts for nothing. */
    val iat: Long,
    /** The certificates of the authorities, as they stood there. */
    val authorities: List<String> = emptyList(),
    /** Of the enrolment that brought this; grows with every code that a server has taken. See [Registry.settle]. */
    val number: Long = 0
) {
    fun forRequests() = OfficeAuthorities(keys.first().kid, authorities)
}

/**
 * True for two enrolments of one account. The site's key need not be the same: it may have been stolen or lost
 * between them, and the person compared the new one with the administrator's screen.
 */
internal fun isSamePerson(a: PersonRow, b: PersonRow): Boolean = a.site == b.site && a.account == b.account

/** The newest enrolment of the same account after this one. */
internal fun newerOf(old: PersonRow, all: List<PersonRow>): PersonRow? =
    all.filter { isSamePerson(it, old) && it.order > old.order }.maxByOrNull { it.order }

/** An enrolment that has begun. Kept so that a lost answer or an app that died does not waste the code. */
@Serializable
internal data class EnrolmentRow(
    val id: String,
    val url: String,
    val code: String,
    /** Of the site's key, from the link or compared by the person. */
    val fingerprint: String,
    /** Names of keys in the phone's key store. */
    val requestKey: String,
    val recordKey: String,
    val createdAt: Long,
    val granted: Granted? = null
)

@Serializable
internal data class Granted(
    val device: String,
    val account: String,
    val person: String,
    val site: String,
    val siteName: String,
    val siteUrl: String,
    @Serializable(JwkSerializer::class) val siteKey: Jwk,
    val siteIat: Long,
    val seal: List<String>,
    val office: OfficeRow = OfficeRow(listOf(siteKey), siteIat),
    /** The keys that counted at the site then, if the person has said yes to [siteKey] in their place. */
    val instead: List<
        @Serializable(JwkSerializer::class)
        Jwk
        > = emptyList()
)

/** The keys that a person has accepted for one form; see Trust. */
@Serializable
internal data class AcceptedRow(
    val site: String,
    val account: String,
    /** The hash of the form's project and name. */
    val form: String,
    @Transient val box: ByteArray = PersonRow.none
)

internal object JwkSerializer : KSerializer<Jwk> {
    override val descriptor: SerialDescriptor = JsonObject.serializer().descriptor

    override fun serialize(encoder: Encoder, value: Jwk) =
        encoder.encodeSerializableValue(JsonObject.serializer(), value.toJson())

    override fun deserialize(decoder: Decoder): Jwk =
        requireNotNull(Jwk.of(decoder.decodeSerializableValue(JsonObject.serializer()))) { "not a key" }
}
