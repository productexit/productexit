package com.productexit.app.feature.auth

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SignInResult
import com.productexit.app.feature.common.BotCheck
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

enum class SignInStep { Password, SecondFactor, Done }

data class SignInUiState(
    val step: SignInStep = SignInStep.Password,
    val useRecoveryCode: Boolean = false,
    val busy: Boolean = false,
    val error: String? = null,
)

/**
 * The two sign-in steps. Passwords and codes stay in memory: never in saved
 * instance state, which the system writes to disk.
 */
class SignInViewModel(private val session: SessionRepository, val botCheck: BotCheck? = null) : ViewModel() {
    private val _state = MutableStateFlow(SignInUiState())
    val state: StateFlow<SignInUiState> = _state.asStateFlow()

    private var mfaToken: String? = null

    fun submitPassword(email: String, password: String) {
        if (email.isBlank() || password.isEmpty()) {
            _state.update { it.copy(error = "Enter your email and password.") }
            return
        }
        if (_state.value.busy || botCheck?.allowsSubmit() == false) return
        // The password is sent exactly as typed: spaces can be part of it.
        attempt {
            try {
                session.signIn(email.trim(), password, botCheck?.token)
            } finally {
                botCheck?.reset() // a token works once
            }
        }
    }

    fun submitCode(value: String) {
        val token = mfaToken ?: return backToPassword()
        val recovery = _state.value.useRecoveryCode
        if (value.isBlank()) {
            _state.update { it.copy(error = if (recovery) "Enter a recovery code." else "Enter the six-digit code.") }
            return
        }
        val factor = if (recovery) {
            SecondFactor.RecoveryCode(value.trim())
        } else {
            SecondFactor.Code(value.filterNot(Char::isWhitespace))
        }
        attempt { session.signInWithSecondFactor(token, factor) }
    }

    fun loadBotCheck() {
        viewModelScope.launch { botCheck?.load() }
    }

    fun useRecoveryCode(use: Boolean) = _state.update { it.copy(useRecoveryCode = use, error = null) }

    fun backToPassword() {
        mfaToken = null
        _state.value = SignInUiState()
    }

    private fun attempt(call: suspend () -> SignInResult) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            try {
                when (val result = call()) {
                    SignInResult.SignedIn -> {
                        mfaToken = null
                        _state.value = SignInUiState(step = SignInStep.Done)
                    }
                    is SignInResult.NeedsSecondFactor -> {
                        mfaToken = result.mfaToken
                        _state.value = SignInUiState(step = SignInStep.SecondFactor)
                    }
                }
            } catch (e: ApiException) {
                if (e is ApiException.Http && e.code == ErrorCode.MFA_CHALLENGE_EXPIRED) backToPassword()
                _state.update { it.copy(busy = false, error = e.userMessage()) }
            }
        }
    }
}
