// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.security.MessageDigest

/**
 * The two public forms from JavaRosa's own smoke tests. They are DOWNLOADED AT TEST TIME and never
 * kept in this repository (owner's decision, 18 December 2026; CLAUDE.md rule 8). A copy is used
 * only if its size, git blob SHA-1 and SHA-256 all match the values below, which were read from
 * JavaRosa's repository at commit 297297fe3c23 (tag v7.0.1) on 18 December 2026.
 */
internal enum class SmokeForm(val fileName: String, val size: Int, val gitBlobSha1: String, val sha256: String) {
    WHO_VERBAL_AUTOPSY(
        "whova_form.xml",
        1_570_007,
        "cf4f54c9cfd0580a661b93233ebc0525198effc2",
        "51b8a9ff2e67eef70414f83ec72dc3344d928134dc641bba90fdea7d893ca41b"
    ),
    CHILD_VACCINATION(
        "child_vaccination_VOL_tool_v12.xml",
        65_330,
        "f24899221abd5ae3aa1f09717a36bc38fa8322e1",
        "8c00f8c7a70da1e6258b273e3a00533a12442f1f31d46a852393283c2b215a55"
    );

    val url: String
        get() = "https://raw.githubusercontent.com/getodk/javarosa/$COMMIT/src/test/resources/smoketests/$fileName"

    companion object {
        const val COMMIT = "297297fe3c23e60e7b879f57a41f0c485e420c95"
    }
}

internal object SmokeForms {
    /** The checked bytes of [form]: from this build's folder if already there, otherwise downloaded. */
    fun load(form: SmokeForm): ByteArray {
        val folder = File(System.getProperty("obhijatra.testForms.dir") ?: error("Run the tests through Gradle."))
        val saved = File(folder, form.fileName)
        if (saved.isFile) {
            val bytes = saved.readBytes()
            if (problem(form, bytes) == null) return bytes
            saved.delete()
        }
        val bytes = download(form)
        problem(form, bytes)?.let { throw AssertionError("Refused the downloaded ${form.fileName}: $it") }
        folder.mkdirs()
        saved.writeBytes(bytes)
        return bytes
    }

    /** Null if [bytes] are exactly the expected file; otherwise what is wrong. */
    fun problem(form: SmokeForm, bytes: ByteArray): String? = when {
        bytes.size != form.size -> "size ${bytes.size} bytes, expected ${form.size}"
        gitBlobSha1(bytes) != form.gitBlobSha1 -> "git blob SHA-1 ${gitBlobSha1(bytes)}, expected ${form.gitBlobSha1}"
        sha256(bytes) != form.sha256 -> "SHA-256 ${sha256(bytes)}, expected ${form.sha256}"
        else -> null
    }

    /** Git's fingerprint of a file: SHA-1 of "blob <size>", a zero byte, then the content. */
    fun gitBlobSha1(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-1")
        digest.update("blob ${bytes.size}\u0000".toByteArray(Charsets.US_ASCII))
        return hex(digest.digest(bytes))
    }

    fun sha256(bytes: ByteArray): String = hex(MessageDigest.getInstance("SHA-256").digest(bytes))

    private fun hex(bytes: ByteArray): String = bytes.joinToString("") { "%02x".format(it) }

    private fun download(form: SmokeForm): ByteArray {
        var last: Exception? = null
        repeat(3) { attempt ->
            try {
                val connection = URI.create(form.url).toURL().openConnection() as HttpURLConnection
                connection.connectTimeout = 20_000
                connection.readTimeout = 60_000
                connection.instanceFollowRedirects = false
                try {
                    check(connection.responseCode == 200) { "HTTP ${connection.responseCode}" }
                    // Read at most one byte more than expected, so an oversized reply cannot fill memory.
                    return connection.inputStream.use { it.readNBytes(form.size + 1) }
                } finally {
                    connection.disconnect()
                }
            } catch (e: Exception) {
                last = e
                Thread.sleep(2_000L * (attempt + 1))
            }
        }
        throw AssertionError("Could not download ${form.fileName} after 3 attempts", last)
    }
}
