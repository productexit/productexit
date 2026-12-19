package com.productexit.app.core.session

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.GeneralSecurityException
import java.security.InvalidKeyException
import java.security.KeyStore
import java.security.ProviderException
import java.security.UnrecoverableKeyException
import javax.crypto.AEADBadTagException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * AES-256-GCM with a key that never leaves the Android Keystore. [context] is
 * authenticated with the data, so a token saved for one API host can't be read
 * by a build that talks to another.
 */
class KeystoreCipher(private val alias: String, context: String) : TokenCipher {
    private val aad = context.toByteArray(Charsets.UTF_8)

    override fun encrypt(plain: ByteArray): ByteArray = try {
        seal(plain)
    } catch (_: GeneralSecurityException) {
        sealWithNewKey(plain)
    } catch (_: ProviderException) {
        sealWithNewKey(plain)
    }

    override fun decrypt(sealed: ByteArray): ByteArray {
        if (sealed.size <= 1 + IV_BYTES || sealed[0] != VERSION) throw UndecryptableException()
        return try {
            val key = existingKey() ?: throw UndecryptableException()
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG_BITS, sealed, 1, IV_BYTES))
            cipher.updateAAD(aad)
            cipher.doFinal(sealed, 1 + IV_BYTES, sealed.size - 1 - IV_BYTES)
        } catch (e: AEADBadTagException) {
            throw UndecryptableException(e)
        } catch (e: UnrecoverableKeyException) {
            throw UndecryptableException(e)
        } catch (e: InvalidKeyException) {
            throw UndecryptableException(e)
        }
    }

    override fun destroyKey() = keyStore().deleteEntry(alias)

    private fun seal(plain: ByteArray): ByteArray {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, existingKey() ?: newKey())
        cipher.updateAAD(aad)
        val encrypted = cipher.doFinal(plain)
        check(cipher.iv.size == IV_BYTES)
        return byteArrayOf(VERSION) + cipher.iv + encrypted
    }

    /** A broken key protects nothing worth keeping: the new token replaces whatever it sealed. */
    private fun sealWithNewKey(plain: ByteArray): ByteArray {
        destroyKey()
        return seal(plain)
    }

    private fun keyStore() = KeyStore.getInstance(PROVIDER).apply { load(null) }

    private fun existingKey(): SecretKey? = keyStore().getKey(alias, null) as? SecretKey

    private fun newKey(): SecretKey = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, PROVIDER).run {
        init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        generateKey()
    }

    private companion object {
        const val PROVIDER = "AndroidKeyStore"
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val VERSION: Byte = 1
        const val IV_BYTES = 12
        const val TAG_BITS = 128
    }
}
