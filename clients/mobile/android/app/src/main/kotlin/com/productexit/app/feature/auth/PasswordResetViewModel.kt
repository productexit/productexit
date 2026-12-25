package com.productexit.app.feature.auth

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

data class PasswordResetUiState(
    /** What is wrong with the address. */
    val problem: String? = null,
    /** Why it couldn't be sent. */
    val notice: String? = null,
    val busy: Boolean = false,
    /** The address the server accepted. */
    val sentTo: String? = null,
    val attempt: Int = 0,
)

/** Asks for a link to choose a new password. The answer is the same whether or not the address has an account. */
class PasswordResetViewModel(private val api: ApiClient) : ViewModel() {
    @Serializable private class Body(val email: String)

    private val _state = MutableStateFlow(PasswordResetUiState())
    val state: StateFlow<PasswordResetUiState> = _state.asStateFlow()

    fun send(typed: String) {
        if (_state.value.busy) return
        val email = EmailAddress.cleaned(typed)
        val problem = EmailAddress.problem(email)
        _state.update { it.copy(problem = problem, notice = null, busy = problem == null, attempt = it.attempt + 1) }
        if (problem != null) return
        viewModelScope.launch {
            try {
                api.call("POST", "/api/v1/auth/password-reset", Body(email), Access.Public)
                _state.value = PasswordResetUiState(sentTo = email)
            } catch (e: ApiException) {
                _state.update { it.copy(busy = false, notice = e.userMessage()) }
            }
        }
    }

    /** Back to the form, for another address or another email. */
    fun startAgain() {
        _state.value = PasswordResetUiState()
    }

    fun edited() = _state.update { it.copy(problem = null) }
}
