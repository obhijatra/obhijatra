// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import org.junit.Assert.assertEquals
import org.junit.Test

/** For which addresses a server may name its own authority. Outside of them the system's check alone counts. */
class InsideOfficeTest {
    private fun inside(vararg hosts: String) = hosts.forEach { assertEquals(it, true, isInsideOffice(it)) }

    private fun outside(vararg hosts: String) = hosts.forEach { assertEquals(it, false, isInsideOffice(it)) }

    @Test
    fun `the first and the last address of every range of IPv4 count, and their neighbours do not`() {
        inside("10.0.0.0", "10.255.255.255", "172.16.0.0", "172.31.255.255", "192.168.0.0", "192.168.255.255")
        inside("169.254.0.0", "169.254.255.255", "100.64.0.0", "100.127.255.255", "127.0.0.0", "127.255.255.255")
        outside("9.255.255.255", "11.0.0.0", "172.15.255.255", "172.32.0.0", "192.167.255.255", "192.169.0.0")
        outside("169.253.255.255", "169.255.0.0", "100.63.255.255", "100.128.0.0", "126.255.255.255", "128.0.0.0")
        outside("0.0.0.0", "8.8.8.8", "255.255.255.255")
    }

    @Test
    fun `so do those of IPv6, however they are written`() {
        inside("fc00::", "fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "fe80::", "febf::1", "::1")
        inside("[fd12:3456::10]", "FD12:3456::10", "fd12:3456:0:0:0:0:0:10", "0:0:0:0:0:0:0:1", "0000::0001")
        inside("fe80::1%wlan0", "fe80::1%25wlan0", "[FE80::1%eth0]", "fd00::192.168.1.10")
        outside("fbff:ffff::", "fe00::", "fe7f:ffff::", "fec0::", "2001:db8::1", "[2001:db8::1]")
        outside("::", "::2", "::1:0", "1::1", "[2001:db8::1%fe80::1]")
    }

    @Test
    fun `an address of IPv4 in the clothes of IPv6 is what it is without them`() {
        inside("::ffff:192.168.1.1", "[::FFFF:192.168.1.1]", "::ffff:c0a8:101", "0:0:0:0:0:ffff:10.0.0.1")
        inside("::ffff:7f00:1")
        outside("::ffff:8.8.8.8", "::ffff:808:808", "::ffff:172.32.0.1")
        // Other clothes lead through somebody's translator, or are out of use.
        outside("::192.168.1.1", "::ffff:0:192.168.1.1", "64:ff9b::192.168.1.1", "2002:c0a8:101::")
    }

    @Test
    fun `names of offices count, and names that only look like them do not`() {
        inside("local", "internal.", "server.local", "SERVER.Local", "server.local.", "lan", "a.b.lan")
        inside("survey.internal")
        inside("localhost", "app.localhost", "home.arpa", "server.home.arpa", "server.home.arpa.", "my_pc.lan")
        outside("lan.example.org", "local.example.org", "localhost.example.org", "evil-local", "evillocal", "xlan")
        outside("arpa", "home", "in-addr.arpa", "nothome.arpa", "home.arpa.example.org", "example.org")
        outside("server.localdomain", "server.local.org", "server.internal.example")
    }

    @Test
    fun `what some programs read as an address and others do not is outside`() {
        outside("192.168.1", "192.168.257", "0xc0.0xa8.1.1", "3232235777", "0300.0250.1.1", "010.0.0.1", "10.0.0.01")
        outside("192.168.1.256", "10.0.0.1.", "10.0.0.1.example.org", "10.0.0", "10", "192.168.1.1:443", "127.1")
        outside("", ".", "..", "[", "]", "[]", ":", ":::", "[192.168.1.1]", "[local]", "local..", ".local", "a..local")
        outside("fd00", "fd00:", "fd00:::1", "fd00::1::1", "fd00:1:2:3:4:5:6", "fd00:1:2:3:4:5:6:7:8", "fd00::12345")
        outside("1:2:3:4:5:6:7::8", "::ffff:192.168.1", "::ffff:192.168.1.1:1", "192.168.1.1::", "fd00::g", "%fe80::1")
        // Letters of other scripts that look the same, and spaces.
        outside("server.l\u043ecal", "server.loca\u217c", " local", "local ", "a b.local")
        outside("\uff11\uff10.0.0.1", "server\u3002local")
    }
}
