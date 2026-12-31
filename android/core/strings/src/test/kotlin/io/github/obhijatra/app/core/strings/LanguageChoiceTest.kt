// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.app.Activity
import android.app.LocaleManager
import android.content.Context
import android.os.Build
import android.os.LocaleList
import androidx.test.core.app.ApplicationProvider
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.util.ReflectionHelpers

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB")
class LanguageChoiceTest {
    private val app = ApplicationProvider.getApplicationContext<Context>()
    private val version = Build.VERSION.SDK_INT

    /** An activity that speaks the app's language, as the app's own does. */
    class Speaking : Activity() {
        override fun attachBaseContext(base: Context) = super.attachBaseContext(base.inAppLanguage())
    }

    @After
    fun newestPhone() = phoneWith(version)

    @Test
    fun `without a choice the app follows the phone`() {
        assertNull(LanguageChoice.chosen(app))
        assertEquals("Save", app.inAppLanguage().words(R.string.common_save))
    }

    @Test
    @Config(qualifiers = "bn")
    fun `a phone in Bangla gets Bangla words and digits`() {
        val shown = app.inAppLanguage()
        assertEquals("১,২০০টি বাছাই করা হয়েছে", shown.words(R.string.common_selected, "n" to 1200))
        assertEquals(Language.BANGLA, LanguageChoice.shown(shown))
    }

    @Test
    fun `the first language of the phone that the app has is taken`() {
        val phone = app.resources.configuration.apply { setLocales(LocaleList.forLanguageTags("hi-IN,bn-IN,en-US")) }
        assertEquals("সংরক্ষণ করুন", app.createConfigurationContext(phone).inAppLanguage().words(R.string.common_save))
        phone.setLocales(LocaleList.forLanguageTags("hi-IN"))
        assertEquals("Save", app.createConfigurationContext(phone).inAppLanguage().words(R.string.common_save))
    }

    @Test
    fun `from Android 13 the system keeps the choice`() {
        val activity = Robolectric.buildActivity(Speaking::class.java).setup().get()
        LanguageChoice.choose(activity, Language.BANGLA)
        assertEquals("bn-BD", app.getSystemService(LocaleManager::class.java).applicationLocales.toLanguageTags())
        assertEquals(Language.BANGLA, LanguageChoice.chosen(app))
        LanguageChoice.choose(activity, null)
        assertNull(LanguageChoice.chosen(app))
    }

    @Test
    fun `before Android 13 the app keeps the choice and starts the activity again`() {
        phoneWith(Build.VERSION_CODES.Q)
        val controller = Robolectric.buildActivity(Speaking::class.java).setup()
        LanguageChoice.choose(controller.get(), Language.BANGLA)
        assertEquals("সংরক্ষণ করুন", controller.recreate().get().words(R.string.common_save))
        assertEquals(Language.BANGLA, LanguageChoice.chosen(app))

        phoneWith(version)
        assertEquals("moved to the system by an update", Language.BANGLA, LanguageChoice.chosen(app))
        assertEquals("bn-BD", app.getSystemService(LocaleManager::class.java).applicationLocales.toLanguageTags())
    }

    @Test
    @Config(qualifiers = "bn")
    fun `Bangla can be read with the digits 0 to 9`() {
        assertTrue(LanguageChoice.banglaDigits(app))
        LanguageChoice.chooseDigits(Robolectric.buildActivity(Speaking::class.java).setup().get(), bangla = false)
        val shown = app.inAppLanguage()
        assertEquals("1,200টি বাছাই করা হয়েছে", shown.words(R.string.common_selected, "n" to 1200))
        assertEquals("7টি খসড়া", shown.words(R.string.collect_drafts_count, "n" to 7))
        assertEquals("26/12/2026", shown.formats.digits("26/12/2026"))
    }

    private fun phoneWith(sdk: Int) = ReflectionHelpers.setStaticField(Build.VERSION::class.java, "SDK_INT", sdk)
}
