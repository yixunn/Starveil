package com.starveil.core.model

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AppVersionTest {
    private val digest = "0123456789abcdef".repeat(4)

    @Test
    fun `only versions with newer code and a complete sha256 can be offered`() {
        assertTrue(AppVersion(code = 7, sha256 = digest).isNewerThan(6))
        assertFalse(AppVersion(code = 7, sha256 = digest).isNewerThan(7))
        assertFalse(AppVersion(code = 7, sha256 = "").isNewerThan(6))
        assertFalse(AppVersion(code = 7, sha256 = "not-a-digest").isNewerThan(6))
    }
}
