// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.BadJsonException
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.SigningKey
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256Base64url
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.token
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.stability.Witness
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.net.URI
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** A sign of life that takes longer than this shows no connection that is worth using without being asked to. */
internal const val PROBE_TIMEOUT_MS = 8000L

/** A body from which nothing has come for this long is given up. */
private const val STALL_MS = 30_000L

/**
 * Requests may take this long, plus the time their bodies need at the slowest useful speed. Larger chunks than the
 * first go only over lines that take them in about ten seconds, so they get no more time than that one: otherwise a
 * line that stands still would hold up everything for half an hour.
 */
private const val BASE_TIMEOUT_MS = 30_000L
private const val SLOWEST_BYTES_PER_MS = 2

/** A nonce lives for 10 minutes; leave a margin. */
private const val NONCE_LIFE_MS = 8 * 60_000L
private const val MOST_HELLO = 4096
private const val MOST_REFUSAL = 64 shl 10

private val refusals = setOf(
    Code.NONCE_EXPIRED,
    Code.BAD_SIGNATURE,
    Code.UNKNOWN_DEVICE,
    Code.DEVICE_REVOKED,
    Code.ACCOUNT_DISABLED,
    Code.CODE_INVALID,
    Code.TOO_MANY_ATTEMPTS,
    Code.KEY_IN_USE,
    Code.CANNOT_OPEN
).associateBy { it.key }

/** Somebody answers, but the phone does not take him for the server. */
internal val certificateFaults = setOf(Code.CERTIFICATE_REFUSED, Code.CERTIFICATE_UNKNOWN)

internal class Request(
    val method: String,
    /** From the first "/" on, with every unusual character percent-encoded: it is signed as it stands. */
    val path: String,
    val body: ByteArray? = null,
    val type: String = "application/json",
    val headers: Map<String, String> = emptyMap(),
    /** Statuses besides 2xx that the caller deals with. */
    val expect: Set<Int> = emptySet()
)

/**
 * Speaks to one server in signed requests (contracts/osp-v1.md, sections 1 and 2). Signing and hashing take
 * their time, so nothing here is called on the main thread.
 */
internal class Client(
    private val phone: Phone,
    /** Where the server is now; see [followSite]. */
    @Volatile var url: String,
    private val site: String,
    /** The name of the key for requests in the phone's key store. */
    private val keyName: String,
    private val witness: Witness? = null,
    /** Asked before every request, because another enrolment at the same site may have learned something new. */
    private val office: suspend () -> OfficeAuthorities
) {
    private class Nonce(val value: String, val at: Long)

    @Volatile
    private var nonce: Nonce? = null

    @Volatile
    private var key: SigningKey? = null

    /** Milliseconds by which this phone's clock differs from the server's, if that is worth a word. */
    @Volatile
    var clockSkew: Long? = null
        private set

    /** Why the phone did not take whoever answered the last sign of life for the server; null if it did. */
    @Volatile
    private var refused: Code? = null

    /** Asks the server who it is, as the probe of the connection check. */
    suspend fun hello(): Hello {
        refused = null
        try {
            return sayHello(phone, url, PROBE_TIMEOUT_MS, office()).also { remember(it.nonce) }
        } catch (e: DeviceError) {
            refused = e.code.takeIf { it in certificateFaults }
            throw e
        }
    }

    /**
     * After signs of life that did not come back: what stands between the app and the server although there is a
     * network, or null if it is only the line. Whoever asked for them may have given up before the phone said so.
     */
    suspend fun barrier(): Code? = when {
        phone.network.facts.value.offline -> null
        phone.network.keepsAppFrom(hostOf(url)) -> Code.LOCAL_NETWORK_CLOSED
        else -> refused
    }

    /**
     * Sends a signed request and gives its answer to [read]. A nonce that has expired is replaced once. Throws a
     * DeviceError for every answer that is neither 2xx nor expected.
     */
    suspend fun <T> send(r: Request, read: suspend (Answer) -> T): T {
        val known = nonce
        if (known == null || phone.elapsed() - known.at > NONCE_LIFE_MS) {
            // This belongs to the request, which is not worth less because the line is slow.
            remember(sayHello(phone, url, BASE_TIMEOUT_MS, office()).nonce)
        }
        val answer = try {
            once(r)
        } catch (e: DeviceError) {
            if (!e.isCode(Code.NONCE_EXPIRED)) throw e
            once(r)
        }
        return answer.use { read(it) }
    }

    private suspend fun once(r: Request): Answer {
        val j = token()
        val headers = r.headers + ("Obhijatra-Request" to sign(Kind.REQUEST, claims(r, j), key())) +
            (if (r.body == null) emptyMap() else mapOf("Content-Type" to r.type))
        val size = r.body?.size?.toLong() ?: 0
        val start = phone.elapsed()
        val http = try {
            val request = HttpRequest(r.method, url + r.path, headers, r.body, office())
            request(phone, request, BASE_TIMEOUT_MS + minOf(size, FIRST_CHUNK) / SLOWEST_BYTES_PER_MS)
        } catch (e: DeviceError) {
            // With any other error the phone itself has said no, which tells nothing about the line.
            if (e.isCode(Code.NO_CONNECTION)) witness?.request(ok = false, ms = phone.elapsed() - start)
            throw e
        }
        val ms = phone.elapsed() - start
        remember(http.header("Obhijatra-Nonce"))
        clockSkew = http.header("Obhijatra-Clock-Skew")?.toLongOrNull()
        if (http.status in 200..299 || http.status in r.expect) {
            witness?.request(ok = true, ms)
            witness?.transfer(size, ms)
            return Answer(phone, http, j, witness)
        }
        val error = refusal(Answer(phone, http, j))
        // A refusal in the server's own words shows that the connection works. Anything else may come from a
        // login page or a proxy on the way.
        witness?.request(ok = error.code != Code.SERVER_ERROR, ms = phone.elapsed() - start)
        throw error
    }

    private fun claims(r: Request, j: String): JsonObject = buildJsonObject {
        put("s", site)
        put("m", r.method)
        put("u", r.path)
        put("n", nonce?.value.orEmpty())
        put("j", j)
        put("t", phone.now())
        r.body?.let { put("b", sha256Base64url(it)) }
    }

    private fun key(): SigningKey =
        key ?: (phone.keys.signingKey(keyName) ?: throw DeviceError(Code.KEYS_UNAVAILABLE)).also { key = it }

    private fun remember(value: String?) {
        if (!value.isNullOrEmpty()) nonce = Nonce(value, phone.elapsed())
    }
}

/** Asks for something that needs no identity. */
internal suspend fun <T> askOpenly(
    phone: Phone,
    url: String,
    office: OfficeAuthorities,
    timeoutMs: Long = BASE_TIMEOUT_MS,
    read: suspend (Answer) -> T
): T = Answer(phone, request(phone, HttpRequest("GET", url, office = office), timeoutMs), j = "").use { answer ->
    if (answer.status != 200) throw refusal(answer)
    read(answer)
}

internal suspend fun sayHello(phone: Phone, url: String, timeoutMs: Long, office: OfficeAuthorities): Hello =
    askOpenly(phone, "$url/osp/v1/hello", office, timeoutMs) { answer ->
        val hello = readHello(answer.json(MOST_HELLO))
            ?: throw DeviceError(Code.SERVER_ERROR, ErrorFacts(status = answer.status))
        if (1L !in hello.osp) throw DeviceError(Code.NOT_SUPPORTED)
        hello
    }

/**
 * What whoever answers at [url] says about the site, over a connection that nobody has checked; null if that is no
 * answer. It is no better than its signature: see [describeSite] and [learnAuthorities], and there is nothing else
 * that may ask in this way.
 */
internal suspend fun askUnchecked(phone: Phone, url: String): String? = try {
    withTimeoutOrNull(BASE_TIMEOUT_MS) { phone.http.askUnchecked(url) }
        ?.let { parseStrictObject(it)["site"].asText() }
} catch (_: IOException) {
    null
} catch (_: BadJsonException) {
    null
}

/** Sends with a time limit, which ends when the head of the answer is here; bodies have their own. */
private suspend fun request(phone: Phone, request: HttpRequest, timeoutMs: Long): HttpAnswer {
    var answer: HttpAnswer? = null
    try {
        val inTime = withTimeoutOrNull(timeoutMs) {
            answer = phone.http.send(request)
            true
        }
        return answer.takeIf { inTime == true } ?: throw noAnswer(phone, request)
    } catch (e: Throwable) {
        // The answer may have come at the very moment at which nobody waited for it any more.
        answer?.close()
        throw if (e is IOException && e !is DeviceError) noAnswer(phone, request, e) else e
    }
}

/** Why no answer came. Nearly always it is the line, but the phone itself may have kept the request back. */
private suspend fun noAnswer(phone: Phone, request: HttpRequest, cause: IOException? = null): DeviceError {
    if (!phone.network.keepsAppFrom(hostOf(request.url))) return noConnection(cause)
    return DeviceError(Code.LOCAL_NETWORK_CLOSED, ErrorFacts(status = 0), cause)
}

private fun hostOf(url: String): String = URI(url).host.orEmpty()

private fun noConnection(cause: Throwable? = null) = DeviceError(Code.NO_CONNECTION, ErrorFacts(status = 0), cause)

/** A server's answer whose body has not been read yet. */
internal class Answer(
    private val phone: Phone,
    private val http: HttpAnswer,
    /** The "j" of the request, which a page must repeat. */
    val j: String,
    private val witness: Witness? = null
) : AutoCloseable by http {
    val status: Int get() = http.status

    fun header(name: String): String? = http.header(name)

    /** Hands over the body as it arrives, until [take] returns false: it has had enough. */
    suspend fun pieces(take: suspend (ByteArray) -> Boolean) {
        val start = phone.elapsed()
        var size = 0L
        while (true) {
            val piece = next() ?: break
            size += piece.size
            if (!take(piece)) break
        }
        witness?.transfer(size, phone.elapsed() - start)
    }

    private suspend fun next(): ByteArray? {
        var piece: ByteArray? = null
        val inTime = try {
            withTimeoutOrNull(STALL_MS) {
                piece = http.read()
                true
            }
        } catch (e: IOException) {
            throw if (e is DeviceError) e else noConnection(e)
        }
        return if (inTime == true) piece else throw noConnection()
    }

    /** The whole body, if it is not larger than [limit]. */
    suspend fun bytes(limit: Int): ByteArray {
        val all = ByteArrayOutputStream()
        pieces { piece ->
            if (all.size() + piece.size > limit) throw DeviceError(Code.SERVER_ERROR, ErrorFacts(status = status))
            all.write(piece)
            true
        }
        return all.toByteArray()
    }

    suspend fun json(limit: Int): JsonObject = try {
        parseStrictObject(bytes(limit))
    } catch (e: BadJsonException) {
        throw DeviceError(Code.SERVER_ERROR, ErrorFacts(status = status), e)
    }
}

/** What an answer that is no success says. */
private suspend fun refusal(answer: Answer): DeviceError = answer.use {
    val code = try {
        answer.json(MOST_REFUSAL)["code"].asText()
    } catch (_: DeviceError) {
        null // Not one of the server's own answers.
    }
    val facts = ErrorFacts(waitMs = retryAfter(answer.header("Retry-After")), status = answer.status, reason = code)
    DeviceError(codeOf(answer.status, code), facts)
}

private fun codeOf(status: Int, code: String?): Code = when {
    // Too many requests, a slow connection, or a server at its limit: none of it is about this request.
    status in setOf(408, 429, 503) -> if (code == Code.TOO_MANY_ATTEMPTS.key) Code.TOO_MANY_ATTEMPTS else Code.BUSY

    code == null -> Code.SERVER_ERROR

    code in refusals -> refusals.getValue(code)

    status < 500 -> Code.REFUSED

    else -> Code.SERVER_ERROR
}

private fun retryAfter(value: String?): Long? =
    value?.toDoubleOrNull()?.takeIf { it.isFinite() && it >= 0 }?.let { (it * 1000).toLong() }

internal fun jsonBody(value: JsonElement): ByteArray = value.toString().utf8()
