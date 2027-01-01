// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.Page
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.Removal
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.api.Text
import io.github.obhijatra.app.engine.api.UserDetails
import java.time.OffsetDateTime

/** Carries out the steps of one conformance case, in the order that conformance/README.md gives. */
internal class ConformanceRun(
    start: Map<String, Any?>,
    /** Reads the form, with newer files in the place of some of its own. */
    private val load: suspend (newer: Map<String, Any?>) -> FormDefinition
) {
    private val start = Json(start, START_KEYS)
    private lateinit var form: FormDefinition
    private lateinit var session: FormSession
    private var removal: Removal? = null
    private var finished = ""
    private var now = timeIn(start["now"] as String? ?: "2026-12-26T10:00:00+06:00")

    /** The orders in which the choices of a question were seen. */
    private val orders = HashMap<String, List<List<*>>>()

    suspend fun run(steps: List<Map<String, Any?>>) {
        form = load(emptyMap())
        open(mode = SessionMode.valueOf((start.text("mode") ?: "new").uppercase()), start.text("record"), null)
        steps.forEachIndexed { i, step ->
            try {
                step(Json(step, STEP_KEYS))
            } catch (e: Throwable) {
                throw AssertionError("step ${i + 1}: ${e.message}", e)
            }
        }
        session.close()
    }

    private suspend fun open(mode: SessionMode, record: String?, draft: Draft?) {
        val user = start.map("user")
        session = form.open(
            SessionOptions(
                mode = mode,
                draft = draft,
                record = record?.let { SavedRecord(it) },
                language = start.text("language"),
                user = UserDetails(user["name"] as String?, user["email"] as String?, user["phone"] as String?),
                device = start.text("device"),
                prefill = start.map("prefill").mapValues { it.value as String },
                now = { now }
            )
        )
        givePlace()
    }

    /** As the app does when the form asks for the place in the background. */
    private suspend fun givePlace() {
        val place = start.text("location") ?: return
        if (session.screen().wantsPlace) session.putPlace(placeIn(place))
    }

    private fun placeIn(text: String): GeoPoint {
        val numbers = text.split(' ').map(String::toDouble)
        return GeoPoint(numbers[0], numbers[1], numbers.getOrNull(2), numbers.getOrNull(3))
    }

    private suspend fun step(step: Json) {
        step.text("now")?.let { now = timeIn(it) }
        for ((path, text) in step.map("set")) give(path, text as String?)
        for ((path, text) in step.map("refuse")) mustRefuse(path, text as String)
        for ((path, type) in step.map("file")) giveFile(path, type as String?)
        givePlace()
        step.text("next")?.let { next(it, step.text("leave")) }
        step.flag("back")?.let { check((session.previous() != null) == it) { "going back was ${!it}" } }
        step.text("go")?.let { go(it) }
        step.text("add")?.let { session.addEntry(node(it).id, step.text("after")?.let { after -> node(after).id }) }
        step.text("remove")?.let { removal = session.removeEntry(node(it).id).removal }
        if (step.has("undo")) session.putBack(checkNotNull(removal))
        step.text("language")?.let { session.setLanguage(it) }
        if (step.has("lists")) form = load(step.map("lists"))
        if (step.has("reopen")) reopen()
        step.text("finalise")?.let { finalise(it) }
        if (step.has("edit")) {
            session.close()
            open(SessionMode.EDIT, finished, null)
        }
        look(step)
    }

    private suspend fun node(path: String): FormNode = session.find(path) ?: error("there is no $path")

    private suspend fun question(path: String): QuestionNode =
        node(path) as? QuestionNode ?: error("$path is not a question")

    private suspend fun give(path: String, text: String?) {
        val question = question(path)
        session.setAnswer(question.id, text?.let { answerOf(question.type, it) })
    }

    /** As a screen would give what the case has as text. */
    private fun answerOf(type: QuestionType, text: String): Answer? =
        if (type == QuestionType.DATETIME) Answer.DateTime(text) else Answers.decode(type, text)

    private suspend fun giveFile(path: String, type: String?) {
        val file = type?.let { AnswerFile(session.newFileName(it), it, size = 1) }
        session.setAnswer(question(path).id, file?.let(Answer::File))
    }

    private suspend fun mustRefuse(path: String, text: String) {
        val before = question(path).written
        try {
            give(path, text)
        } catch (_: FormException) {
            check(question(path).written == before) { "$path was refused but changed" }
            return
        }
        error("$path took \"$text\"")
    }

    private suspend fun next(expected: String, leave: String?) {
        val move = session.next(leave?.let { node(it).id })
        val outcome = when (move) {
            is Move.Moved -> "moved"
            is Move.Problems -> "problems"
            is Move.AddAnother -> "add_another"
        }
        check(outcome == expected) { "next gave $outcome, not $expected, at ${placeOf(move.screen.page)}" }
    }

    private suspend fun go(path: String) {
        if (path == "end") session.goToEnd() else checkNotNull(session.goTo(path)) { "cannot go to $path" }
    }

    private suspend fun reopen() {
        val draft = session.save()
        session.close()
        open(SessionMode.NEW.takeIf { session.mode == SessionMode.NEW } ?: session.mode, null, draft)
    }

    private suspend fun finalise(expected: String) {
        when (val result = session.finalise()) {
            is FinaliseResult.Ready -> {
                check(expected == "ok") { "the record was accepted" }
                finished = result.record.xml
            }

            is FinaliseResult.Problems ->
                check(expected == "problems") { "problems: ${result.problems.map { it.path to it.kind }}" }
        }
    }

    private fun placeOf(page: Page?): String = if (page == null) "end" else page.ref.path

    private suspend fun look(step: Json) {
        step.text("page")?.let { same("the page", placeOf(session.screen().page), it) }
        step.texts("pages")?.let { same("the pages", session.pages().map { page -> page.path }, it) }
        if (step.has("problems")) {
            val problems = session.problems().associate { it.path to it.kind.name.lowercase() }
            same("the problems", problems.toList(), step.map("problems").toList())
        }
        for ((path, expected) in step.map("expect")) {
            @Suppress("UNCHECKED_CAST")
            lookAt(path, Json(expected as Map<String, Any?>, FIELD_KEYS))
        }
        for ((path, expected) in step.map("record")) {
            mustFit(
                "the record's $path",
                RecordText.at(finished, path),
                expected
            )
        }
        step.text("xml")?.let { RecordText.mustBe(finished, it) }
    }

    private suspend fun lookAt(path: String, expected: Json) {
        val node = node(path)

        fun check(what: String, key: String, actual: Any?) {
            if (expected.has(key)) same("$path: $what", actual, expected.any(key))
        }

        fun text(key: String, actual: Text?) {
            if (expected.has(key)) mustFit("$path: $key", actual?.plain, expected.any(key))
        }
        check("relevant", "relevant", node.isRelevant.toString())
        if (expected.has("value")) mustFit(path, valueOf(node), expected.any("value"))
        text("label", node.label)
        check("the entries", "entries", (node as? RepeatNode)?.entries?.size?.toString())

        fun media(media: Media) {
            check("image", "image", media.image)
            check("the larger picture", "bigImage", media.bigImage)
            check("audio", "audio", media.audio)
            check("video", "video", media.video)
        }
        when (node) {
            is QuestionNode -> {
                text("hint", node.hint)
                text("guidance", node.guidance)
                media(node.media)
                lookAtQuestion(path, node, expected)
            }

            is NoteNode -> {
                text("hint", node.hint)
                text("guidance", node.guidance)
                media(node.media)
            }

            is GroupNode, is RepeatNode, is EntryNode -> Unit
        }
    }

    private fun lookAtQuestion(path: String, node: QuestionNode, expected: Json) {
        fun check(key: String, actual: Any?) {
            if (expected.has(key)) same("$path: $key", actual, expected.any(key))
        }
        check("required", node.isRequired.toString())
        check("readonly", node.isReadOnly.toString())
        val choices = node.choices.map { it.value }
        if (expected.has("mixed")) lookAtOrder(path, choices, expected) else check("choices", choices)
        check("choiceLabels", node.choices.map { it.label.plain })
        check("gone", node.choices.filter { it.isGone }.map { it.value })
        check("problem", node.problem?.kind?.name?.lowercase())
        if (expected.has("message")) mustFit("$path: message", node.problem?.message?.plain, expected.any("message"))
        check("shown", (node.error != null).toString())
    }

    private fun lookAtOrder(path: String, actual: List<String>, expected: Json) {
        val all = checkNotNull(expected.texts("choices")) { "$path: \"mixed\" needs the choices" }
        same("$path: all choices", actual.sorted(), all.sorted())
        val seen = orders[path] ?: listOf(all)
        val mixed = expected.text("mixed")
        val fits = if (mixed == "anew") actual !in seen else actual == seen.last()
        check(fits) { "$path: the order is $actual, not $mixed; seen were $seen" }
        orders[path] = seen + listOf(actual)
    }

    private fun valueOf(node: FormNode): String? = when (node) {
        is QuestionNode -> node.written
        is NoteNode -> node.value
        else -> null
    }

    companion object {
        private val START_KEYS =
            setOf("now", "zone", "language", "user", "device", "prefill", "location", "lastSaved", "record", "mode")
        private val STEP_KEYS = setOf(
            "now", "set", "refuse", "file", "next", "leave", "back", "go", "add", "after", "remove", "undo",
            "language", "lists", "reopen", "finalise", "edit", "page", "pages", "problems", "expect", "record", "xml"
        )
        private val FIELD_KEYS = setOf(
            "value", "relevant", "required", "readonly", "label", "hint", "guidance", "choices", "choiceLabels",
            "mixed", "gone", "problem", "message", "shown", "image", "bigImage", "audio", "video", "entries"
        )

        private fun timeIn(text: String): Long = OffsetDateTime.parse(text).toInstant().toEpochMilli()

        fun same(what: String, actual: Any?, expected: Any?) {
            check(actual == expected) { "$what is $actual, not $expected" }
        }

        /** [expected] is a text, null for nothing, or `{ "matches": … }`. */
        fun mustFit(what: String, actual: String?, expected: Any?) {
            val fits = if (expected is Map<*, *>) {
                actual != null && Regex(expected["matches"] as String).matches(actual)
            } else {
                actual == expected
            }
            check(fits) { "$what is ${actual?.let { "\"$it\"" }}, not $expected" }
        }
    }
}
