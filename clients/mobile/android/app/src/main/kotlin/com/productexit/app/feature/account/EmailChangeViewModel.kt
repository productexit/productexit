package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.code
import com.productexit.app.feature.auth.EmailAddress
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.User
import kotlinx.coroutines.launch

/** In the order they appear. */
enum class EmailChangeField { Email, FirstName, LastName, Password }

data class EmailChangeState(
    val email: String = "",
    val firstName: String = "",
    val lastName: String = "",
    val password: String = "",
    /** The account has no first and last name yet, and can't be saved without. */
    val needsName: Boolean = false,
    val problems: Map<EmailChangeField, String> = emptyMap(),
    val notice: String? = null,
    val busy: Boolean = false,
    /** The address changed, and an email is on its way to the new one. */
    val done: Boolean = false,
    /** How many tries have failed. */
    val attempt: Int = 0,
) {
    val firstProblem get() = EmailChangeField.entries.firstOrNull { it in problems }

    /** Worth asking about before it is lost. */
    val hasEntries get() = email.isNotBlank() || password.isNotEmpty()

    override fun toString() = "EmailChangeState" // it holds a password
}

/**
 * Corrects the account's email address, for someone whose confirmation can't arrive. The server saves the whole
 * profile at once, so a new account, which has only a display name, gives its name here too.
 *
 * @param user who opened the form, with the address they had then.
 */
class EmailChangeViewModel(private val account: AccountApi, private val user: User, private val saved: SavedStateHandle) : ViewModel() {
    var state by mutableStateOf(
        EmailChangeState(
            email = saved[EMAIL] ?: "", firstName = saved[FIRST] ?: user.firstName, lastName = saved[LAST] ?: user.lastName,
            needsName = lacksName(user),
        ),
    )
        private set

    fun setEmail(value: String) {
        saved[EMAIL] = value
        state = state.copy(email = value, problems = state.problems - EmailChangeField.Email)
    }

    fun setFirstName(value: String) {
        saved[FIRST] = value
        state = state.copy(firstName = value, problems = state.problems - EmailChangeField.FirstName)
    }

    fun setLastName(value: String) {
        saved[LAST] = value
        state = state.copy(lastName = value, problems = state.problems - EmailChangeField.LastName)
    }

    fun setPassword(value: String) {
        state = state.copy(password = value, problems = state.problems - EmailChangeField.Password)
    }

    /** Picks up a name they have since given on the website. */
    fun load() {
        if (!state.needsName) return
        viewModelScope.launch {
            val latest = account.refreshUser() ?: return@launch
            if (lacksName(latest) || state.busy || state.firstName.isNotEmpty() || state.lastName.isNotEmpty()) return@launch
            state = state.copy(firstName = latest.firstName, lastName = latest.lastName, needsName = false)
        }
    }

    fun submit() {
        if (state.busy || state.done) return
        val email = EmailAddress.cleaned(state.email)
        val current = account.user?.email ?: return
        // An earlier try worked, and its answer was lost.
        if (current != user.email && email.equals(current, ignoreCase = true)) return finish()
        val problems = check(email, current)
        state = state.copy(notice = null, problems = problems)
        if (problems.isNotEmpty()) {
            state = state.copy(attempt = state.attempt + 1)
            return
        }
        state = state.copy(busy = true)
        viewModelScope.launch {
            val typed = state
            try {
                // Everything that isn't asked here goes back as it is now.
                account.save(
                    ProfileUpdate.of(
                        account.user(), email = email, password = typed.password,
                        firstName = typed.firstName.takeIf { typed.needsName }, lastName = typed.lastName.takeIf { typed.needsName },
                    ),
                )
                account.refreshUser()
                finish()
            } catch (e: ApiException) {
                // The server changes the address before the rest of the profile, and an answer can be lost.
                account.refreshUser()
                if (account.user?.email.equals(email, ignoreCase = true)) finish() else show(e)
            }
        }
    }

    private fun finish() {
        state = state.copy(password = "", busy = false, done = true, problems = emptyMap(), notice = null)
    }

    private fun check(email: String, current: String): Map<EmailChangeField, String> = buildMap {
        val problem = EmailAddress.problem(email) ?: "This is already your address.".takeIf { email.equals(current, ignoreCase = true) }
        if (problem != null) put(EmailChangeField.Email, problem)
        if (state.needsName) {
            val (first, last) = nameProblems(state.firstName, state.lastName)
            if (first != null) put(EmailChangeField.FirstName, first)
            if (last != null) put(EmailChangeField.LastName, last)
        }
        if (state.password.isEmpty()) put(EmailChangeField.Password, "Enter your password.")
    }

    private fun show(e: ApiException) {
        val message = e.userMessage()
        val field = when {
            e.code == "EMAIL_TAKEN" -> EmailChangeField.Email
            e.code == "OBJECTIONABLE_CONTENT" && state.needsName -> EmailChangeField.FirstName
            else -> null
        }
        state = state.copy(
            busy = false, attempt = state.attempt + 1, notice = message.takeIf { field == null },
            problems = if (field == null) state.problems else state.problems + (field to message),
        )
    }

    private companion object {
        const val EMAIL = "email"
        const val FIRST = "firstName"
        const val LAST = "lastName"

        fun lacksName(user: User) = user.firstName.isEmpty() || user.lastName.isEmpty()
    }
}
