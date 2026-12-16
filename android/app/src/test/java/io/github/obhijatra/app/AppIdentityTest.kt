package io.github.obhijatra.app

import org.junit.Assert.assertEquals
import org.junit.Test

/** Checks the build's identity: test builds must never use the real app's ID. */
class AppIdentityTest {
    @Test
    fun applicationIdMatchesBuildType() {
        val expected = if (BuildConfig.DEBUG) "io.github.obhijatra.app.debug" else "io.github.obhijatra.app"
        assertEquals(expected, BuildConfig.APPLICATION_ID)
    }
}
