// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.files

import android.content.ActivityNotFoundException
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.OpenDocument
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.capture.picture.PictureWish
import kotlinx.coroutines.launch

/** Lets the person choose a photo or a file in the phone's own window. The app sees that one file and no other. */
@Stable
class FilePicker internal constructor(private val open: () -> Unit) {
    /** True while the chosen file is looked at, which takes a moment for a large photo. */
    var busy by mutableStateOf(false)
        internal set

    fun choose() = open()
}

/**
 * [accept] is what the form takes, for example ".pdf,.docx", or kinds of files with a star; null takes every file.
 * Photos are cleaned as [picture] says; without it they stay as they are. [onChoice] is not called when the person
 * chooses nothing.
 */
@Composable
fun rememberFilePicker(
    onChoice: (Choice) -> Unit,
    accept: String? = null,
    picture: PictureWish? = null,
    maxBytes: Long? = null
): FilePicker {
    val resolver = LocalContext.current.contentResolver
    val scope = rememberCoroutineScope()
    val wish by rememberUpdatedState(FileWish(Accept(accept), picture, maxBytes))
    val tell by rememberUpdatedState(onChoice)
    lateinit var picker: FilePicker
    val chosen = { uri: Uri? ->
        if (uri != null) {
            scope.launch {
                picker.busy = true
                val choice = try {
                    look(resolver, uri, wish)
                } finally {
                    picker.busy = false
                }
                tell(choice)
            }
        }
    }
    val media = rememberLauncherForActivityResult(PickVisualMedia()) { chosen(it) }
    val documents = rememberLauncherForActivityResult(OpenDocument()) { chosen(it) }
    picker = remember(media, documents) {
        FilePicker {
            try {
                when {
                    wish.accept.onlyPictures -> media.launch(PickVisualMediaRequest(PickVisualMedia.ImageOnly))
                    wish.accept.onlyFilms -> media.launch(PickVisualMediaRequest(PickVisualMedia.VideoOnly))
                    else -> documents.launch(wish.accept.types(::typeOf).toTypedArray())
                }
            } catch (_: ActivityNotFoundException) {
                tell(Choice.Refused(FileProblem.NoWindow))
            }
        }
    }
    return picker
}
