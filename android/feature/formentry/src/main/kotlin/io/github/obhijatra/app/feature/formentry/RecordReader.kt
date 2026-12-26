// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormLayout
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.Heading
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.Screen
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.api.Text as Wording
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * A finished record that is only read. Keep it where turning the phone does not reach it, show it with [RecordView]
 * and [close] it afterwards.
 */
@Stable
class RecordReader private constructor(
    internal val definition: FormDefinition,
    private val session: FormSession,
    files: RecordFiles,
    private val scope: CoroutineScope
) : AutoCloseable {
    internal val gallery = Gallery(files, scope)
    private var nodes: List<FormNode> = emptyList()
    internal var lines by mutableStateOf<List<ReadLine>>(emptyList())
        private set
    internal var language by mutableStateOf("")
        private set

    /** Questions without an answer are left out at first: most forms have many that did not apply. */
    internal var showsAll by mutableStateOf(false)
        private set

    /** What the form calls this record. */
    var recordName by mutableStateOf<String?>(null)
        private set

    internal fun showAll(all: Boolean) {
        showsAll = all
        scope.launch { arrange() }
    }

    internal fun speak(name: String) {
        scope.launch { take(session.setLanguage(name)) }
    }

    private suspend fun take(screen: Screen) {
        language = screen.language
        nodes = screen.page?.nodes.orEmpty()
        arrange()
    }

    private suspend fun arrange() {
        val (now, all) = nodes to showsAll
        lines = withContext(Dispatchers.Default) { buildList { now.forEach { read(it, all, depth = 0) } } }
    }

    /** For a phone that is short of memory: pictures are read again when they are needed. */
    fun forgetPictures() = gallery.pictures.forget()

    override fun close() {
        gallery.sounds.stop()
        session.close()
    }

    companion object {
        /**
         * @param scope runs on the main thread, such as a `viewModelScope`.
         * @throws FormException when the record is damaged or belongs to another form.
         */
        suspend fun open(
            definition: FormDefinition,
            record: SavedRecord,
            files: RecordFiles,
            scope: CoroutineScope,
            language: String? = null
        ): RecordReader = withContext(Dispatchers.Main.immediate) {
            val options = SessionOptions(
                SessionMode.VIEW,
                record = record,
                language = language,
                layout = FormLayout.SINGLE
            )
            val reader = RecordReader(definition, definition.open(options), files, scope)
            reader.recordName = nameOfRecord(record.xml)
            reader.take(reader.session.screen())
            reader
        }
    }
}

/** One line of a record: a heading, or a question with its answer. */
internal sealed interface ReadLine {
    val key: String

    data class Heading(val node: FormNode, val label: Wording?, val depth: Int) : ReadLine {
        override val key = node.id.value
    }

    data class Answered(val question: QuestionNode) : ReadLine {
        override val key = question.id.value
    }

    /** What the form worked out and showed. */
    data class Shown(val note: NoteNode) : ReadLine {
        override val key = note.id.value
    }
}

private fun MutableList<ReadLine>.read(node: FormNode, all: Boolean, depth: Int) {
    if (!node.isRelevant) return
    when (node) {
        is QuestionNode -> if (all || node.answer != null) add(ReadLine.Answered(node))

        // A note without a value has only words for the person asking.
        is NoteNode -> if (!node.value.isNullOrBlank()) add(ReadLine.Shown(node))

        is GroupNode -> under(node, node.label, node.children, all, depth)

        is RepeatNode -> under(node, node.label, emptyList(), all, depth) {
            node.entries.forEach { entry -> under(entry, node.label, entry.children.orEmpty(), all, depth + 1) }
        }

        is EntryNode -> Unit
    }
}

/** A heading only where something stands under it. */
private fun MutableList<ReadLine>.under(
    node: FormNode,
    label: Wording?,
    children: List<FormNode>,
    all: Boolean,
    depth: Int,
    more: MutableList<ReadLine>.() -> Unit = {}
) {
    val inside = buildList {
        children.forEach { read(it, all, depth + 1) }
        more()
    }
    if (inside.isEmpty()) return
    if (node is EntryNode || label.said() != null) add(ReadLine.Heading(node, label, depth))
    addAll(inside)
}
