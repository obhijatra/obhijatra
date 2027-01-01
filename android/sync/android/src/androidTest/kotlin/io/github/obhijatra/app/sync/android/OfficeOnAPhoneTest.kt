// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.core.network.OfficeCertificateCases
import io.github.obhijatra.app.core.network.UncheckedQuestionCases
import io.github.obhijatra.app.sync.device.DeviceError.Code
import org.junit.runner.RunWith

/**
 * Whom the app believes at an address inside an office, checked by Android's own TLS and its own rules for
 * certificates, which are not those of a computer and change from one Android to the next.
 */
@RunWith(AndroidJUnit4::class)
class OfficeCertificateOnAPhoneTest : OfficeCertificateCases() {
    /** Android's TLS ends the handshake before it shows the app such a certificate. */
    override val keyForSomethingElse = Code.UNEXPECTED
}

/** The one question that goes to somebody whose certificate nobody has checked. */
@RunWith(AndroidJUnit4::class)
class UncheckedQuestionOnAPhoneTest : UncheckedQuestionCases()
