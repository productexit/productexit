package com.productexit.app.feature.auth

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.Signup
import com.productexit.app.feature.account.LegalSummary
import com.productexit.app.feature.common.BotCheck
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.ui.LegalKind
import kotlinx.coroutines.launch

/** In the order they appear. */
enum class SignUpField { DisplayName, Email, Password, Country, Eligibility, Agreement }

/** What is in force, which the server must be told they agreed to. Null when it has none. */
class SignUpDocuments(val terms: LegalSummary?, val privacy: LegalSummary?)

data class SignUpUiState(
    val displayName: String = "",
    /** Shared with the other sign-in pages. */
    val email: String = "",
    val password: String = "",
    /** Starts empty: the sanctions check relies on it, so they must choose it. */
    val country: Country? = null,
    val eligible: Boolean = false,
    /** To the versions in [documents], and no others. */
    val agreed: Boolean = false,
    /** What to fix, next to each field. Empty until they submit; each goes when its field changes. */
    val problems: Map<SignUpField, String> = emptyMap(),
    /** What went wrong with the whole thing. */
    val notice: String? = null,
    /** They have, or may have, an account with this email. */
    val suggestsSignIn: Boolean = false,
    val busy: Boolean = false,
    val documents: Loadable<SignUpDocuments> = Loadable.Loading,
    val reloading: Boolean = false,
    /** What came of trying again while signup is closed, when it still is. */
    val reloadNotice: String? = null,
    /** How many tries have failed. */
    val attempt: Int = 0,
) {
    val firstProblem get() = SignUpField.entries.firstOrNull { it in problems }

    /** The server has no Terms or no Privacy Policy in force, so it refuses every signup. */
    val isClosed get() = (documents as? Loadable.Loaded)?.value?.let { it.terms == null || it.privacy == null } ?: false

    /** Worth not losing to a stray Back. */
    val hasEntries get() = displayName.isNotEmpty() || password.isNotEmpty()
}

/** The signup form. What isn't secret outlives the process; the password and the agreement don't. */
class SignUpViewModel(
    private val session: SessionRepository,
    val botCheck: BotCheck,
    private val saved: SavedStateHandle,
    private val currentDocuments: suspend () -> List<LegalSummary>,
) : ViewModel() {
    var state by mutableStateOf(
        SignUpUiState(
            displayName = saved[NAME] ?: "", email = saved[EMAIL] ?: "",
            country = Countries.named(saved[COUNTRY]), eligible = saved[ELIGIBLE] ?: false,
        ),
    )
        private set

    /** An address that was sent without a clear answer, so it may have an account now. */
    private var unconfirmedEmail: String? = null
    private var isLoading = false

    fun setDisplayName(value: String) {
        saved[NAME] = value
        state = state.copy(displayName = value).without(SignUpField.DisplayName)
    }

    fun setEmail(value: String) {
        if (value == state.email) return
        saved[EMAIL] = value
        state = state.copy(email = value, suggestsSignIn = false).without(SignUpField.Email)
    }

    fun setPassword(value: String) {
        state = state.copy(password = value).without(SignUpField.Password)
    }

    fun setCountry(value: Country) {
        saved[COUNTRY] = value.code
        state = state.copy(country = value).without(SignUpField.Country)
    }

    fun setEligible(value: Boolean) {
        saved[ELIGIBLE] = value
        state = state.copy(eligible = value).without(SignUpField.Eligibility)
    }

    fun setAgreed(value: Boolean) {
        state = state.copy(agreed = value).without(SignUpField.Agreement)
    }

    /** Call whenever the form appears: it loads only what is missing. */
    fun load() {
        if (state.documents is Loadable.Loaded || isLoading) return
        viewModelScope.launch { loadDocuments() }
    }

    /** For "Try again", when the documents didn't load or there were none. */
    fun reload() {
        if (state.reloading || isLoading) return
        state = state.copy(reloading = true, reloadNotice = null).without(SignUpField.Agreement)
        viewModelScope.launch {
            val error = loadDocuments()
            state = state.copy(
                reloading = false,
                reloadNotice = if (state.isClosed) error ?: "Nothing has changed yet. Try again later." else null,
            )
        }
    }

    fun loadBotCheck() {
        viewModelScope.launch { botCheck.load() }
    }

    /** Creates the account and signs in to it, or says why not. */
    fun submit() {
        if (state.busy) return
        state = state.copy(notice = null, suggestsSignIn = false, problems = check())
        val documents = (state.documents as? Loadable.Loaded)?.value
        val terms = documents?.terms
        val privacy = documents?.privacy
        val country = state.country
        if (state.problems.isNotEmpty() || country == null || terms == null || privacy == null || !botCheck.allowsSubmit()) {
            state = state.copy(attempt = state.attempt + 1)
            return
        }
        val email = EmailAddress.cleaned(state.email)
        val signup = Signup(
            displayName = state.displayName.trim(), email = email, password = state.password,
            acceptedTermsVersion = terms.version, acceptedPrivacyVersion = privacy.version,
            country = country.code, eligibilityAttested = state.eligible, turnstileToken = botCheck.token,
        )
        state = state.copy(busy = true)
        viewModelScope.launch {
            try {
                session.signUp(signup)
                state = state.copy(busy = false, password = "")
            } catch (e: ApiException) {
                show(e, email)
                state = state.copy(busy = false, attempt = state.attempt + 1)
            }
            botCheck.reset() // a token works once
        }
    }

    /** The server's own rules, which count code points. */
    private fun check(): Map<SignUpField, String> = buildMap {
        val name = state.displayName.trim()
        when {
            name.isEmpty() -> put(SignUpField.DisplayName, "Enter the name other people will see.")
            name.length32 > 80 -> put(SignUpField.DisplayName, "Use at most 80 characters.")
        }
        EmailAddress.problem(EmailAddress.cleaned(state.email))?.let { put(SignUpField.Email, it) }
        passwordProblem(state.password)?.let { put(SignUpField.Password, it) }
        if (state.country == null) put(SignUpField.Country, "Choose the country you live in.")
        if (!state.eligible) put(SignUpField.Eligibility, "Confirm this to create an account.")
        when (val documents = state.documents) {
            Loadable.Loading -> put(SignUpField.Agreement, "The Terms are still loading. Try again in a moment.")
            is Loadable.Failed ->
                put(SignUpField.Agreement, "The Terms couldn't load, so you can't agree to them yet. ${documents.message}")
            is Loadable.Loaded ->
                if (!state.agreed) put(SignUpField.Agreement, "Agree to the Terms and Privacy Policy to create an account.")
        }
    }

    private suspend fun show(error: ApiException, email: String) {
        val message = error.userMessage()
        when (error.code) {
            "TERMS_NOT_ACCEPTED" -> {
                // New ones took effect while the form was open. The old ones can't be agreed to meanwhile.
                state = state.copy(agreed = false, documents = Loadable.Loading)
                loadDocuments()
                val documents = state.documents
                when {
                    documents is Loadable.Failed -> problem(
                        SignUpField.Agreement,
                        "The Terms or Privacy Policy just changed, and the new version couldn't load. ${documents.message}",
                    )
                    state.isClosed -> state = state.copy(notice = CLOSED_TITLE) // the form has gone
                    else -> problem(
                        SignUpField.Agreement,
                        "The Terms or Privacy Policy just changed. Read the new version, then agree to it.",
                    )
                }
            }
            ErrorCode.CONFLICT -> {
                val earlier = " Your earlier try may have created it: sign in with the password you chose."
                problem(SignUpField.Email, if (unconfirmedEmail == email) message + earlier else message)
                state = state.copy(suggestsSignIn = true)
            }
            "OBJECTIONABLE_CONTENT" -> problem(SignUpField.DisplayName, message) // the only text signup checks
            "PASSWORD_BREACHED" -> problem(SignUpField.Password, message)
            else -> {
                // With these two the server couldn't do its bot check, and created nothing.
                val isClear = !error.mayHaveWorked || error.code == "BAD_GATEWAY" || error.code == "UNAVAILABLE"
                if (isClear) {
                    state = state.copy(notice = message)
                } else {
                    unconfirmedEmail = email
                    state = state.copy(
                        suggestsSignIn = true,
                        notice = "We didn't get an answer, so your account may have been created. Try again. " +
                            "If it says the email is taken, sign in with the password you chose.",
                    )
                }
            }
        }
    }

    /** What went wrong, or null. What was there before stays. */
    private suspend fun loadDocuments(): String? {
        isLoading = true
        if (state.documents !is Loadable.Loaded) state = state.copy(documents = Loadable.Loading)
        try {
            val current = currentDocuments()
            val documents = SignUpDocuments(
                terms = current.firstOrNull { it.kind == LegalKind.Terms.wire },
                privacy = current.firstOrNull { it.kind == LegalKind.Privacy.wire },
            )
            state = state.copy(documents = Loadable.Loaded(documents)).without(SignUpField.Agreement) // it was about loading
            return null
        } catch (e: ApiException) {
            if (state.documents !is Loadable.Loaded) state = state.copy(documents = Loadable.Failed(e.userMessage()))
            return e.userMessage()
        } finally {
            isLoading = false
        }
    }

    private fun problem(field: SignUpField, text: String) {
        state = state.copy(problems = state.problems + (field to text))
    }

    private fun SignUpUiState.without(field: SignUpField) = copy(problems = problems - field)

    companion object {
        const val CLOSED_TITLE = "You can't create an account right now"
        private const val NAME = "displayName"
        private const val EMAIL = "email"
        private const val COUNTRY = "country"
        private const val ELIGIBLE = "eligible"
    }
}

/** The server's rules for a new password. */
internal fun passwordProblem(password: String): String? = when {
    password.length32 < 12 -> "Use at least 12 characters."
    password.length32 > 256 -> "Use at most 256 characters."
    else -> null
}
