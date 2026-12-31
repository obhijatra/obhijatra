// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.app.Activity
import android.app.LocaleManager
import android.content.Context
import android.content.SharedPreferences
import android.content.res.Configuration
import android.os.Build
import android.os.LocaleList
import androidx.annotation.StringRes
import java.util.Locale

internal val EN_GB: Locale = Locale.forLanguageTag("en-GB")
internal val BN_BD: Locale = Locale.forLanguageTag("bn-BD-u-nu-beng")
internal val BN_BD_PLAIN_DIGITS: Locale = Locale.forLanguageTag("bn-BD-u-nu-latn")

/** The languages of the app. Each has its name in itself, for people who cannot read the one on screen. */
enum class Language(internal val locale: Locale, @StringRes val ownName: Int) {
    ENGLISH(EN_GB, R.string.android_language_english),
    BANGLA(BN_BD, R.string.android_language_bangla);

    /** Such as "bn-BD". */
    val tag: String get() = locale.stripExtensions().toLanguageTag()

    internal companion object {
        fun of(locale: Locale?): Language? = entries.find { it.locale.language == locale?.language }

        /** The first of these that the app has. */
        fun firstOf(locales: LocaleList): Language? = (0 until locales.size()).firstNotNullOfOrNull { of(locales[it]) }
    }
}

/**
 * Which language the app speaks: the person's choice, or that of the phone. Android 13 and newer keep the choice
 * themselves and show it in the phone's settings; before that it is kept here.
 */
object LanguageChoice {
    private const val LANGUAGE = "language"
    private const val PLAIN_DIGITS = "plain_digits"

    /** Null when the app follows the phone. */
    fun chosen(context: Context): Language? {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val system = context.getSystemService(LocaleManager::class.java)
            if (!system.applicationLocales.isEmpty) return Language.firstOf(system.applicationLocales)
            // A choice made before the phone got Android 13 moves to the system, once.
            return kept(context)?.also {
                forget(context)
                system.applicationLocales = LocaleList(plain(it))
            }
        }
        return kept(context)
    }

    /** The language on screen now. */
    fun shown(context: Context): Language = Language.of(shownLocale(context.resources.configuration))!!

    /** Changes the language and draws the activity again. Null follows the phone. */
    fun choose(activity: Activity, language: Language?) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            forget(activity)
            // The system starts the activity again by itself if this changes anything.
            activity.getSystemService(LocaleManager::class.java).applicationLocales =
                if (language == null) LocaleList.getEmptyLocaleList() else LocaleList(plain(language))
        } else {
            if (language == kept(activity)) return
            settings(activity).edit().putString(LANGUAGE, language?.locale?.language).apply()
            activity.recreate()
        }
    }

    /** Whether Bangla is shown with ০-৯ (as it is unless the person decides otherwise) or with 0-9. */
    fun banglaDigits(context: Context): Boolean = !settings(context).getBoolean(PLAIN_DIGITS, false)

    fun chooseDigits(activity: Activity, bangla: Boolean) {
        settings(activity).edit().putBoolean(PLAIN_DIGITS, !bangla).apply()
        activity.recreate()
    }

    private fun kept(context: Context): Language? {
        val language = settings(context).getString(LANGUAGE, null) ?: return null
        return Language.entries.find { it.locale.language == language }
    }

    private fun forget(context: Context) = settings(context).edit().remove(LANGUAGE).apply()

    private fun plain(language: Language) = Locale.forLanguageTag(language.locale.stripExtensions().toLanguageTag())

    private fun settings(context: Context): SharedPreferences =
        context.getSharedPreferences("obhijatra.language", Context.MODE_PRIVATE)
}

/**
 * This context in the app's language, for wording, numbers and dates alike. An activity needs it in
 * `attachBaseContext`; so does whatever makes notifications from the application's context:
 *
 *     override fun attachBaseContext(base: Context) = super.attachBaseContext(base.inAppLanguage())
 */
fun Context.inAppLanguage(): Context {
    val language = LanguageChoice.chosen(this) ?: Language.firstOf(resources.configuration.locales) ?: Language.ENGLISH
    val locale = if (language == Language.BANGLA && !LanguageChoice.banglaDigits(this)) {
        BN_BD_PLAIN_DIGITS
    } else {
        language.locale
    }
    // Only the language is set; the rest of an empty configuration follows the phone.
    return createConfigurationContext(Configuration().apply { setLocales(LocaleList(locale)) })
}

/** The language that resources with this configuration are shown in, as one of the three that are formatted. */
internal fun shownLocale(configuration: Configuration): Locale {
    val locale = configuration.locales[0]
    return when {
        locale.language != BN_BD.language -> EN_GB
        locale.getUnicodeLocaleType("nu") == "latn" -> BN_BD_PLAIN_DIGITS
        else -> BN_BD
    }
}
