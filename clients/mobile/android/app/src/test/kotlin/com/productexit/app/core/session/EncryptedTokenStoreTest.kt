package com.productexit.app.core.session

import com.productexit.app.core.net.ApiException
import java.io.File
import java.security.ProviderException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** The file handling. KeystoreCipher itself needs a device. */
class EncryptedTokenStoreTest {
    @get:Rule
    val folder = TemporaryFolder()

    private class FakeCipher : TokenCipher {
        var failure: Exception? = null
        override fun encrypt(plain: ByteArray): ByteArray = flip(plain)
        override fun decrypt(sealed: ByteArray): ByteArray = flip(sealed)
        override fun destroyKey() = Unit
        private fun flip(bytes: ByteArray): ByteArray {
            failure?.let { throw it }
            return ByteArray(bytes.size) { (bytes[it].toInt() xor 0x5a).toByte() }
        }
    }

    private val cipher = FakeCipher()
    private val file by lazy { File(folder.root, "session") }
    private val store by lazy { EncryptedTokenStore(file, cipher) }

    private suspend fun token() = (store.read() as? StoredToken.Present)?.value

    private suspend fun assertStorageFailure(block: suspend () -> Unit) {
        val e = runCatching { block() }.exceptionOrNull()
        assertTrue("$e", e is ApiException.Storage)
    }

    @Test
    fun `saves, replaces and clears, never in plain text`() = runBlocking {
        assertEquals(StoredToken.None, store.read())
        store.write("first")
        store.write("second")
        assertEquals("second", token())
        assertFalse(file.readText().contains("second"))
        assertEquals(listOf("session"), folder.root.list()?.toList())
        store.clear()
        assertEquals(StoredToken.None, store.read())
    }

    @Test
    fun `undecryptable is told apart from a passing failure`() = runBlocking {
        store.write("token")
        cipher.failure = UndecryptableException()
        assertEquals(StoredToken.Unreadable, store.read())
        cipher.failure = ProviderException("keystore busy")
        assertStorageFailure { store.read() }
        cipher.failure = null
        assertEquals("token", token())
    }

    @Test
    fun `a failed save keeps the old token`() = runBlocking {
        store.write("old")
        cipher.failure = ProviderException("keystore busy")
        assertStorageFailure { store.write("new") }
        cipher.failure = null
        assertEquals("old", token())
    }
}
