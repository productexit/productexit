package com.productexit.app.core

import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable

/** `GET /api/v1/settings`: what the marketplace charges and allows. */
@Serializable
data class PublicSettings(
    val minInspectionDays: Int = 7,
    val supportedCurrencies: List<String> = emptyList(),
    val freeSavedSearchLimit: Int? = null,
    val freeWatchlistLimit: Int? = null,
    val earlyAccessHours: Int? = null,
    /** Null from a server that has no listing types. */
    val channelListingsEnabled: Boolean? = null,
    val turnstileSiteKey: String? = null,
    /** Who pays Escrow.com's own fee: `buyer`, `seller` or `split`. */
    val escrowFeePayer: String? = null,
)

/** Reads the settings once, and again after ten minutes. */
class SettingsRepository(private val api: ApiClient, private val clock: () -> Long) {
    private val lock = Mutex()
    private var cached: PublicSettings? = null
    private var readAt = 0L

    /** @param fresh ask the server even if the last answer is recent. */
    suspend fun get(fresh: Boolean = false): PublicSettings = lock.withLock {
        cached?.takeIf { !fresh && clock() - readAt < KEEP_MS } ?: api.get<PublicSettings>("/api/v1/settings", access = Access.Public).also {
            cached = it
            readAt = clock()
        }
    }

    /** The bot check's public key, or null when the server has none. */
    suspend fun botCheckKey(): String? {
        val key = get().turnstileSiteKey?.takeIf { it.isNotEmpty() } ?: return null
        // It is written into a script, so nothing but the characters a key has.
        if (!key.matches(Regex("[A-Za-z0-9_-]+"))) throw ApiException.BadResponse()
        return key
    }

    private companion object {
        const val KEEP_MS = 10 * 60_000L
    }
}

/** The currency the person wants to see prices in, or null when they haven't chosen: Browse then asks for the phone's own. The account area writes it. */
class DisplayCurrency {
    private val _code = MutableStateFlow<String?>(null)
    val code: StateFlow<String?> = _code.asStateFlow()

    fun set(code: String?) {
        _code.value = code?.takeIf { it.isNotBlank() }
    }
}
