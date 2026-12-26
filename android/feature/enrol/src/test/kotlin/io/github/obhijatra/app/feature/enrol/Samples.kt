// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.TextFieldState
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.strings.Language
import java.lang.reflect.Proxy

/** Made-up people and places, in the language of the screen. Nobody and nothing has these names. */
internal class Samples(bangla: Boolean) {
    val organisation = if (bangla) "সাত কুয়া জরিপ" else "Seven Wells Survey"
    val address = "https://survey.example.org"
    val fingerprint = "k7Qd2mIl0Oab"
    val bela = PersonName("1", if (bangla) "বেলা নদী" else "Bela Nodi", organisation)
    val asim = PersonName("2", if (bangla) "অসীম পাহাড়" else "Asim Pahar", organisation)
    val long = PersonName(
        "3",
        if (bangla) "শ্রাবণী আকাশলীনা মেঘমালা" else "Srabani Akashlina Meghmala",
        if (bangla) "উত্তর বিলের পানি ও স্বাস্থ্য গবেষণা" else "Northern Lakes Water and Health Research"
    )
    val language = if (bangla) Language.BANGLA else Language.ENGLISH
    val forms = if (bangla) {
        listOf("কুয়ার যত্ন", "বাজারদর, সাপ্তাহিক", "বিদ্যালয় পরিদর্শন")
    } else {
        listOf("Care of wells", "Market prices, weekly", "School visit")
    }

    val unlock = UnlockState(bela, listOf(bela), language)
    val unsent = Unsent(3, RecordState.WAITING)
    val found = JoinStage.Found(organisation, address)

    /** 14 and 22 November 2026, at noon in Bangladesh. */
    val left = LeftBehind(asim.name, 4, 1_794_636_000_000, 1_795_327_200_000, 2, canOpen = true)

    companion object {
        val SECOND = Step(2, 4)

        fun of(look: Look) = Samples(look.language.startsWith("bn"))
    }
}

internal fun typed(text: String = "") = TextFieldState(text)

/** Actions that write down what was asked of them: "digit 3", "back". */
internal inline fun <reified T : Any> recording(calls: MutableList<String> = mutableListOf()): T {
    val type = T::class.java
    val proxy = Proxy.newProxyInstance(type.classLoader, arrayOf(type)) { self, method, given ->
        when (method.name) {
            "equals" -> self === given[0]
            "hashCode" -> System.identityHashCode(self)
            "toString" -> type.simpleName
            else -> calls.add((listOf(method.name) + given.orEmpty()).joinToString(" "))
        }
    }
    return type.cast(proxy)!!
}
