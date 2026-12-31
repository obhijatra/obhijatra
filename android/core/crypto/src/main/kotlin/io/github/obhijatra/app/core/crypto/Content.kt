// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

// The document that is sealed as the content of a package (contracts/crypto-v1.md, section 3).

private const val FORMAT = "obhijatra-content/1"
private const val ANY_TYPE = "application/octet-stream"
private val mediaType = "[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,63}".let { Regex("$it/$it") }
private val hash = Regex("[0-9a-f]{64}")

/** One attachment. Hash and size are those of the plain file. */
data class ContentFile(
    val name: String,
    val type: String,
    val sha256: String,
    val size: Long,
    /** The hash of the sealed file, … */
    val blob: String? = null,
    /** … or the instance of an earlier revision that brought the same file. */
    val from: String? = null
)

/** What a content document says. No data class, because printing one would print the answers. */
class Content(val instance: String, val files: List<ContentFile>)

/**
 * Writes the document. Half of a surrogate pair, which some keyboards let people type, is not text; it is
 * replaced, or the server would refuse the record for good.
 */
fun writeContent(instance: String, files: List<ContentFile>, client: JsonObject): String = wholeText(
    buildJsonObject {
        put("format", FORMAT)
        put("instance", instance)
        put("files", JsonArray(files.map(::writeFile)))
        put("client", client)
    }.toString()
)

private fun writeFile(file: ContentFile) = buildJsonObject {
    put("name", file.name)
    put("type", file.type)
    put("size", file.size)
    put("sha256", file.sha256)
    file.blob?.let { put("blob", it) }
    file.from?.let { put("from", it) }
}

/** Reads the document as a server does. [sealed] holds the files of the manifest. Null if it breaks a rule. */
fun readContent(source: String, sealed: Iterable<Digest>): Content? {
    val document = try {
        parseStrictObject(source)
    } catch (_: BadJsonException) {
        return null
    }
    val instance = document["instance"].asText()
    if (document["format"].asText() != FORMAT || instance.isNullOrEmpty()) return null
    val sizes = sealed.associate { it.sha256 to it.size }
    val files = (document["files"] as? JsonArray ?: return null).map { readFile(it, sizes) ?: return null }
    if (files.distinctBy { it.name.lowercase() }.size < files.size) return null
    return Content(instance, files)
}

private fun readFile(value: JsonElement, sizes: Map<String, Long>): ContentFile? {
    val entry = value as? JsonObject ?: return null
    val name = entry["name"].asText()?.takeIf(::isFileName) ?: return null
    val type = entry["type"].asText()?.takeIf { it.isEmpty() || mediaType.matches(it) } ?: return null
    val sha256 = entry["sha256"].asText()?.takeIf(hash::matches) ?: return null
    val size = entry["size"].asWhole()?.takeIf { it >= 0 } ?: return null
    val file = ContentFile(name, type.ifEmpty { ANY_TYPE }, sha256, size)
    val from = entry["from"].asText()
    if (!from.isNullOrEmpty()) return if ("blob" in entry) null else file.copy(from = from)
    val blob = entry["blob"].asText() ?: return null
    // Sealing always adds to a file.
    return if (size < (sizes[blob] ?: 0)) file.copy(blob = blob) else null
}

/** Names become part of paths when an office downloads files. */
fun isFileName(name: String): Boolean = name.codePointCount(0, name.length) in 1..200 &&
    !name.startsWith('.') &&
    isWholeText(name) &&
    name.none { it == '/' || it == '\\' || it.isISOControl() }

/** What another app says about a file's type, without parameters such as "codecs"; "" if it makes no sense. */
fun plainType(type: String): String = type.substringBefore(';').trim().lowercase().takeIf(mediaType::matches).orEmpty()
