// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import java.io.IOException
import java.util.Base64
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.Timeout

/**
 * Whom the app believes at an address inside an office, and whom not. Run on a computer and on real Android, which
 * check certificates with code of their own.
 *
 * All of it happens on the machine that runs it. Whoever is refused must not have heard a single request.
 */
abstract class OfficeCertificateCases {
    @get:Rule
    val limit: Timeout = Timeout.seconds(120)

    /** The error for a server whose key may not show who it is. The TLS of some systems breaks that off itself. */
    protected open val keyForSomethingElse = Code.CERTIFICATE_UNKNOWN

    private val open = mutableListOf<AutoCloseable>()
    private val http = OkHttpHttp()
    private val office = MadeUpOffice()

    /** The authorities that the site has named. */
    private val list = named(office.top)

    @After
    fun stop() = open.forEach(AutoCloseable::close)

    private fun named(vararg tops: MadeUp) = OfficeAuthorities("site", tops.map { it.listed })

    private fun server(chain: List<MadeUp>, port: Int = 0) = OfficeServer(chain, port).also { open += it }

    /** What comes of a request to [server]: the text of the answer, or the name of the error. */
    private fun ask(server: OfficeServer, trusted: OfficeAuthorities, by: OkHttpHttp = http): String = runBlocking {
        try {
            by.send(HttpRequest("GET", server.url + "/secret", office = trusted)).use { answer ->
                buildString { while (true) append((answer.read() ?: break).decodeToString()) }
            }
        } catch (e: IOException) {
            e.deviceCode.key
        }
    }

    private fun believes(chain: List<MadeUp>, trusted: OfficeAuthorities = list) =
        assertEquals("hello", ask(server(chain), trusted))

    private fun refuses(chain: List<MadeUp>, trusted: OfficeAuthorities = list, code: Code = Code.CERTIFICATE_UNKNOWN) {
        val server = server(chain)
        assertEquals(code.key, ask(server, trusted))
        assertEquals("a stranger heard something", emptyList<Any>(), server.heard)
    }

    /** The authority of the site has signed a certificate for the server that differs in this. */
    private fun ownWith(change: Wanted.() -> Wanted) = office.chainOf(office.limited.signs(office.server.change()))

    // ---- Who is believed ----

    @Test
    fun believesTheServerBelowAnAuthorityThatTheSiteHasNamed() {
        believes(office.chain)
        // Also when the server sends the authority itself along, or has nothing in between.
        believes(office.chain + office.top)
        val plain = MadeUp.root(Wanted("Plain", isAuthority = true))
        val direct = listOf(plain.signs(office.server))
        believes(direct, named(plain))
        believes(direct + plain, named(office.top, plain))
        // Also one with keys of the other usual kind.
        val rsa = MadeUp.root(Wanted("Old", isAuthority = true, keys = rsaKeys(2048)))
        believes(listOf(rsa.signs(office.server.copy(keys = rsaKeys(2048)))), named(rsa))
    }

    @Test
    fun believesNobodyWithoutTheList() {
        refuses(office.chain, OfficeAuthorities.NONE)
        refuses(office.chain, named())
    }

    // ---- Whose authority it is ----

    @Test
    fun refusesAnotherOfficeWithTheSameNamesAndTheSameAddress() {
        val twin = MadeUpOffice()
        refuses(twin.chain)
        // Nor does it help to send the real ones along.
        val own = twin.chain[0]
        refuses(twin.chain + office.chain)
        refuses(listOf(own, office.limited))
        refuses(listOf(own, office.limited, office.top))
        refuses(listOf(own, office.top))
    }

    @Test
    fun hearsNothingFromOneWhoShowsTheRealCertificateWithoutItsKey() {
        val shown = MadeUp(office.chain[0].certificate, ecKeys())
        // The handshake breaks, which says nothing about the certificate.
        val server = server(listOf(shown, office.limited))
        assertEquals(Code.UNEXPECTED.key, ask(server, list))
        assertEquals(emptyList<Any>(), server.heard)
    }

    @Test
    fun refusesACertificateBelowThatOfAServer() {
        // Whoever has got hold of the server's own key can speak for that server alone.
        refuses(listOf(office.chain[0].signs(office.server)) + office.chain)
        // Nor is an authority itself a server.
        val both = Wanted("Both", listOf("localhost"), isAuthority = true, usage = null)
        refuses(listOf(office.top.signs(both)))
        val itself = MadeUp.root(both)
        refuses(listOf(itself), named(itself))
        // And one that nobody has signed but itself is no server either.
        val alone = MadeUp.root(office.server)
        refuses(listOf(alone), named(alone))
    }

    // ---- What an authority may do ----

    @Test
    fun refusesAServerOutsideOfTheLimits() {
        val names = listOf("example.org", "local.example.org", "evil-local")
        for (outside in names + listOf("8.8.8.8", "172.32.0.1", "2001:db8::1")) {
            val hosts = listOf("localhost", outside)
            refuses(ownWith { copy(hosts = hosts) })
            // Android skips the limits of the authority at the top. This app does not.
            refuses(listOf(office.top.signs(office.server.copy(hosts = hosts))))
        }
        // Those of a computer with several network cards, as the real server names them.
        val inside = listOf("192.168.1.10", "10.0.2.2", "172.17.0.1", "127.0.0.1", "::1", "fd12:3456::10", "fe80::1")
        believes(ownWith { copy(hosts = listOf("localhost", "office.local", "survey.lan", "home.arpa") + inside) })
    }

    @Test
    fun refusesMoreAuthoritiesBelowEachOtherThanAreAllowed() {
        val next = Wanted("One more", isAuthority = true)
        val third = office.limited.signs(next)
        refuses(listOf(third.signs(office.server), third, office.limited))
        val single = MadeUp.root(Wanted("Alone", isAuthority = true, below = 0))
        val second = single.signs(next)
        refuses(listOf(second.signs(office.server), second), named(single))
        believes(listOf(single.signs(office.server)), named(single))
    }

    /** An authority may leave open how many stand below it. The app does not check a chain of any length for that. */
    @Test
    fun refusesAChainThatIsTooLong() {
        val top = MadeUp.root(Wanted("Open", isAuthority = true))
        val between = (1..4).runningFold(top) { above, n -> above.signs(Wanted("No. $n", isAuthority = true)) }.drop(1)

        fun chainOf(authorities: List<MadeUp>) =
            listOf(authorities.last().signs(office.server)) + authorities.reversed()
        believes(chainOf(between.take(3)), named(top))
        refuses(chainOf(between), named(top))
    }

    @Test
    fun refusesAnAuthorityInBetweenThatIsNone() {
        val signs = Wanted("In between", isAuthority = true)
        for (wrong in listOf(
            signs.copy(isAuthority = false, usage = SIGNS_CERTIFICATES, purpose = null),
            signs.copy(usage = SIGNS_DATA),
            signs.copy(purpose = CLIENT_ONLY)
        )) {
            val between = office.top.signs(wrong)
            refuses(listOf(between.signs(office.server), between))
        }
    }

    @Test
    fun refusesACertificateMadeForSomethingElse() {
        refuses(ownWith { copy(purpose = CLIENT_ONLY) })
        refuses(ownWith { copy(usage = SIGNS_CERTIFICATES) }, code = keyForSomethingElse)
        believes(ownWith { copy(purpose = null, usage = null) })
    }

    @Test
    fun refusesWeakKeysAndSignatures() {
        refuses(ownWith { copy(hash = "SHA1") })
        val short = MadeUp.root(Wanted("Short", isAuthority = true, keys = rsaKeys(1024)))
        refuses(listOf(short.signs(office.server)), named(short))
    }

    // ---- Names and dates: the authority is no question then, so none is asked ----

    @Test
    fun refusesAServerWithAnotherName() {
        for (hosts in listOf(listOf("127.0.0.1"), listOf("other.localhost"), emptyList())) {
            refuses(ownWith { copy(hosts = hosts) }, code = Code.CERTIFICATE_REFUSED)
        }
    }

    @Test
    fun saysWhenItIsOnlyTheDate() {
        for ((from, to) in listOf(day(-30) to day(-1), day(1) to day(30))) {
            for (trusted in listOf(list, OfficeAuthorities.NONE)) {
                refuses(ownWith { copy(from = from, to = to) }, trusted, Code.CERTIFICATE_REFUSED)
                val between = office.top.signs(Wanted("In between", isAuthority = true, from = from, to = to))
                refuses(listOf(between.signs(office.server), between), trusted, Code.CERTIFICATE_REFUSED)
            }
        }
    }

    /** Android does not look at the dates of an authority at the top. A new list may help, so it is asked for. */
    @Test
    fun believesNoAuthorityThatIsOver() {
        for ((from, to) in listOf(day(-30) to day(-1), day(1) to day(30))) {
            val top = MadeUp.root(Wanted("Over", isAuthority = true, from = from, to = to))
            refuses(listOf(top.signs(office.server)), named(top))
        }
    }

    // ---- What stands in the list ----

    @Test
    fun passesOverWhatIsNoAuthority() {
        val pem =
            "-----BEGIN CERTIFICATE-----\n${Base64.getMimeEncoder().encodeToString(office.top.certificate.encoded)}" +
                "\n-----END CERTIFICATE-----\n"
        val whole = Base64.getUrlDecoder().decode(office.top.listed)

        fun packed(bytes: ByteArray) = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)
        val wrong = listOf(
            "",
            "nonsense",
            "!",
            packed(ByteArray(1000)),
            packed(pem.encodeToByteArray()),
            packed(whole + 0),
            packed(whole.copyOf(whole.size - 1)),
            packed(whole + ByteArray(100_000)),
            // Not signed by itself: the one that was meant stands above it.
            office.limited.listed,
            // Real certificates, but no authorities.
            office.chain[0].listed,
            MadeUp.root(office.server).listed
        )
        for (one in wrong) refuses(office.chain, OfficeAuthorities("site", listOf(one)))
        believes(office.chain, OfficeAuthorities("site", listOf("nonsense", office.server.name, "", office.top.listed)))
        // Four count.
        refuses(office.chain, OfficeAuthorities("site", listOf("", "", "", "", office.top.listed)))
        refuses(office.chain, OfficeAuthorities("site", wrong))
    }

    @Test
    fun passesOverAnAuthorityThatIsTooLarge() {
        fun withLimits(count: Int): MadeUp {
            val limits = listOf("localhost") + (1..count).map { "no-$it.example" }
            return MadeUp.root(Wanted("Many limits", isAuthority = true, limits = limits))
        }
        val (fits, large) = listOf(300, 500).map(::withLimits)
        assertTrue(fits.certificate.encoded.size < 8 * 1024 && large.certificate.encoded.size > 8 * 1024)
        believes(listOf(fits.signs(office.server)), named(fits))
        refuses(listOf(large.signs(office.server)), named(large))
    }

    // ---- Connections ----

    @Test
    fun usesNoConnectionOfOneSiteForAnother() {
        val server = server(office.chain)
        repeat(2) { assertEquals("hello", ask(server, list)) }
        // The same address, a moment later, for a site that has not named this authority, or any.
        assertEquals(
            "certificate_unknown",
            ask(server, OfficeAuthorities("other", named(MadeUpOffice().top).certificates))
        )
        assertEquals("certificate_unknown", ask(server, OfficeAuthorities("other", emptyList())))
        assertEquals("certificate_unknown", ask(server, OfficeAuthorities.NONE))
        // Two sites that name the same one still do not share a connection.
        assertEquals("hello", ask(server, OfficeAuthorities("other", list.certificates)))
        val connections = server.heard.map { it.first }
        assertEquals(3, connections.size)
        assertEquals(2, connections.count { it == connections[0] })
    }

    @Test
    fun usesNoConnectionFromBeforeTheListWasChanged() {
        val server = server(office.chain)
        assertEquals("hello", ask(server, list))
        assertEquals("certificate_unknown", ask(server, named(MadeUpOffice().top)))
        assertEquals("certificate_unknown", ask(server, named()))
        assertEquals(1, server.heard.size)
        // With one more in the list it is the same server, over a new connection.
        assertEquals("hello", ask(server, named(office.top, MadeUpOffice().top)))
        assertEquals(2, server.heard.map { it.first }.toSet().size)
    }

    @Test
    fun noticesAnotherServerAtTheSameAddress() {
        val first = server(office.chain)
        assertEquals("hello", ask(first, list))
        first.close()
        val twin = server(MadeUpOffice().chain, first.port)
        // The app may only notice at the next request that the connection to the first one is broken.
        val said = generateSequence { ask(twin, list) }.first { it != Code.UNEXPECTED.key }
        assertEquals("certificate_unknown", said)
        assertEquals(emptyList<Any>(), twin.heard)
    }
}
