// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.sync.always
import io.github.obhijatra.app.sync.device.sync.answer
import io.github.obhijatra.app.sync.device.sync.at
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Answers that the form itself no longer has a place for go through the store and come back. */
internal class KeptAnswersTest : FillTest() {
    private val gone = "no longer in the list"

    /** The form then shows all the entries that there are to fill in. */
    private fun Hand.countThem(many: String) {
        answer("How many wells are there?", many)
        pass("to fill in.")
    }

    private fun Hand.goBackToTheNumber() {
        goBackFrom("Name of the well")
        goBackFrom("to fill in.")
    }

    @Test
    fun `entries that a smaller number took out come back after the app has ended, with their photos`() {
        join(publish(xform = Forms.wells()))
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            countThem("2")
            for ((i, name) in listOf("North well", "South well").withIndex()) {
                photo = Photo(i)
                answer("Name of the well", name)
                takePhoto()
                pass("A photo of the well")
            }
            sees(R.string.fill_end)
            goBackFrom(word(R.string.fill_end))
            goBackFrom("A photo of the well")
            goBackFrom("Name of the well")
            goBackFrom("A photo of the well")
            goBackToTheNumber()
            countThem("1")
            sees("North well")
            until("Saving") { drafts().single().answers.xml.let { "<many>1</many>" in it && "South well" in it } }
        }
        assertEquals(2, filesOf(drafts().single()).size)
        repeat(2) { startAgain() }
        assertEquals(2, filesOf(drafts().single()).size)
        place.again().arrive().onScreen {
            goBackToTheNumber()
            countThem("2")
            sees("North well")
            pass("Name of the well")
            pass("A photo of the well")
            sees("South well")
            pass("Name of the well")
            sees(R.string.fill_photo_remove)
            pass("A photo of the well")
            finish()
        }
        sync()
        val received = app.server.packages.records.values.single()
        assertTrue(received.xml, "South well" in received.xml && "aside" !in received.xml)
        assertEquals(2, received.files.size)
        for (i in 0..1) assertTrue(received.files.any { Photo(i).bytes.contentEquals(it.bytes) })
    }

    /** Whoever wants to type another number takes the old one away first, and that is a moment without any entry. */
    @Test
    fun `a lock while the number is being changed takes nothing, neither answers nor photos`() {
        join(publish(xform = Forms.wells()))
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            countThem("2")
            for ((i, name) in listOf("North well", "South well").withIndex()) {
                photo = Photo(i)
                answer("Name of the well", name)
                takePhoto()
                pass("A photo of the well")
            }
            goBackFrom(word(R.string.fill_end))
            repeat(2) {
                goBackFrom("A photo of the well")
                goBackFrom("Name of the well")
            }
            goBackFrom("to fill in.")
            type("How many wells are there?", "")
            wait { app.session.lock() }
        }
        place.close()
        unlock()
        assertTrue(drafts().single().answers.xml, "<many></many>" in drafts().single().answers.xml)
        assertEquals(2, filesOf(drafts().single()).size)
        place.again().arrive().onScreen {
            countThem("3")
            for (name in listOf("North well", "South well")) {
                sees(name)
                pass("Name of the well")
                sees(R.string.fill_photo_remove)
                pass("A photo of the well")
            }
            sees("Name of the well")
            misses("South well")
        }
        assertEquals(2, filesOf(drafts().single()).size)
    }

    @Test
    fun `what stays taken out is not sent`() {
        join(publish(xform = Forms.wells()))
        Shown(Task.New("form-1")).arrive().onScreen {
            countThem("1")
            answer("Name of the well", "North well")
            takePhoto()
            goBackFrom("A photo of the well")
            goBackToTheNumber()
            answer("How many wells are there?", "0")
            finish()
        }
        sync()
        val received = app.server.packages.records.values.single()
        assertFalse(received.xml, "North well" in received.xml)
        assertTrue(received.files.isEmpty())
        assertTrue(filesOf(finished().single()).isEmpty())
    }

    private fun publishList(): () -> Unit = {
        app.server.put(
            "list",
            "list-1",
            json("""{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name"]}""")
        )
        for ((id, name) in listOf(OAK to "Oak", FIG to "Fig")) {
            val row = """{"list":"list-1","uuid":"$id","label":"$name","version":1,"owner":"",
                "data":{"tree_name":"$name"}}"""
            app.server.put("entity", "row-$name", json(row))
        }
    }

    @Test
    fun `the list is renewed over night, and the draft keeps what was chosen`() {
        val list = """{"attachments":[{"name":"trees.csv","list":"list-1"}]}"""
        join(
            publishList(),
            publish("form-1", xform = Forms.tree("form-1")),
            publish("form-2", list, Forms.visit("form-2"))
        )
        app.line = noNetwork
        Shown(Task.New("form-1")).arrive().onScreen {
            answer("Name of the tree", "Palm")
            finish()
        }
        val place = Shown(Task.New("form-2"), "place-2").arrive()
        place.onScreen {
            sees("Which trees did you see?")
            listOf("Oak", "Palm").forEach(::press)
            pass("Which trees did you see?")
            press("Oak")
            pass("Which is the tallest?")
            sees("Anything else?")
            misses(gone)
            until("Saving") { isKept("<first>$OAK</first>", at = "said") }
        }
        place.close()
        app.server.delete("entity", "row-Oak")
        // The renewed list arrives, but the server does not take the new tree yet.
        app.direct()
        app.between(at("POST", "/packages", always { answer(413) }))
        sync()
        startAgain()
        place.again().arrive().onScreen {
            goBackFrom("Anything else?")
            sees(OAK)
            sees(gone)
            goBackFrom("Which is the tallest?")
            sees(gone)
            // The one that this phone put in the list itself is still there.
            sees("Palm")
            pass("Which trees did you see?")
            pass("Which is the tallest?")
            answer("Anything else?", "No")
            finish()
        }
        app.direct()
        sync()
        val (visits, trees) = app.server.packages.records.values.map { it.xml }.partition { "<seen>" in it }
        val palm = Regex("""<entity [^>]*id="([^"]+)"""").find(trees.single())!!.groupValues[1]
        val received = visits.single()
        assertTrue(received, "<seen>$OAK $palm</seen><first>$OAK</first>" in received)
    }

    private companion object {
        const val OAK = "5f0c6a2e-0001-4000-8000-00000000000a"
        const val FIG = "5f0c6a2e-0001-4000-8000-00000000000b"
    }
}
