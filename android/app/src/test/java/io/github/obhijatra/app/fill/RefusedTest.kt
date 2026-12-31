// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.sync.noNetwork
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/** Whether a form can be filled in is said before its first question, with a way on wherever there is one. */
internal class RefusedTest : FillTest() {
    private fun Hand.says(code: String) = sees(RuntimeEnvironment.getApplication().errorWords(code, false))

    /** A form with a list that comes in a file of its own, which the server has lost for now. */
    private fun formWithoutItsList(): () -> Unit {
        val csv = "name,label\nbend,Palm Bend\nbridge,Old Bridge\n".encodeToByteArray()
        val file = app.server.addFile(csv)
        lost = file.getValue("sha256").toString().trim('"') to csv
        app.server.files -= lost.first
        val attachment = """{"name":"villages.csv","type":"text/csv",${file.toString().removePrefix("{")}"""
        return publish(change = """{"attachments":[$attachment]}""", xform = Forms.village("form-1"))
    }

    private lateinit var lost: Pair<String, ByteArray>

    @Test
    fun `not all of the form is here yet`() {
        join(formWithoutItsList())
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            says("form_not_ready")
            shoot("not-ready")
            // Without a connection that changes nothing, and the button works again afterwards.
            app.line = noNetwork
            press(R.string.collect_look_now)
            until("The end of looking") { (place.stage as? FillStage.Refused)?.isBusy == false }
            says("form_not_ready")
            app.direct()
            app.server.addFile(lost.second)
            press(R.string.collect_look_now)
            choose("Which village?", "Old Bridge")
            finish()
        }
        sync()
        assertTrue("<village>bridge</village>" in app.server.packages.records.values.single().xml)
    }

    @Test
    fun `a form with a large file waits for Wi-Fi, or comes over mobile data when somebody wants that`() {
        val file = app.server.addFile(ByteArray(3_000_000) { (it % 251).toByte() })
        val film = """{"name":"how.mp4","type":"video/mp4",${file.toString().removePrefix("{")}"""
        app.server.describe("""{"media_network":"wifi"}""")
        val network = app.phone.network.facts
        network.value = NetworkFacts(offline = false, metered = true, id = "mobile")
        join(publish(change = """{"attachments":[$film]}"""))
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            sees("This form still needs 3 MB, and large files wait for Wi-Fi")
            misses(R.string.collect_look_now)
            shoot("waits-for-wifi")
            // Without a connection this does not work, which is said.
            app.line = noNetwork
            press(R.string.android_mobile_fetch)
            says("no_connection")
            // Whoever comes to Wi-Fi need not decide anything, and is not told to wait for it.
            network.value = NetworkFacts(offline = false, metered = false, id = "wifi-2")
            sees(R.string.collect_look_now)
            misses("wait for Wi-Fi")
            network.value = NetworkFacts(offline = false, metered = true, id = "mobile")
            app.direct()
            press(R.string.android_mobile_fetch)
            sees("Name of the place")
        }
    }

    @Test
    fun `the keys of the form are compared first`() {
        val key = TestIdentity.make().recipient
        join(publish(change = """{"encryption":{"mode":"e2ee","recipients":["$key"]}}"""))
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            says("keys_not_accepted")
            shoot("keys")
            press(R.string.collect_keys_compare)
            assertEquals(listOf("keys of form-1"), place.led)
            // They were accepted on the screen for that, and the form is opened again in the same place or another.
            wait { vault.library.acceptSealing("form-1", vault.library.form("form-1")!!.sealingChange!!) }
            sees("Name of the place")
            sees(R.string.collect_form_e2ee)
        }
    }

    @Test
    fun `what was begun for a key holder goes on saying so, whatever the server makes of the form`() {
        val key = TestIdentity.make().recipient
        val settings = """"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":true}"""
        join(publish(change = """{"encryption":{"mode":"e2ee","recipients":["$key"]},$settings}"""))
        wait { vault.library.acceptSealing("form-1", vault.library.form("form-1")!!.sealingChange!!) }
        sendOne()
        val begun = Shown(Task.New("form-1")).arrive()
        begun.onScreen { answer("Name of the place", "Old Bridge") }
        until("Saving") { isKept("Old Bridge", at = "works") }
        begun.close()
        // Somebody has taken over the server, and wants to read records too.
        publish(change = """{"xml_form_id":"other","encryption":{"mode":"sealed"},$settings}""")()
        sync()
        val ours = listOf(Task.Draft(drafts().single().summary.id), Task.Correct(finished().single().summary.id))
        ours.forEachIndexed { i, task ->
            Shown(task, "later-$i").arrive().onScreen { sees(R.string.collect_form_e2ee) }
        }
        Shown(Task.New("form-1"), "new").arrive().onScreen {
            sees("Name of the place")
            misses(R.string.collect_form_e2ee)
        }
    }

    @Test
    fun `a closed form opens by itself as soon as the office opens it again`() {
        join(publish(change = """{"state":"closing"}"""))
        Shown(Task.New("form-1")).arrive().onScreen {
            says("form_closed")
            publish()()
            sync()
            sees("Name of the place")
        }
    }

    @Test
    fun `the app is too old for new records, not for those that were begun`() {
        join(publish())
        val begun = Shown(Task.New("form-1")).arrive()
        begun.onScreen { answer("Name of the place", "Three Palms") }
        until("Saving") { isKept("Three Palms", at = "works") }
        begun.close()
        app.server.describe("""{"min_app":"0.2.0"}""")
        sync()
        val place = Shown(Task.New("form-1"), "place-2").arrive()
        place.onScreen {
            says("update_needed")
            press(R.string.collect_update_look)
            press(R.string.collect_to_forms)
        }
        assertEquals(listOf("new version", "forms"), place.led)
        assertTrue(Shown(Task.Draft(drafts().single().summary.id), "place-3").arrive().stage is FillStage.Open)
    }

    @Test
    fun `what is not there or may not be touched`() {
        join(publish(change = """{"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}}"""), {
            app.server.addForm("broken", xform = "<h:html>made up</h:html>")
        })
        sendOne()
        val sent = finished().single().summary.id
        val whys = listOf(
            Task.New("nothing") to DeviceError.Code.NOT_FOUND,
            Task.Correct(sent) to DeviceError.Code.EDIT_NOT_ALLOWED
        )
        whys.forEachIndexed { i, (task, why) ->
            Shown(task, "place-$i").arrive().onScreen {
                says(why.key)
                misses(R.string.common_try_again)
            }
        }
        val broken = Shown(Task.New("broken"), "broken").arrive()
        assertTrue((broken.stage as FillStage.Refused).why is Refusal.Unreadable)
        broken.onScreen {
            sees(R.string.collect_fill_failed)
            press(R.string.fill_open_details)
            sees("form_not_xml")
            shoot("unreadable")
            press(R.string.collect_to_forms)
        }
        assertEquals(listOf("forms"), broken.led)
    }

    @Test
    fun `a question that the app cannot ask yet is announced once, or keeps the form closed`() {
        join(publish(xform = Forms.line("form-1", isRequired = false)), {
            publish("form-2", xform = Forms.line("form-2", isRequired = true))()
        })
        Shown(Task.New("form-1")).arrive().onScreen {
            sees(R.string.android_form_not_yet_heading)
            sees(R.string.android_form_not_yet_optional)
            shoot("not-yet")
            press(R.string.common_continue)
            sees("Name of the field")
        }
        // Forty times a day would be too often.
        Shown(Task.New("form-1"), "place-2").arrive().onScreen { sees("Name of the field") }
        val closed = Shown(Task.New("form-2"), "place-3").arrive()
        closed.onScreen {
            sees(R.string.android_form_not_yet_required)
            misses(R.string.common_continue)
            sign(R.string.common_back)
        }
        assertEquals(listOf("back"), closed.led)
    }

    @Test
    fun `a full disk keeps a form closed only until there is room`() {
        join(publish())
        app.phone.databases.fault = { throw PhoneFault(PhoneFault.Code.STORAGE_FULL) }
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            says("storage_full")
            relieve()
            press(R.string.common_try_again)
            sees("Name of the place")
        }
    }
}
