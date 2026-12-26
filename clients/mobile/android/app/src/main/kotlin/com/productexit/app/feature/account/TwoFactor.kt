package com.productexit.app.feature.account

import androidx.annotation.Keep
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.feature.common.userMessage
import java.time.Instant
import java.util.Base64
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable
data class TwoFactorStatus(
    val enabled: Boolean,
    @Serializable(with = InstantSerializer::class) val enabledAt: Instant? = null,
    val recoveryCodesLeft: Int = 0,
)

/** What an authenticator app needs to make codes for this account. A secret: only ever in memory. */
@Serializable
class TwoFactorKey(val secret: String, private val otpauthUrl: String = "", private val qrPngBase64: String = "") {
    /** Opens an authenticator app with the key in it. */
    val link: String? get() = otpauthUrl.takeIf { it.startsWith("otpauth:", ignoreCase = true) }

    /** A PNG, for another device's camera. */
    val qrCode: ByteArray? get() = try {
        Base64.getDecoder().decode(qrPngBase64).takeIf { it.isNotEmpty() }
    } catch (_: IllegalArgumentException) {
        null
    }

    /** In fours, for reading and typing. */
    val spacedSecret: String get() = secret.chunked(4).joinToString(" ")
}

/** Each signs in once without the authenticator app. A secret, and the server never shows them again. */
@Serializable
class RecoveryCodes(val recoveryCodes: List<String>) {
    /** For copying and sharing. */
    val text: String get() = "Product Exit recovery codes\n\n${recoveryCodes.joinToString("\n")}\n"
}

sealed interface TwoFactorStep {
    data object Start : TwoFactorStep
    class Key(val key: TwoFactorKey) : TwoFactorStep
    class Codes(val codes: RecoveryCodes) : TwoFactorStep

    /** It is on, but the recovery codes never arrived. They need new ones. */
    data object CodesLost : TwoFactorStep
}

class TwoFactorSetupState(
    val step: TwoFactorStep = TwoFactorStep.Start,
    /** Theirs, which getting a key takes. */
    val password: String = "",
    val code: String = "",
    /** What is wrong with the code. */
    val problem: String? = null,
    val notice: String? = null,
    val busy: Boolean = false,
    /** How many codes were refused. */
    val attempt: Int = 0,
) {
    fun copy(
        step: TwoFactorStep = this.step, password: String = this.password, code: String = this.code, problem: String? = this.problem,
        notice: String? = this.notice, busy: Boolean = this.busy, attempt: Int = this.attempt,
    ) = TwoFactorSetupState(step, password, code, problem, notice, busy, attempt)
}

/** Turns two-factor on: their password, a key for the authenticator app, a code from it, then the recovery codes. */
class TwoFactorSetupViewModel(private val account: AccountApi) : ViewModel() {
    var state by mutableStateOf(TwoFactorSetupState())
        private set

    fun setPassword(value: String) {
        state = state.copy(password = value, notice = null)
    }

    fun setCode(value: String) {
        state = state.copy(code = value, problem = null)
    }

    /** Gets a key. */
    fun start() {
        if (state.busy || state.step != TwoFactorStep.Start) return
        if (state.password.isEmpty()) {
            state = state.copy(notice = "Enter your password.")
            return
        }
        state = state.copy(busy = true, notice = null)
        viewModelScope.launch {
            state = try {
                state.copy(step = TwoFactorStep.Key(account.startTwoFactor(state.password)), password = "", busy = false)
            } catch (e: ApiException) {
                // On since an earlier try. If its codes were seen, new ones do no harm.
                if (e.code == ALREADY_ON) state.copy(step = TwoFactorStep.CodesLost, password = "", busy = false)
                else state.copy(notice = e.userMessage(), busy = false)
            }
        }
    }

    /** Sends the code, which turns two-factor on. */
    fun confirm() {
        if (state.busy || state.step !is TwoFactorStep.Key) return
        val digits = state.code.filterNot { it.isWhitespace() }
        if (digits.length != 6 || !digits.all { it.isDigit() }) {
            state = state.copy(
                problem = "Enter the 6-digit code from your authenticator app.", notice = null, attempt = state.attempt + 1,
            )
            return
        }
        state = state.copy(busy = true, problem = null, notice = null)
        viewModelScope.launch {
            val next = try {
                state.copy(step = TwoFactorStep.Codes(account.confirmTwoFactor(digits)))
            } catch (e: ApiException) {
                afterFailure(e)
            }
            state = next.copy(busy = false, code = if (next.step is TwoFactorStep.Key) next.code else "")
        }
    }

    private suspend fun afterFailure(e: ApiException): TwoFactorSetupState = when {
        e.code == ALREADY_ON -> state.copy(step = TwoFactorStep.CodesLost) // by an earlier try, whose answer was lost
        e.code == ErrorCode.MFA_INVALID_CODE || e.code == ErrorCode.VALIDATION_FAILED ->
            state.copy(problem = e.userMessage(), attempt = state.attempt + 1)
        e.mayHaveWorked -> try {
            if (account.twoFactor().enabled) state.copy(step = TwoFactorStep.CodesLost) else state.copy(notice = e.userMessage())
        } catch (_: ApiException) {
            state.copy(
                notice = "We didn't get an answer, so two-factor may be on, with recovery codes you haven't seen. " +
                    "Check your connection and try again before you leave.",
            )
        }
        else -> state.copy(notice = e.userMessage())
    }

    private companion object {
        const val ALREADY_ON = "MFA_ALREADY_ENABLED"
    }
}

/** What needs a fresh code once two-factor is on. */
@Keep // a route carries it
@Serializable
enum class TwoFactorChange { ReplaceCodes, TurnOff }

class TwoFactorChangeState(
    val busy: Boolean = false,
    val notice: String? = null,
    /** The new recovery codes, when it was those they asked for. */
    val codes: RecoveryCodes? = null,
    val done: Boolean = false,
)

class TwoFactorChangeViewModel(private val change: TwoFactorChange, private val account: AccountApi) : ViewModel() {
    var state by mutableStateOf(TwoFactorChangeState())
        private set
    var recovery by mutableStateOf(false)
        private set
    var code by mutableStateOf("")

    /** From the app's code to a recovery code, or back. */
    fun switchKind() {
        recovery = !recovery
        code = ""
        state = TwoFactorChangeState()
    }

    fun submit() {
        if (state.busy || state.done) return
        val typed = code.filterNot { it.isWhitespace() }
        if (typed.isEmpty() || (!recovery && (typed.length != 6 || !typed.all { it.isDigit() }))) {
            state = TwoFactorChangeState(
                notice = if (recovery) "Enter one of your recovery codes." else "Enter the 6-digit code from your authenticator app.",
            )
            return
        }
        val factor = if (recovery) SecondFactor.RecoveryCode(typed) else SecondFactor.Code(typed)
        state = TwoFactorChangeState(busy = true)
        viewModelScope.launch {
            state = try {
                when (change) {
                    TwoFactorChange.ReplaceCodes -> TwoFactorChangeState(codes = account.replaceRecoveryCodes(factor), done = true)
                    TwoFactorChange.TurnOff -> {
                        account.turnOffTwoFactor(factor)
                        TwoFactorChangeState(done = true)
                    }
                }
            } catch (e: ApiException) {
                afterFailure(e)
            }
            code = ""
        }
    }

    private suspend fun afterFailure(e: ApiException): TwoFactorChangeState {
        if (!e.mayHaveWorked) return TwoFactorChangeState(notice = e.userMessage())
        return when (change) {
            TwoFactorChange.ReplaceCodes -> TwoFactorChangeState(
                notice = "We didn't get an answer, so your recovery codes may have changed and the old ones stopped working. " +
                    "Make new ones now with the next code from your app.",
            )
            TwoFactorChange.TurnOff -> try {
                if (account.twoFactor().enabled) TwoFactorChangeState(notice = e.userMessage()) else TwoFactorChangeState(done = true)
            } catch (_: ApiException) {
                TwoFactorChangeState(notice = "We didn't get an answer, so two-factor may be off already. ${e.userMessage()}")
            }
        }
    }
}
