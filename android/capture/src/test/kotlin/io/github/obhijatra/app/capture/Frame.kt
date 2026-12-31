// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import androidx.camera.core.ImageInfo
import androidx.camera.core.ImageProxy
import java.lang.reflect.Proxy
import java.nio.ByteBuffer

/** A picture as CameraX hands it over; it counts how often it is given back. */
class Frame(private val bytes: ByteArray = ByteArray(0), private val turn: Int = 0) {
    var closed = 0
        private set

    val proxy: ImageProxy = stand { name ->
        when (name) {
            "close" -> closed++.let { }
            "getImageInfo" -> info
            "getPlanes" -> arrayOf(plane)
            else -> error(name)
        }
    }

    private val info: ImageInfo = stand { name -> if (name == "getRotationDegrees") turn else error(name) }

    private val plane: ImageProxy.PlaneProxy = stand { name ->
        // CameraX has read in it already, and the memory is not an array of ours.
        if (name == "getBuffer") ByteBuffer.allocateDirect(bytes.size).put(bytes) else error(name)
    }

    private inline fun <reified T> stand(crossinline answer: (String) -> Any?): T =
        Proxy.newProxyInstance(T::class.java.classLoader, arrayOf(T::class.java)) { _, method, _ ->
            answer(method.name).takeIf { it !== Unit }
        } as T
}
