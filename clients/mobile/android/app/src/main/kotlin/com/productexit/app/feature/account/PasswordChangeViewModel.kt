package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.feature.auth.passwordProblem
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.launch

/** In the order they appear. */
enum class PasswordField { Current, New, Repeated }

data class PasswordChangeState(
    val current: String = "",
    val new: String = "",
    val repeated: String = "",
    val problems: Map<PasswordField, String> = emptyMap(),
    val notice: String? = null,
    val busy: Boolean = false,
    val saved: Boolean = false,
    /** How many tries have failed. */
    val attempt: Int = 0,
) {
    val hasEntries get() = current.isNotEmpty() || new.isNotEmpty() || repeated.isNotEmpty()
    val firstProblem get() = PasswordField.entries.firstOrNull { it in problems }

    override fun toString() = "PasswordChangeState" // it holds passwords
}

/** Changes the password of whoever is signed in. Nothing typed here outlives the screen. */
class PasswordChangeViewModel(private val account: AccountApi) : ViewModel() {
    var state by mutableStateOf(PasswordChangeState())
        private set

    /** A new password that was sent without a clear answer, so it may be the password now. */
    private var unconfirmed: String? = null

    fun setCurrent(value: String) {
        state = state.copy(current = value, saved = false, problems = state.problems - PasswordField.Current)
    }

    fun setNew(value: String) {
        state = state.copy(new = value, saved = false, problems = state.problems - PasswordField.New)
    }

    fun setRepeated(value: String) {
        state = state.copy(repeated = value, saved = false, problems = state.problems - PasswordField.Repeated)
    }

    fun submit() {
        if (state.busy) return
        val problems = check()
        state = state.copy(notice = null, saved = false, problems = problems)
        if (problems.isNotEmpty()) {
            state = state.copy(attempt = state.attempt + 1)
            return
        }
        val sent = state.new
        state = state.copy(busy = true)
        viewModelScope.launch {
            state = try {
                account.changePassword(state.current, sent)
                unconfirmed = null
                PasswordChangeState(saved = true, attempt = state.attempt)
            } catch (e: ApiException) {
                failed(e, sent).copy(busy = false, attempt = state.attempt + 1)
            }
        }
    }

    private fun check(): Map<PasswordField, String> = buildMap {
        if (state.current.isEmpty()) put(PasswordField.Current, "Enter your current password.")
        val weak = passwordProblem(state.new)
        when {
            weak != null -> put(PasswordField.New, weak)
            state.new == state.current -> put(PasswordField.New, "Choose a password that's different from your current one.")
            state.repeated != state.new -> put(PasswordField.Repeated, "The new passwords don't match.")
        }
    }

    private fun failed(e: ApiException, sent: String): PasswordChangeState {
        val message = e.userMessage()
        if (e is ApiException.PasswordChangeUnconfirmed) {
            unconfirmed = sent
            return state.copy(notice = message)
        }
        return when (e.code) {
            // The rest of the server's rules are checked here, before sending.
            ErrorCode.VALIDATION_FAILED -> {
                val hint = " If you typed your old one, your earlier try worked, and the new password is already in use."
                state.copy(problems = mapOf(PasswordField.Current to if (unconfirmed == sent) message + hint else message))
            }
            "PASSWORD_BREACHED" -> state.copy(problems = mapOf(PasswordField.New to message))
            ErrorCode.CONFLICT, ErrorCode.MFA_STEP_UP_REQUIRED -> state.copy(notice = message)
            else -> state.copy(
                notice = if (unconfirmed == null) "Your password hasn't changed. $message"
                else "$message Your earlier try may still have changed your password.",
            )
        }
    }
}
