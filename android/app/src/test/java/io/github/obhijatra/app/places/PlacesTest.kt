// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.places

import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.isActive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class PlacesTest {
    private val app = Job()
    private val places = placesOf()
    private val now get() = places.now.value
    private val at get() = now.entry?.place

    private class Holder(val scope: CoroutineScope)

    private fun placesOf(saved: String? = null) = Places(Dispatchers.Unconfined + app, saved)

    private fun work(at: WorkPlace): Place = Place.Working(at)

    private fun join(at: EnrolDestination): Place = Place.Joining(at)

    private fun entryAt(place: Place): Entry = now.entry!!.also { assertEquals(place, it.place) }

    @Test
    fun nothingIsShownBeforeItHasBegun() {
        assertNull(now.entry)
        assertFalse(now.mayGoBack)
        assertNull(places.toText())
        assertFalse(places.back())
    }

    @Test
    fun aPhoneThatNobodyUsesHasNothingBehindItsFirstScreen() {
        places.begin(join(EnrolDestination.ChooseLanguage))
        assertFalse(now.mayGoBack)
        places.join(EnrolDestination.Join)
        assertEquals(join(EnrolDestination.Join), at)
        assertFalse("the language is not behind it: joining is one place", now.mayGoBack)
        assertFalse(places.leave(now.entry!!))
        assertNull("there is nobody to come back to", places.toText())
    }

    @Test
    fun beginsAtTheFormsBehindTheLock() {
        places.begin(Place.Forms)
        assertEquals(Place.Lock, at)
        assertFalse(now.mayGoBack)
        places.works("a")
        assertEquals(Place.Forms, at)
        assertFalse(now.mayGoBack)
    }

    @Test
    fun goesThereAndBack() {
        places.works("a")
        places.go(work(WorkPlace.Record("r1")))
        places.go(work(WorkPlace.Answers("r1")))
        assertTrue(now.mayGoBack && now.isForward)
        assertTrue(places.back())
        assertEquals(work(WorkPlace.Record("r1")), at)
        assertFalse(now.isForward)
        assertTrue(places.back())
        assertEquals(Place.Forms, at)
        assertFalse(places.back())
    }

    @Test
    fun aSecondPressChangesNothing() {
        places.works("a")
        places.go(work(WorkPlace.Messages))
        val messages = now.entry
        places.go(work(WorkPlace.Messages))
        assertSame(messages, now.entry)
        places.leave(messages!!)
        assertFalse("somebody presses back twice on a screen that is still fading", places.leave(messages))
        assertEquals(Place.Forms, at)
    }

    @Test
    fun aPlaceThatIsOpenAlreadyIsGoneBackTo() {
        places.works("a")
        places.go(work(WorkPlace.Lists))
        val lists = now.entry
        places.go(work(WorkPlace.SharedList("l")))
        val list = now.entry!!
        places.go(work(WorkPlace.Lists))
        assertSame(lists, now.entry)
        assertFalse(now.isForward)
        assertFalse(list.stay.scope.isActive)
    }

    @Test
    fun theFourPlacesAtTheFootStayAsTheyAre() {
        places.works("a")
        val forms = entryAt(Place.Forms)
        places.go(work(Main.OUTBOX))
        val outbox = entryAt(work(Main.OUTBOX))
        assertTrue("back leads to the forms", now.mayGoBack)
        places.go(work(Main.FORMS))
        assertSame(forms, now.entry)
        places.go(work(Main.OUTBOX))
        assertSame(outbox, now.entry)
        assertTrue(forms.stay.scope.isActive && outbox.stay.scope.isActive)
        assertTrue(places.back())
        assertSame(forms, now.entry)
        assertFalse(now.mayGoBack)
    }

    @Test
    fun fromFurtherInAPlaceAtTheFootEndsWhatIsAboveIt() {
        places.works("a")
        places.go(work(Main.MORE))
        places.go(work(WorkPlace.Settings))
        val settings = now.entry!!
        places.go(work(Main.DRAFTS))
        assertEquals(work(Main.DRAFTS), at)
        assertFalse(settings.stay.scope.isActive)
        assertFalse(settings.key in now.keys)
        places.back()
        assertEquals(Place.Forms, at)
    }

    @Test
    fun whatFillsAScreenLivesAsLongAsThePlace() {
        places.works("a")
        places.go(work(WorkPlace.Record("r1")))
        val record = now.entry!!
        val holder = record.keep { Holder(it) }
        assertSame("made once", holder, record.keep { Holder(it) })
        places.go(work(WorkPlace.Keys("f")))
        assertTrue("it is still behind the next", holder.scope.isActive)
        places.back()
        assertSame(holder, now.entry!!.keep { Holder(it) })
        places.back()
        assertFalse(holder.scope.isActive)
    }

    @Test
    fun everythingEndsWithTheActivity() {
        places.works("a")
        places.go(work(WorkPlace.Messages))
        app.cancel()
        assertFalse(now.entry!!.stay.scope.isActive)
        assertFalse(places.working!!.scope.isActive)
    }

    @Test
    fun oneThingThatFailsDoesNotEndTheOthers() {
        places.works("a")
        val scope = now.entry!!.stay.scope
        scope.coroutineContext[Job]!!.let { Job(it).completeExceptionally(IllegalStateException()) }
        assertTrue(scope.isActive)
    }

    @Test
    fun theLockHidesEverythingAndTheSamePersonIsWhereTheyWere() {
        places.works("a")
        places.go(work(Main.OUTBOX))
        places.go(work(WorkPlace.Record("r1")))
        val before = now.entry!!
        val shared = places.working!!
        val holder = before.keep { Holder(it) }

        places.works(null)
        assertEquals(Place.Lock, at)
        assertFalse("back must not lead behind the lock", now.mayGoBack)
        assertFalse(places.back())
        assertFalse("its keys are gone", holder.scope.isActive || shared.scope.isActive)
        assertNull(places.working)

        places.works("a")
        val after = entryAt(work(WorkPlace.Record("r1")))
        assertEquals("how far it was moved is kept under this", before.key, after.key)
        assertNotSame("but what was read is read again", holder, after.keep { Holder(it) })
        assertTrue(after.stay.scope.isActive)
        places.back()
        assertEquals(work(Main.OUTBOX), at)
    }

    @Test
    fun somebodyElseBeginsAtTheForms() {
        places.works("a")
        val forms = now.entry!!.key
        places.go(work(WorkPlace.Record("r1")))
        val record = now.entry!!
        places.works(null)
        places.works("b")
        assertEquals(Place.Forms, at)
        assertNotEquals("a list must not be moved to where the other person was", forms, now.entry!!.key)
        assertFalse(now.mayGoBack)
        assertFalse(forms in now.keys || record.key in now.keys)
        assertFalse(record.stay.scope.isActive)
    }

    @Test
    fun somebodyJoinsWhileTheAppIsLocked() {
        places.works("a")
        places.go(work(WorkPlace.Messages))
        places.works(null)
        places.join(EnrolDestination.Join)
        assertEquals(join(EnrolDestination.Join), at)
        places.join(EnrolDestination.Scan)
        assertTrue(now.mayGoBack)
        places.back()
        assertEquals(Place.Lock, at)

        places.join(EnrolDestination.ChoosePin)
        val pin = now.entry!!
        places.works("b")
        assertEquals("the app says where to go after that", join(EnrolDestination.ChoosePin), at)
        assertSame(pin, now.entry)
        places.join(EnrolDestination.FirstForms)
        assertEquals(join(EnrolDestination.FirstForms), at)
        places.back()
        assertEquals(Place.Forms, at)
        assertFalse(now.mayGoBack)
    }

    @Test
    fun theFirstLockAfterTheStartCanBeComeBackToFromJoining() {
        places.begin(Place.Forms)
        places.join(EnrolDestination.Join)
        assertTrue(now.mayGoBack)
        assertTrue(places.back())
        assertEquals(Place.Lock, at)
    }

    @Test
    fun joiningWhileWorkingLeavesTheWorkBehindIt() {
        places.works("a")
        places.go(work(WorkPlace.Draft("d")))
        val draft = now.entry
        places.join(EnrolDestination.CheckServer)
        places.works(null)
        assertEquals("joining needs no PIN", join(EnrolDestination.CheckServer), at)
        places.back()
        assertEquals(Place.Lock, at)
        places.works("a")
        assertEquals(work(WorkPlace.Draft("d")), at)
        assertEquals(draft?.key, now.entry?.key)
    }

    @Test
    fun aScreenOfSomebodyWhoWorksIsHiddenAsWell() {
        places.works("a")
        places.join(EnrolDestination.Earlier)
        places.works(null)
        assertEquals(Place.Lock, at)
        places.works("a")
        assertEquals(join(EnrolDestination.Earlier), at)
    }

    @Test
    fun theOfficeEmptiesThePhone() {
        places.works("a")
        places.go(work(WorkPlace.Draft("d")))
        places.works(null)
        places.begin(join(EnrolDestination.Join))
        assertEquals(join(EnrolDestination.Join), at)
        assertFalse(now.mayGoBack)
        assertNull("nothing of that person may be come back to", places.toText())
        assertEquals(setOf(now.entry!!.key), now.keys)
    }

    @Test
    fun theNextRecordOfTheSameFormIsANewOne() {
        places.works("a")
        places.go(work(WorkPlace.NewRecord("f")))
        val first = now.entry!!
        places.instead(first, work(WorkPlace.NewRecord("f")))
        val second = entryAt(work(WorkPlace.NewRecord("f")))
        assertNotEquals(first.key, second.key)
        assertFalse(first.stay.scope.isActive)
        places.instead(first, work(WorkPlace.Messages))
        assertSame("whoever has left already leads nobody anywhere", second, now.entry)
        places.back()
        assertEquals(Place.Forms, at)
    }

    @Test
    fun oneOfTheFourInPlaceOfAnotherLeavesEverythingAboveThem() {
        places.works("a")
        places.go(work(Main.MORE))
        places.go(work(WorkPlace.Lists))
        places.go(work(WorkPlace.Keys("f")))
        places.instead(now.entry!!, Place.Forms)
        assertEquals(Place.Forms, at)
        assertFalse(now.mayGoBack)
    }

    @Test
    fun saysWhosePlacesTheseAreAlsoBehindTheLock() {
        assertNull(places.person)
        places.works("a")
        places.works(null)
        assertEquals("a", places.person)
        places.join(EnrolDestination.ChoosePin)
        places.works("b")
        assertEquals("b", places.person)
        places.works(null)
        places.begin(join(EnrolDestination.Join))
        assertNull(places.person)
    }

    @Test
    fun aVisitIsNeverMistakenForAnEarlierOne() {
        fun visit() = placesOf().run {
            works("a")
            go(work(WorkPlace.NewRecord("f")))
            now.value.entry!!.key
        }
        // The app was closed for good in between, and has forgotten where the person was.
        assertNotEquals(visit(), visit())
    }

    @Test
    fun workingOnChangesNothing() {
        places.works("a")
        places.go(work(WorkPlace.Messages))
        val before = now
        places.works("a")
        assertSame(before, now)
        places.works(null)
        val locked = now
        places.works(null)
        assertSame(locked, now)
    }

    @Test
    fun afterTheAppWasEndedThePersonIsWhereTheyWere() {
        places.works("a")
        places.go(work(Main.DRAFTS))
        places.go(work(WorkPlace.Draft("d/1 \n%")))
        places.go(work(WorkPlace.Entry("list", "row 7")))
        places.join(EnrolDestination.Scan)
        val text = places.toText()!!
        val keys = now.keys

        val again = placesOf(text)
        assertEquals("nobody has entered a PIN", Place.Lock, again.now.value.entry?.place)
        assertFalse(again.now.value.mayGoBack)
        assertEquals("while it is locked nothing may be lost either", text, again.toText())
        again.works("a")
        assertEquals(work(WorkPlace.Entry("list", "row 7")), again.now.value.entry?.place)
        assertTrue(again.now.value.entry!!.key in keys)
        again.back()
        assertEquals(work(WorkPlace.Draft("d/1 \n%")), again.now.value.entry?.place)
        again.go(work(WorkPlace.Messages))
        assertFalse("a new key is new", again.now.value.entry!!.key in keys)
        repeat(2) { again.back() }
        assertEquals(work(Main.DRAFTS), again.now.value.entry?.place)
        again.works(null)
        again.works("b")
        assertEquals(Place.Forms, again.now.value.entry?.place)
    }

    @Test
    fun whatCannotBeReadIsNoPlaceToBe() {
        places.works("a")
        places.go(work(WorkPlace.Settings))
        val key = now.entry!!.key
        assertEquals("a\nmain/FORMS\n$key settings", places.toText())
        assertEquals(Place.Lock, placesOf("a\nmain/FORMS\n1 settings").now.value.entry?.place)
        val broken = listOf(
            "",
            "a",
            "a\n",
            "a\nsettings",
            "a\nmain/GARDEN",
            "a\nmain/FORMS\n1 garden",
            "a\nmain/FORMS\n1 entry/list",
            "a\nmain/FORMS\n1 draft/%",
            "a\nmain/FORMS\n1"
        )
        for (text in broken) assertNull("\"$text\"", placesOf(text).now.value.entry)
    }

    @Test
    fun everyPlaceThatMayBeComeBackToHasALineOfItsOwn() {
        val all = Main.entries + listOf(
            WorkPlace.Record("1"), WorkPlace.Keys("1"), WorkPlace.Messages, WorkPlace.Message("1"), WorkPlace.Lists,
            WorkPlace.SharedList("1"), WorkPlace.Entry("1", ""), WorkPlace.Settings, WorkPlace.ChangePin,
            WorkPlace.About, WorkPlace.Licences, WorkPlace.Leave, WorkPlace.NewRecord("1"), WorkPlace.Draft("1"),
            WorkPlace.Correction("1"), WorkPlace.Answers("1")
        )
        val lines = all.map { place -> work(place).toLine()!!.also { assertEquals(work(place), placeOf(it)) } }
        assertEquals(all.size, lines.toSet().size)
        assertNull("what joining was about is gone by then", join(EnrolDestination.FirstForms).toLine())
    }

    @Test
    fun placesOutsideTheAppAreNone() {
        assertNull(WorkPlace.PhoneClock.inTheApp())
        assertNull(WorkPlace.PhoneStorage.inTheApp())
        assertNull(WorkPlace.NewVersion.inTheApp())
        assertEquals(join(EnrolDestination.Join), WorkPlace.Join.inTheApp())
        assertEquals(join(EnrolDestination.Earlier), WorkPlace.Earlier.inTheApp())
        assertEquals(work(WorkPlace.Settings), WorkPlace.Settings.inTheApp())
    }
}
