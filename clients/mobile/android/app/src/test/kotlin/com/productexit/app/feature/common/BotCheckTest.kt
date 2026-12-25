package com.productexit.app.feature.common

import com.productexit.app.core.net.ApiException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BotCheckTest {
    @Test
    fun `a server without one lets the form go`() = runBlocking {
        val check = BotCheck(BotCheckAction.Login) { null }
        assertFalse(check.allowsSubmit())
        check.load()
        assertTrue(check.allowsSubmit())
        assertNull(check.token)
    }

    @Test
    fun `a token is needed, and works once`() = runBlocking {
        val check = BotCheck(BotCheckAction.Login) { "key" }
        check.load()
        assertFalse(check.allowsSubmit())
        assertEquals("Complete the bot check, then try again.", check.state.value.problem)
        check.passed("t1")
        assertTrue(check.allowsSubmit() && check.token == "t1" && check.state.value.problem == null)
        check.reset()
        assertFalse(check.allowsSubmit())
        check.passed("t2")
        check.expired()
        assertFalse(check.allowsSubmit())
    }

    @Test
    fun `not finding out isn't the same as having none`() = runBlocking {
        var offline = true
        val check = BotCheck(BotCheckAction.Signup) { if (offline) throw ApiException.BadResponse() else null }
        check.load()
        assertFalse(check.allowsSubmit())
        offline = false
        check.load()
        assertTrue(check.allowsSubmit())
    }
}
