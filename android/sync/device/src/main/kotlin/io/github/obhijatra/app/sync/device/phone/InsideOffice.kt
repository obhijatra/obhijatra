// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

private val officeNames = setOf("local", "lan", "internal", "localhost")
private val name = Regex("[a-z0-9_-]+(\\.[a-z0-9_-]+)*")
private val quad = Regex("(0|[1-9][0-9]{0,2})(\\.(0|[1-9][0-9]{0,2})){3}")
private val group = Regex("[0-9a-f]{1,4}")

/**
 * True for the address of a server inside an office, the only kind for which a server may name its own authority
 * (contracts/osp-v1.md, "A server with a certificate of its own"). [host] is what stands in an address, with or
 * without the brackets of an IPv6 address.
 *
 * What is written there decides, and never where a name leads. A certificate is for what is written, so:
 * - a public name that leads into the office (whoever owns the name decides that) gets nothing but the system's check;
 * - a name of the office that leads outside is still checked, against the authorities of the pinned site.
 *
 * Whatever is spelled in a way that some programs read as an address and others do not counts as outside. There
 * nothing changes: the system's check alone decides.
 */
fun isInsideOffice(host: String): Boolean {
    val isBracketed = host.startsWith("[") && host.endsWith("]")
    val bare = (if (isBracketed) host.substring(1, host.length - 1) else host).lowercase()
    return when {
        isBracketed || ':' in bare -> groupsOf(bare)?.let(::isOffice) == true

        quad.matches(bare) -> bytesOf(bare)?.let { (a, b) -> isOffice(a, b) } == true

        else -> {
            val labels = bare.removeSuffix(".").takeIf(name::matches)?.split('.').orEmpty()
            labels.lastOrNull() in officeNames || labels.takeLast(2) == listOf("home", "arpa")
        }
    }
}

/** The first two bytes of an IPv4 address decide. */
private fun isOffice(first: Int, second: Int): Boolean = when (first) {
    10, 127 -> true
    100 -> second in 64..127
    169 -> second == 254
    172 -> second in 16..31
    192 -> second == 168
    else -> false
}

private fun isOffice(groups: List<Int>): Boolean {
    val first = groups.first()
    val upTo = groups.indexOfFirst { it != 0 }
    return when {
        // fc00::/7 and fe80::/10
        first and 0xfe00 == 0xfc00 || first and 0xffc0 == 0xfe80 -> true

        // An address of IPv4 in the clothes of IPv6: ::ffff:192.168.1.10
        upTo == 5 && groups[5] == 0xffff -> isOffice(groups[6] shr 8, groups[6] and 0xff)

        else -> upTo == 7 && groups[7] == 1
    }
}

private fun bytesOf(address: String): List<Int>? =
    address.takeIf(quad::matches)?.split('.')?.map(String::toInt)?.takeIf { all -> all.all { it <= 255 } }

/** The eight groups of an IPv6 address, or null if it is none. The network card behind a "%" says nothing here. */
private fun groupsOf(address: String): List<Int>? {
    val halves = address.substringBefore('%').split("::")
    if (halves.size > 2) return null
    val (head, tail) = halves.map { if (it.isEmpty()) emptyList() else it.split(':') }.let { it[0] to it.getOrNull(1) }
    val front = numbersOf(head, isEnd = tail == null) ?: return null
    if (tail == null) return front.takeIf { it.size == 8 }
    val back = numbersOf(tail, isEnd = true) ?: return null
    // The two colons stand for one group of zeros at least.
    val missing = 8 - front.size - back.size
    return if (missing < 1) null else front + List(missing) { 0 } + back
}

/** Only the last group may be written as an IPv4 address. */
private fun numbersOf(groups: List<String>, isEnd: Boolean): List<Int>? = groups.flatMapIndexed { i, text ->
    val bytes = if (isEnd && i == groups.lastIndex) bytesOf(text) else null
    when {
        bytes != null -> bytes.chunked(2) { (high, low) -> (high shl 8) or low }
        group.matches(text) -> listOf(text.toInt(16))
        else -> return null
    }
}
