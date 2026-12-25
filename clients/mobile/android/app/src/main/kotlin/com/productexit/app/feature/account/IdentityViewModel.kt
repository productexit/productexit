package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.code
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.KycStatus
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** On the row in Account. */
val KycStatus.label: String
    get() = when (this) {
        KycStatus.Unverified -> "Not verified"
        KycStatus.Pending -> "Being checked"
        KycStatus.Verified -> "Verified"
        KycStatus.Rejected -> "Try again"
        KycStatus.Unknown -> "Unknown"
    }

val KycStatus.canStart: Boolean get() = this == KycStatus.Unverified || this == KycStatus.Rejected

/** Has Stripe check who someone is, on Stripe's own page. The app sees only how it went. */
class IdentityViewModel(private val account: AccountApi, private val saved: SavedStateHandle) : ViewModel() {
    /** Stripe's page, to open now. It works once and is a secret: never store or print it. */
    var page by mutableStateOf<String?>(null)
        private set
    var busy by mutableStateOf(false)
        private set
    var notice by mutableStateOf<String?>(null)
        private set

    val status: KycStatus get() = account.user?.kycStatus ?: KycStatus.Unknown

    fun start() {
        if (busy) return
        busy = true
        notice = null
        viewModelScope.launch {
            try {
                val address = account.startIdentityCheck()
                when {
                    address == null -> account.refreshUser() // already checked, or being checked
                    Browser.isOn(address, listOf("stripe.com")) -> page = address
                    else -> notice = "Product Exit sent an address that isn't Stripe's, so it wasn't opened. " +
                        "Try again later, or contact support."
                }
            } catch (e: ApiException) {
                notice = if (e.code == "UNAVAILABLE") "Identity verification isn't available at the moment. Try again later, or contact support."
                else e.userMessage()
            } finally {
                busy = false
            }
        }
    }

    /** Stripe's page is over the app now. */
    fun opened() {
        page = null
        saved[AWAY] = true
    }

    /** The app is in front. If that is because they came back from Stripe, however it went, reads how. */
    fun resumed() {
        if (saved.get<Boolean>(AWAY) != true) return
        saved[AWAY] = false
        refresh()
    }

    /** For "Check now", and for coming back. */
    fun refresh() {
        if (busy) return
        busy = true
        viewModelScope.launch {
            read()
            busy = false
        }
    }

    /** Reads it again every 15 seconds while Stripe is checking. Run it while the screen shows. */
    suspend fun watch(sleep: suspend (Duration) -> Unit = { delay(it) }) {
        while (status == KycStatus.Pending) {
            sleep(15.seconds)
            if (!busy) read()
        }
    }

    private suspend fun read() {
        if (status != KycStatus.Verified) {
            notice = try {
                account.refreshIdentity()
                null
            } catch (e: ApiException) {
                "Couldn't check how it went. ${e.userMessage()}"
            }
        }
        account.refreshUser()
    }

    private companion object {
        const val AWAY = "away"
    }
}
