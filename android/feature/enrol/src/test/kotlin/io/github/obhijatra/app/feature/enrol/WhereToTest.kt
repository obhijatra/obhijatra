// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.sync.device.Enrolment
import io.github.obhijatra.app.sync.device.Now
import io.github.obhijatra.app.sync.device.Person
import org.junit.Assert.assertEquals
import org.junit.Test

/** Where the app begins, and where somebody comes without having pressed anything. */
class WhereToTest {
    private val nobody = Now(started = true)
    private val asim = Person("1", "Asim Pahar", "Seven Wells Survey", false, false, 0, null, false, "", "")
    private val locked = Now(started = true, people = listOf(asim), person = asim)
    private val unfinished = Enrolment("e", "Bela Nodi", "Seven Wells Survey")
    private val opening = Here(opening = true)

    private fun leads(
        way: Way,
        now: Now,
        here: Here = opening,
        languageChosen: Boolean = true,
        offered: Boolean = false
    ) = assertEquals(way, whereTo(now, here, languageChosen, offered))

    private fun leads(
        to: EnrolDestination,
        now: Now,
        here: Here = opening,
        languageChosen: Boolean = true,
        offered: Boolean = false
    ) = leads(Way.Show(to), now, here, languageChosen, offered)

    @Test
    fun `nothing is decided before the phone was looked at`() =
        leads(Way.Stay, Now(), languageChosen = false, offered = true)

    @Test
    fun `a new phone asks for a language first, and then how to join`() {
        leads(EnrolDestination.ChooseLanguage, nobody, languageChosen = false)
        leads(EnrolDestination.ChooseLanguage, nobody, languageChosen = false, offered = true)
        leads(Way.Stay, nobody, Here(EnrolDestination.ChooseLanguage), languageChosen = false, offered = true)
        leads(EnrolDestination.Join, nobody)
    }

    @Test
    fun `a code that was used wants its PIN first, whoever else is here and whatever was opened`() {
        for (now in listOf(nobody, locked)) {
            leads(EnrolDestination.ChoosePin, now.copy(unfinished = unfinished), languageChosen = false)
            leads(EnrolDestination.ChoosePin, now.copy(unfinished = unfinished), offered = true)
        }
        // Only at the start: whoever is asked for a PIN later on is not sent away from it.
        val lock = Here(EnrolDestination.Unlock, "1")
        leads(Way.Stay, locked.copy(unfinished = unfinished), lock)
    }

    @Test
    fun `somebody who uses this phone is asked for the PIN`() {
        leads(EnrolDestination.Unlock, locked)
        leads(EnrolDestination.Unlock, locked, languageChosen = false)
        leads(EnrolDestination.Unlock, locked, Here(person = "1"))
        leads(EnrolDestination.Unlock, locked, Here(EnrolDestination.Earlier, "1"))
        leads(Way.Stay, locked, Here(EnrolDestination.Unlock, "1"))
    }

    @Test
    fun `when the last person is gone there is nothing left but joining`() {
        for (screen in listOf(null, EnrolDestination.Unlock, EnrolDestination.FirstForms)) {
            leads(EnrolDestination.Join, nobody, Here(screen, "1"))
        }
        // The office has emptied the phone: nobody asks again for a language that was good enough until now.
        leads(EnrolDestination.Join, nobody.copy(emptied = true), Here(person = "1"), languageChosen = false)
        leads(EnrolDestination.ChooseLanguage, nobody, Here(person = "1"), languageChosen = false)
    }

    @Test
    fun `nobody is taken away from joining`() {
        val screens = listOf(
            EnrolDestination.Join,
            EnrolDestination.Scan,
            EnrolDestination.TypeCode,
            EnrolDestination.CheckServer,
            EnrolDestination.ChoosePin
        )
        for (screen in screens) for (now in listOf(nobody, locked)) leads(Way.Stay, now, Here(screen, "1"))
    }

    @Test
    fun `a link from outside comes to the front, but not between a used code and its PIN`() {
        for (screen in listOf(null, EnrolDestination.Join, EnrolDestination.TypeCode, EnrolDestination.Unlock)) {
            leads(EnrolDestination.CheckServer, locked, Here(screen, "1"), offered = true)
            leads(EnrolDestination.CheckServer, nobody, Here(screen), offered = true)
        }
        leads(EnrolDestination.CheckServer, nobody, offered = true)
        leads(EnrolDestination.CheckServer, locked, offered = true)
        leads(Way.Stay, nobody, Here(EnrolDestination.ChoosePin), offered = true)
    }

    @Test
    fun `whoever is working goes on where they were, and somebody else begins anew`() = onANewPhone {
        val engine = below.join()
        val me = engine.vault.person
        leads(Way.Stay, now, Here(person = me))
        leads(Way.GoOn, now, Here(EnrolDestination.Unlock, me))
        leads(Way.GoOn, now, Here(person = me, opening = true))
        leads(Way.Begin, now, Here(EnrolDestination.Unlock, "somebody else"))
        leads(Way.Begin, now, Here(person = null))
        leads(EnrolDestination.CheckServer, now, Here(person = me), offered = true)
        // The screen that ends joining leads on itself.
        leads(Way.Stay, now, Here(EnrolDestination.ChoosePin, "somebody else"))
    }
}
