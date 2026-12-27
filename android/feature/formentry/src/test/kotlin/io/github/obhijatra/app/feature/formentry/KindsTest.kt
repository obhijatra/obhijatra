// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.hasText
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.strings.R
import org.junit.Test
import org.robolectric.annotation.Config

/** The rarer kinds and looks of questions, in the hands of everyone; the usual ones are in [ScreenshotsTest]. */
@Config(sdk = [36])
internal class KindsTest : FormTest() {
    private val answers = arrayOf(
        Triple("bad", "Bad", "খারাপ"),
        Triple("fair", "Neither good nor bad", "ভালোও নয়, খারাপও নয়"),
        Triple("good", "Good", "ভালো")
    )

    private val looks = listOf(Look.English, Look.Bangla, Look.BanglaSmallLarge)

    private fun scenes(form: TestForm, vararg names: String) = names.forEach { name ->
        for (look in looks) shoot("kind-$name", look, form) { goTo(name) }
    }

    @Test
    fun words() = scenes(
        TestForm()
            .ask("digits", "Telephone number", "টেলিফোন নম্বর", appearance = "numbers")
            .ask(
                "link",
                "The page of the project",
                "প্রকল্পের পাতা",
                appearance = "url",
                value = "https://example.org/a"
            )
            .ask("secret", "The code on the paper", "কাগজের কোড", appearance = "masked")
            .ask(
                "app",
                "Measure with the other app",
                "অন্য অ্যাপে মাপুন",
                appearance = "ex:org.example.measure(unit='m')"
            )
            .ask("printed", "Print the receipt", "রসিদ ছাপুন", appearance = "printer:org.example.print('x')")
            .ask("known", "The number of this place", "এই জায়গার নম্বর", rules = READ_ONLY, value = "A-17"),
        "digits",
        "link",
        "secret",
        "app",
        "printed",
        "known"
    )

    @Test
    fun numbers() {
        val scale = "start=\"1\" end=\"5\" step=\"1\""
        scenes(
            TestForm()
                .ask("counter", "How many hens are there?", "মুরগি কয়টি?", "int", appearance = "counter")
                .ask("exact", "How heavy is it (kg)?", "ওজন কত (কেজি)?", "decimal")
                .ask("direction", "Which way does the door face?", "দরজা কোন দিকে?", "decimal", appearance = "bearing")
                .ask("stars", "How good was the meal?", "খাবার কেমন ছিল?", "int", "range", "rating", attributes = scale)
                .ask("picker", "Which floor is it?", "এটি কয় তলা?", "int", "range", "picker", attributes = scale)
                .ask("ladder", "Where do you stand?", "আপনি কোথায়?", "int", "range", "vertical", attributes = scale)
                .ask("smooth", "How full is it?", "কতটা ভরা?", "int", "range", "no-ticks", attributes = scale),
            "counter",
            "exact",
            "direction",
            "stars",
            "picker",
            "ladder",
            "smooth"
        )
    }

    @Test
    fun dates() = scenes(
        TestForm()
            .ask("wheel", "When was it built?", "কবে তৈরি?", "date", appearance = "no-calendar")
            .ask("bangla", "When was the harvest?", "ফসল কবে কাটা হয়েছে?", "date", appearance = "bangla")
            .ask("nepali", "When was the wedding?", "বিয়ে কবে হয়েছে?", "date", appearance = "bikram-sambat")
            .ask("islamic", "When was the feast?", "উৎসব কবে ছিল?", "date", appearance = "islamic"),
        "wheel",
        "bangla",
        "nepali",
        "islamic"
    )

    @Test
    fun choices() = scenes(
        TestForm()
            .choose("likert", "How was the harvest?", "ফসল কেমন হয়েছে?", *answers, appearance = "likert")
            .choose("columns", "And the year before?", "আগের বছর?", *answers, appearance = "columns-3 no-buttons")
            .choose("quick", "And this year?", "আর এ বছর?", *answers, appearance = "quick")
            .choose("map", "Point at the field", "জমি দেখান", *answers, appearance = "image-map")
            .choose("fixed", "What was said before", "আগে যা বলা হয়েছে", *answers, rules = READ_ONLY)
            .chooseListed("none", "Who else was there?", "আর কে ছিলেন?", answers, answers.map { it.first }.toSet())
            .group("table", "What do you think of these?", "এগুলো কেমন?", "field-list") {
                choose("head", "Your view", "আপনার মত", *answers, appearance = "label")
                choose("road", "The road", "রাস্তা", *answers, appearance = "list-nolabel")
                choose("school", "The school", "স্কুল", *answers, appearance = "list-nolabel")
            },
        "likert",
        "columns",
        "quick",
        "map",
        "fixed",
        "none",
        "table"
    )

    @Test
    fun files() {
        fun TestForm.file(name: String, en: String, bn: String, kind: String, looks: String? = null) =
            ask(name, en, bn, "binary", "upload", looks, attributes = "mediatype=\"$kind/*\"")
        scenes(
            TestForm()
                .file("marked", "Mark the crack", "ফাটল চিহ্নিত করুন", "image", "annotate")
                .file("drawn", "Draw the way to the house", "বাড়ির পথ আঁকুন", "image", "draw")
                .file("face", "Take a photo of yourself", "নিজের ছবি তুলুন", "image", "new-front")
                .file("spoken", "Record what is said", "যা বলা হয় রেকর্ড করুন", "audio", "new")
                .file("film", "Add a video of the pump", "পাম্পের ভিডিও যোগ করুন", "video")
                .file("filmed", "Film the pump", "পাম্পের ভিডিও তুলুন", "video", "new")
                .ask(
                    "hidden",
                    "Scan the sealed card",
                    "সিল করা কার্ড স্ক্যান করুন",
                    "barcode",
                    appearance = "hidden-answer"
                )
                .ask("spot", "Point at the well", "নলকূপ দেখান", "geopoint", appearance = "placement-map")
                .ask("path", "Walk the canal", "খাল ধরে হাঁটুন", "geotrace")
                .ask("field", "Walk around the field", "জমি ঘুরে হাঁটুন", "geoshape"),
            "marked",
            "drawn",
            "face",
            "spoken",
            "film",
            "filmed",
            "hidden",
            "spot",
            "path",
            "field"
        )
    }

    @Test
    fun `what a question shows and plays`() = scenes(
        TestForm().ask(
            "all",
            "Look and listen, then say what it is",
            "দেখুন ও শুনুন, তারপর বলুন এটি কী",
            media = mapOf("image" to "well.png", "audio" to "a.mp3", "video" to "a.mp4")
        ),
        "all"
    )

    @Test
    fun `a picture that did not come with the form`() {
        val form = TestForm().ask("lost", "Look at this", "এটি দেখুন", media = mapOf("image" to "lost.png"))
        for (look in looks) {
            shoot("kind-lost", look, form) { await { shows(word(R.string.fill_file_missing, "name" to "lost.png")) } }
        }
    }

    @Test
    fun `a calendar that is not here is told, for a date is written in another way in it`() {
        val form = TestForm()
            .ask("nepali", "When was the wedding?", "বিয়ে কবে হয়েছে?", "date", appearance = "bikram-sambat")
            .ask("myanmar", "When was the feast?", "উৎসব কবে ছিল?", "dateTime", appearance = "myanmar")
            .ask("islamic", "When was the fair?", "মেলা কবে ছিল?", "date", appearance = "islamic")
        show(open(form)) {
            goTo("nepali")
            sees(R.string.android_question_calendar_not_yet)
            goTo("myanmar")
            sees(R.string.android_question_calendar_not_yet)
            goTo("islamic")
            misses(R.string.android_question_calendar_not_yet)
        }
    }

    private fun Walk.shows(text: String) = ui.onAllNodes(hasText(text)).fetchSemanticsNodes().isNotEmpty()

    private companion object {
        const val READ_ONLY = "readonly=\"true()\""
    }
}
