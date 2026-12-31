package io.github.obhijatra.app

import org.junit.Assert.assertEquals
import org.junit.Test

/** Checks the build's identity: test builds must never use the real app's ID, nor the real app what is for tests. */
class AppIdentityTest {
    @Test
    fun applicationIdMatchesBuildType() {
        val expected = if (BuildConfig.DEBUG) "io.github.obhijatra.app.debug" else "io.github.obhijatra.app"
        assertEquals(expected, BuildConfig.APPLICATION_ID)
    }

    /** ManifestTest looks at the same rule where Android keeps it. */
    @Test
    fun onlyTestBuildsSpeakToThisPhoneWithoutEncryption() {
        assertEquals(BuildConfig.DEBUG, BuildConfig.SERVER_ON_THIS_PHONE)
    }
}
