// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Context
import android.os.Build
import androidx.core.content.edit
import io.github.obhijatra.app.core.network.OkHttpHttp
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.feature.formentry.Phone as PhoneInForms
import io.github.obhijatra.app.lock.AutoLockWatch
import io.github.obhijatra.app.sync.android.AndroidPhone
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceOptions
import io.github.obhijatra.app.sync.device.LastPerson
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.phone.Phone
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers

/**
 * What lives as long as the app does, one of each: the phone, who uses it, and what works on when a screen is left.
 *
 * @property scope ends only with the app.
 * @property senses the camera and the like, for the questions of a form.
 */
class AppGraph(
    val phone: Phone,
    val session: Session,
    val scope: CoroutineScope,
    val senses: PhoneInForms = PhoneInForms()
) {
    val device: Device get() = session.device

    /** As [scope], but on the main thread: for what a screen has begun and what must not stop when it is left. */
    val lasting = CoroutineScope(scope.coroutineContext + Dispatchers.Main.immediate)

    /** Reads files of the app when it is asked for the first time, so not on the main thread. */
    val engine: FormEngine by lazy(FormEngine::find)
    val autoLock = AutoLockWatch(session, phone, scope)
    private val caches = CopyOnWriteArrayList<() -> Unit>()

    /**
     * Calls [empty] when the phone is short of memory or nobody sees the app, until the result is closed. For pictures
     * that can be read again.
     */
    fun whenShortOfMemory(empty: () -> Unit): AutoCloseable {
        // A new object each time: the same function may be given twice.
        val cache: () -> Unit = { empty() }
        caches += cache
        return AutoCloseable { caches -= cache }
    }

    internal fun emptyCaches() = caches.forEach { it() }

    /** Also what was decrypted. With many records it takes a cheap phone a while to do that again. */
    internal fun saveMemory() {
        emptyCaches()
        session.now.value.working?.vault?.trim()
    }

    companion object {
        /** The real one. Asks the key store, the disk and the network, so it must not be made on the main thread. */
        fun onThisPhone(app: Context, scope: CoroutineScope): AppGraph {
            lateinit var phone: Phone
            // Without encryption only to this phone itself, and only in test builds: a server on the computer that the
            // phone or the emulator is connected to. network_security_config.xml says the same.
            val plain = if (BuildConfig.SERVER_ON_THIS_PHONE) setOf("localhost") else emptySet()
            phone = AndroidPhone(app, OkHttpHttp(plain) { phone.network.facts.value.id })
            val options = DeviceOptions(BuildConfig.VERSION_NAME, aboutThisPhone(), { languageCode(app) })
            return AppGraph(phone, Session(Device(phone, scope, options), scope, KeptLastPerson(app)), scope)
        }
    }
}

private fun aboutThisPhone(): AboutDevice {
    val maker = Build.MANUFACTURER.replaceFirstChar(Char::uppercaseChar)
    val model = Build.MODEL
    // Some makers put their name into the model as well.
    val name = if (model.startsWith(maker, ignoreCase = true)) model else "$maker $model"
    return AboutDevice("Android ${Build.VERSION.RELEASE}", name)
}

private fun languageCode(app: Context): String = when (LanguageChoice.shown(app.inAppLanguage())) {
    Language.ENGLISH -> "en"
    Language.BANGLA -> "bn"
}

/** Kept outside every store, because it is needed to ask the right person for their PIN. */
internal class KeptLastPerson(context: Context) : LastPerson {
    private val settings = context.getSharedPreferences("obhijatra.person", Context.MODE_PRIVATE)

    override var id: String?
        get() = settings.getString(ID, null)
        set(value) = settings.edit { putString(ID, value) }

    private companion object {
        const val ID = "last"
    }
}
