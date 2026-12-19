package com.productexit.app.core.session

import com.productexit.app.core.net.ApiException
import java.io.File
import java.io.FileOutputStream
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

sealed interface StoredToken {
    data object None : StoredToken

    /** Something is stored, and it can never be read again. */
    data object Unreadable : StoredToken
    class Present(val value: String) : StoredToken
}

/** Where the refresh token lives between launches. */
interface RefreshTokenStore {
    /** Throws [ApiException.Storage] when the token can't be read right now but may be later. */
    suspend fun read(): StoredToken

    /** Returns once the token is safely on disk. Throws [ApiException.Storage], leaving the old one in place. */
    suspend fun write(token: String)

    /** Never throws. */
    suspend fun clear()
}

/** What can't be decrypted now can't be decrypted ever: a lost key, or damaged data. */
class UndecryptableException(cause: Throwable? = null) : Exception("The stored value can't be decrypted", cause)

interface TokenCipher {
    fun encrypt(plain: ByteArray): ByteArray

    /** Throws [UndecryptableException] when the data is lost for good; anything else may pass. */
    fun decrypt(sealed: ByteArray): ByteArray

    /** Makes everything encrypted so far unreadable. */
    fun destroyKey()
}

/** The token in one encrypted file. Keep [file] in a folder that isn't backed up. */
class EncryptedTokenStore(
    private val file: File,
    private val cipher: TokenCipher,
    private val io: CoroutineDispatcher = Dispatchers.IO,
) : RefreshTokenStore {
    private val temp = File(file.path + ".tmp")

    override suspend fun read(): StoredToken = withContext(io) {
        storage {
            if (!file.exists()) return@storage StoredToken.None
            try {
                StoredToken.Present(String(cipher.decrypt(file.readBytes()), Charsets.UTF_8))
            } catch (_: UndecryptableException) {
                StoredToken.Unreadable
            }
        }
    }

    override suspend fun write(token: String) = withContext(io) {
        storage {
            val sealed = cipher.encrypt(token.toByteArray(Charsets.UTF_8))
            FileOutputStream(temp).use {
                it.write(sealed)
                it.fd.sync()
            }
            // Swapped in whole: a crash leaves the old token or the new one, never half of one.
            Files.move(temp.toPath(), file.toPath(), StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING)
            Unit
        }
    }

    override suspend fun clear(): Unit = withContext(io) {
        temp.delete()
        if (!file.delete() && file.exists()) {
            // A token left behind would sign the person back in, so make it unreadable.
            try {
                cipher.destroyKey()
            } catch (_: Exception) {
                // Nothing more can be done.
            }
        }
    }

    private inline fun <T> storage(block: () -> T): T = try {
        block()
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        // The Keystore fails with checked and unchecked exceptions alike.
        throw ApiException.Storage()
    }
}
