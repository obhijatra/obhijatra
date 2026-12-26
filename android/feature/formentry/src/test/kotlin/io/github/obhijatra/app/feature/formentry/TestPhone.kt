// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.place.Fix
import io.github.obhijatra.app.capture.place.PlaceState
import io.github.obhijatra.app.core.designsystem.DsButton
import java.time.Instant
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.flow
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf

/** A phone with a camera, a scanner and satellites that always work. */
internal object TestPhone {
    private val photo = object : CapturedFile {
        override val name = null
        override val type = "image/jpeg"
        override val size = null

        override fun open() = FormTest.picture(640, 480).inputStream()
    }

    val good = PlaceState.Found(fix(4.0))
    val fair = PlaceState.Found(fix(12.0))

    fun fix(accuracy: Double) = Fix(25.3287123, 89.5431456, 21.0, accuracy, Instant.EPOCH, mock = false)

    fun with(vararg places: PlaceState = arrayOf(PlaceState.Searching, fair, good)) = Phone(
        places = {
            flow {
                places.forEach { emit(it) }
                awaitCancellation()
            }
        },
        camera = { _, _, onPhoto -> DsButton("Click", { onPhoto(photo) }) },
        scanner = { _, onCode -> DsButton("Read", { onCode("HH-0101") }) }
    )

    fun allowPlace() =
        shadowOf(RuntimeEnvironment.getApplication()).grantPermissions(android.Manifest.permission.ACCESS_FINE_LOCATION)
}
