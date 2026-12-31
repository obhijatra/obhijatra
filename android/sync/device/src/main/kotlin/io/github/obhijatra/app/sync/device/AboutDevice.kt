// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

/**
 * What the server is told about this phone: enough to recognise it in a list, and no more. For example
 * "Android 10" and "Samsung SM-A037F"; never a serial number or the name that the person gave the phone.
 */
data class AboutDevice(val os: String, val model: String)
