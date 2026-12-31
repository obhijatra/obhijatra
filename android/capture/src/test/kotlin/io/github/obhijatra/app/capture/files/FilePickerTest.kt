// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.files

import android.content.ActivityNotFoundException
import android.content.ContentProvider
import android.content.ContentValues
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.OpenableColumns
import androidx.activity.compose.LocalActivityResultRegistryOwner
import androidx.activity.result.ActivityResultRegistry
import androidx.activity.result.ActivityResultRegistryOwner
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContract
import androidx.activity.result.contract.ActivityResultContracts.OpenDocument
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.core.app.ActivityOptionsCompat
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.Samples
import io.github.obhijatra.app.capture.picture.PictureWish
import java.io.File
import java.io.FileNotFoundException
import java.io.InputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class FilePickerTest {
    @get:Rule
    val compose = createComposeRule()

    /** Stands for the phone's windows: notes what was asked for and answers with [answer]. */
    private class Windows : ActivityResultRegistry() {
        var asked: Any? = null
        var answer: Uri? = null
        var none = false

        override fun <I, O> onLaunch(
            requestCode: Int,
            contract: ActivityResultContract<I, O>,
            input: I,
            options: ActivityOptionsCompat?
        ) {
            if (none) throw ActivityNotFoundException()
            asked = when (contract) {
                is PickVisualMedia -> (input as PickVisualMediaRequest).mediaType
                is OpenDocument -> (input as Array<*>).toList()
                else -> contract
            }
            dispatchResult(requestCode, answer)
        }
    }

    /** Another app that keeps files. */
    class Shelf : ContentProvider() {
        class Item(
            val type: String?,
            val bytes: ByteArray?,
            val tellsSize: Boolean = true,
            /** Stands for a picture that the memory of the phone has no room for. */
            val isHuge: Boolean = false
        )

        val items = mutableMapOf<String, Item>()

        override fun onCreate() = true

        override fun getType(uri: Uri) = items[uri.lastPathSegment]?.type

        override fun query(
            uri: Uri,
            projection: Array<String>?,
            selection: String?,
            selectionArgs: Array<String>?,
            sortOrder: String?
        ): Cursor = MatrixCursor(arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE)).apply {
            val item = items.getValue(uri.lastPathSegment!!)
            addRow(arrayOf<Any?>(uri.lastPathSegment, if (item.tellsSize) item.bytes?.size else null))
        }

        override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
            if (items[uri.lastPathSegment]?.isHuge == true) throw OutOfMemoryError()
            val bytes = items[uri.lastPathSegment]?.bytes ?: throw FileNotFoundException()
            val file = File.createTempFile("shelf", null, context!!.cacheDir).apply { writeBytes(bytes) }
            return ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
        }

        override fun insert(uri: Uri, values: ContentValues?) = null

        override fun update(uri: Uri, values: ContentValues?, where: String?, args: Array<String>?) = 0

        override fun delete(uri: Uri, where: String?, args: Array<String>?) = 0
    }

    private val windows = Windows()
    private val shelf by lazy { Robolectric.setupContentProvider(Shelf::class.java, "shelf") }
    private val choices = mutableListOf<Choice>()
    private lateinit var picker: FilePicker

    private fun put(name: String, item: Shelf.Item) {
        shelf.items[name] = item
        windows.answer = Uri.parse("content://shelf/$name")
    }

    private fun choose(accept: String? = null, picture: PictureWish? = null, maxBytes: Long? = null) {
        val owner = object : ActivityResultRegistryOwner {
            override val activityResultRegistry = windows
        }
        compose.setContent {
            CompositionLocalProvider(LocalActivityResultRegistryOwner provides owner) {
                picker = rememberFilePicker(choices::add, accept, picture, maxBytes)
            }
        }
        compose.runOnIdle { picker.choose() }
        if (windows.answer != null) compose.waitUntil(5000) { choices.isNotEmpty() }
        compose.runOnIdle { assertFalse(picker.busy) }
    }

    private fun chosen(): CapturedFile = (choices.single() as Choice.Chosen).file

    private fun problem() = (choices.single() as Choice.Refused).problem

    @Test
    fun aDocumentComesAsItIs() {
        val bytes = ByteArray(3000) { it.toByte() }
        put("report.pdf", Shelf.Item("application/pdf", bytes))
        choose(".pdf", PictureWish(), maxBytes = 3000)
        assertEquals(listOf("application/pdf"), windows.asked)
        assertEquals("report.pdf", chosen().name)
        assertEquals("application/pdf", chosen().type)
        assertEquals(3000L, chosen().size)
        repeat(2) { assertArrayEquals(bytes, chosen().open().use(InputStream::readBytes)) }
    }

    @Test
    fun aPhotoIsCleanedAndMadeSmaller() {
        put("IMG_2.jpg", Shelf.Item("image/jpeg", Samples.telling(Samples.packed(2000, 1000))))
        choose("image/*", PictureWish(500))
        assertEquals(PickVisualMedia.ImageOnly, windows.asked)
        val picture = Samples.decoded(chosen())
        assertEquals(500 to 250, picture.width to picture.height)
        assertNull(Samples.exif(chosen()).getAttribute("GPSLatitude"))
    }

    @Test
    fun withoutAWishAPhotoStaysAsItIs() {
        val photo = Samples.telling(Samples.packed(600, 400))
        put("IMG_3.jpg", Shelf.Item("image/jpeg", photo))
        choose()
        assertEquals(listOf("*/*"), windows.asked)
        assertArrayEquals(photo, chosen().open().use(InputStream::readBytes))
    }

    @Test
    fun aFileThatDoesNotFitIsRefusedWithTheReason() {
        put("song.mp3", Shelf.Item("audio/mpeg", ByteArray(10)))
        choose(".pdf")
        assertEquals(FileProblem.WrongKind, problem())
    }

    @Test
    fun tooLargeEmptyAndUnreadableAreToldApart() {
        put("a.bin", Shelf.Item(null, ByteArray(11)))
        choose(maxBytes = 10)
        put("b.bin", Shelf.Item(null, ByteArray(0)))
        compose.runOnIdle { picker.choose() }
        compose.waitUntil(5000) { choices.size == 2 }
        val problems = choices.map { (it as Choice.Refused).problem }
        assertEquals(listOf(FileProblem.TooLarge, FileProblem.Empty), problems)
    }

    @Test
    fun aPictureNobodyCanReadIsRefused() {
        put("IMG_4.heic", Shelf.Item("image/heic", "not really".toByteArray()))
        choose("image/*", PictureWish())
        assertEquals(FileProblem.UnknownPicture, problem())
    }

    @Test
    fun aPhotoThatIsGoneIsRefused() {
        put("IMG_5.jpg", Shelf.Item("image/jpeg", null))
        choose("image/*", PictureWish())
        assertEquals(FileProblem.Unreadable, problem())
    }

    @Test
    fun aPhotoThatThePhoneHasNoRoomForIsRefusedAndTheAppLivesOn() {
        put("IMG_6.jpg", Shelf.Item("image/jpeg", ByteArray(1), isHuge = true))
        choose("image/*", PictureWish())
        assertEquals(FileProblem.TooLargeHere, problem())
    }

    @Test
    fun theKindIsTakenFromTheNameAndTheSizeMayBeUnknown() {
        put("table.csv", Shelf.Item(null, "a,b".toByteArray(), tellsSize = false))
        choose()
        assertEquals("text/csv", chosen().type.replace("comma-separated-values", "csv"))
        assertNull(chosen().size)
    }

    @Test
    fun choosingNothingSaysNothing() {
        choose()
        assertTrue(choices.isEmpty())
    }

    @Test
    fun aPhoneWithoutAWindowForFilesSaysSo() {
        windows.none = true
        choose()
        assertEquals(FileProblem.NoWindow, problem())
    }
}
