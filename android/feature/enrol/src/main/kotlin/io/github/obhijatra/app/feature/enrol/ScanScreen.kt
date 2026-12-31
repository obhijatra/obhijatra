// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.capture.CameraControl
import io.github.obhijatra.app.capture.CaptureLook
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.code.CodeKind
import io.github.obhijatra.app.capture.code.CodeScanner
import io.github.obhijatra.app.capture.files.Choice
import io.github.obhijatra.app.capture.files.rememberFilePicker
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

data class ScanState(
    val step: Step,
    /** What was wrong with the last code; the camera is off until the person wants to try again. */
    val problem: ScanProblem? = null,
    /** A photo is being searched for a code. */
    val busy: Boolean = false
)

enum class ScanProblem(internal val words: Int) {
    /** A code of something else, such as a parcel. */
    OTHER_CODE(R.string.collect_scan_other),
    NOTHING_IN_PHOTO(R.string.fill_scanner_nothing),
    PHOTO_UNREADABLE(R.string.fill_photo_unknown)
}

interface ScanActions {
    fun back()

    /** Each code is told once for as long as the screen is there. */
    fun read(text: String)

    /** For a code that arrived on this same phone as a picture. */
    fun photo(choice: Choice)

    /** Puts the problem away and scans once more. */
    fun again()

    fun type()
}

/** Reads the code that the administrator shows, with the camera or from a photo. */
@Composable
fun ScanScreen(state: ScanState, actions: ScanActions) = ScanScreen(state, actions) {
    CodeScanner({ actions.read(it.text) }, Modifier.fillMaxSize(), ONLY_QR)
}

@Composable
internal fun ScanScreen(state: ScanState, actions: ScanActions, scanner: @Composable () -> Unit) {
    val picker = rememberFilePicker(actions::photo, accept = "image/*")
    BackHandler(onBack = actions::back)
    DsScreen(
        topBar = {
            DsTopBar(
                words(R.string.collect_join_scan),
                subtitle = state.step.text(),
                leave = Leave.BACK,
                onLeave = actions::back
            )
        },
        actions = {
            DsActionArea {
                DsButton(words(R.string.fill_scan_photo), picker::choose, busy = state.busy || picker.busy)
                DsButton(words(R.string.fill_scan_type), actions::type)
            }
        }
    ) {
        if (state.problem == null) {
            Box(Modifier.fillMaxSize().padding(horizontal = DsTokens.spacePage, vertical = DsTokens.space12)) {
                CompositionLocalProvider(LocalCaptureLook provides EnrolCaptureLook, content = scanner)
            }
        } else {
            DsPage {
                DsNotice(words(state.problem.words), tone = Tone.WARNING)
                DsButton(words(R.string.fill_scan_again), actions::again, kind = ButtonKind.FILLED, wide = true)
            }
        }
    }
}

private val ONLY_QR = setOf(CodeKind.Qr)

/** The camera's screens in the parts of the design system. */
internal val EnrolCaptureLook = CaptureLook(
    mainButton = { text, onClick, modifier, enabled ->
        DsButton(text, onClick, modifier, ButtonKind.FILLED, enabled = enabled)
    },
    otherButton = { text, onClick, modifier -> DsButton(text, onClick, modifier) },
    cameraButton = { control, label, on, onClick ->
        val icon = when (control) {
            CameraControl.Light -> DsIcons.FlashOn
            CameraControl.OtherCamera -> DsIcons.Sync
        }
        Box(Modifier.background(Ds.colours.surface, DsShapes.full)) {
            DsIconButton(icon, label, onClick, chosen = on.takeIf { control == CameraControl.Light })
        }
    },
    notice = { text, modifier -> DsNotice(text, modifier, Tone.WARNING) }
)
