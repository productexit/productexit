package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.common.userMessage
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/** In the order they appear. */
enum class DeleteField { Password, Confirmation }

data class DeleteAccountState(
    val password: String = "",
    val confirmation: String = "",
    val problems: Map<DeleteField, String> = emptyMap(),
    val notice: String? = null,
    /** What they must finish first, in the server's words. */
    val blockers: String? = null,
    val busy: Boolean = false,
    /** How many tries have failed. */
    val attempt: Int = 0,
) {
    val firstProblem get() = DeleteField.entries.firstOrNull { it in problems }

    override fun toString() = "DeleteAccountState" // it holds a password
}

/**
 * Deletes the account: at once for the person, who is signed out everywhere, and for good after 14 days.
 *
 * @param farewell what they read once they are signed out: until when they can change their mind.
 * @param scope the app's, on the main thread: what happened must be told even if the screen has gone.
 */
class DeleteAccountViewModel(
    private val account: AccountApi,
    private val session: SessionRepository,
    private val farewell: MutableStateFlow<String?>,
    private val scope: CoroutineScope,
) : ViewModel() {
    var state by mutableStateOf(DeleteAccountState())
        private set

    /** An earlier try got no answer, so the account may be set to be deleted. */
    private var isUnconfirmed = false

    fun setPassword(value: String) {
        state = state.copy(password = value, problems = state.problems - DeleteField.Password)
    }

    fun setConfirmation(value: String) {
        state = state.copy(confirmation = value, problems = state.problems - DeleteField.Confirmation)
    }

    fun submit() {
        if (state.busy || account.user == null) return
        val typed = state.confirmation.trim()
        val problems = buildMap {
            if (state.password.isEmpty()) put(DeleteField.Password, "Enter your password.")
            if (typed != WORD) put(DeleteField.Confirmation, "Type $WORD in capital letters.")
        }
        state = state.copy(notice = null, blockers = null, problems = problems)
        if (problems.isNotEmpty()) {
            state = state.copy(attempt = state.attempt + 1)
            return
        }
        state = state.copy(busy = true)
        scope.launch {
            try {
                val date = account.delete(state.password, typed)
                state = DeleteAccountState(busy = true)
                if (account.user != null) session.signOut()
                sayFarewell(scheduledMessage(date))
                state = DeleteAccountState()
            } catch (e: ApiException) {
                failed(e)
            }
        }
    }

    private fun failed(e: ApiException) {
        if (e.mayHaveWorked) isUnconfirmed = true
        // This screen has gone. Where they sign in is where they need to know it.
        if (isUnconfirmed) sayFarewell(UNCONFIRMED)
        val message = e.userMessage()
        val next = state.copy(busy = false, attempt = state.attempt + 1)
        state = when {
            e.code == "ACCOUNT_DELETE_BLOCKED" -> next.copy(blockers = message)
            e.code == ErrorCode.VALIDATION_FAILED -> next.copy(problems = mapOf(DeleteField.Password to message)) // the word is right
            e.mayHaveWorked -> next.copy(notice = UNCONFIRMED)
            else -> next.copy(notice = message)
        }
    }

    /** Only when nobody is signed in: it isn't the next person's. */
    private fun sayFarewell(text: String) {
        if (session.state.value !is SessionState.SignedIn) farewell.value = text
    }

    companion object {
        /** What they type to show they mean it. The server asks for the same. */
        const val WORD = "DELETE"

        internal const val UNCONFIRMED = "We didn't get an answer, so your account may already be set to be deleted. " +
            "Check your email: we send you the date when it is. If you've been signed out, signing in cancels the deletion."

        internal fun scheduledMessage(date: Instant, zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()): String {
            val time = DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale).format(date.atZone(zone))
            return "Your account will be deleted on ${formatDay(date, zone, locale)} at $time. " +
                "We've signed you out. Sign in before then to keep it."
        }
    }
}
