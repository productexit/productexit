package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.auth.length32
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.User
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/** In the order they appear. */
enum class ProfileField { FirstName, LastName, About, Expertise }

/** The server's rules for a name, which count code points. First what is wrong with the first name, then the last. */
internal fun nameProblems(first: String, last: String): Pair<String?, String?> {
    val firstProblem = if (first.isBlank()) "Enter your first name." else null
    val lastProblem = when {
        last.isBlank() -> "Enter your last name."
        "${first.trim()} ${last.trim()}".length32 > 80 -> "Use at most 80 characters for your first and last name together."
        else -> null
    }
    return firstProblem to lastProblem
}

@Serializable
data class ProfileForm(
    val firstName: String = "",
    val lastName: String = "",
    val about: String = "",
    val expertise: List<String> = emptyList(),
    /** What they are typing to add to [expertise]. */
    val qualification: String = "",
) {
    constructor(user: User) : this(user.firstName, user.lastName, user.about, user.expertise)
    constructor(sent: ProfileUpdate) : this(sent.firstName, sent.lastName, sent.about, sent.expertise)

    fun edited(saved: ProfileForm): Set<ProfileField> = buildSet {
        if (firstName.trim() != saved.firstName) add(ProfileField.FirstName)
        if (lastName.trim() != saved.lastName) add(ProfileField.LastName)
        if (about.trim() != saved.about) add(ProfileField.About)
        if (expertise != saved.expertise) add(ProfileField.Expertise)
    }
}

data class EditProfileState(
    val form: ProfileForm,
    /** What the server has, as far as this knows. */
    val original: ProfileForm,
    val problems: Map<ProfileField, String> = emptyMap(),
    val notice: String? = null,
    val busy: Boolean = false,
    /** What is on screen is what the server has, since the last save. */
    val saved: Boolean = false,
    /** How many saves have failed. */
    val attempt: Int = 0,
) {
    val edited: Set<ProfileField> get() = form.edited(original)
    val hasChanges: Boolean get() = edited.isNotEmpty() || form.qualification.isNotBlank()
    val firstProblem get() = ProfileField.entries.firstOrNull { it in problems }

    /** How much they have written, and how much helps. */
    val aboutHint: String get() {
        val count = form.about.trim().length32
        return if (count < 150) "$count of 150 characters recommended." else "$count characters. The most is 2,000."
    }
}

/**
 * What others see about the person: their name, a few words and their qualifications. The photo and the email address
 * are saved apart.
 */
class EditProfileViewModel(private val account: AccountApi, user: User, private val saved: SavedStateHandle) : ViewModel() {
    var state by mutableStateOf(
        EditProfileState(saved.read(FORM) ?: ProfileForm(user), saved.read(ORIGINAL) ?: ProfileForm(user)),
    )
        private set

    /** Picks up what they have since changed on the website. What they have begun to change here stays. */
    fun load() {
        viewModelScope.launch {
            val latest = account.refreshUser() ?: return@launch
            if (!state.busy) rebase(ProfileForm(latest), state.edited)
        }
    }

    fun setFirstName(value: String) = edit(ProfileField.FirstName) { copy(firstName = value) }
    fun setLastName(value: String) = edit(ProfileField.LastName) { copy(lastName = value) }
    fun setAbout(value: String) = edit(ProfileField.About) { copy(about = value) }
    fun setQualification(value: String) = edit(ProfileField.Expertise) { copy(qualification = value) }
    fun removeQualification(item: String) = edit(ProfileField.Expertise) { copy(expertise = expertise - item) }

    /** Adds what they typed to the list, or says why not. */
    fun addQualification() {
        val new = state.form.qualification.lines().filter { it.isNotBlank() }.joinToString(" ") { it.trim() }
        val list = state.form.expertise
        val problem = when {
            new.isEmpty() -> return setQualification("")
            new in list -> "That's already on your list."
            list.size >= MAX_EXPERTISE -> "You can list $MAX_EXPERTISE. Remove one to add another."
            new.length32 > 80 -> "Use at most 80 characters for each one."
            else -> return edit(ProfileField.Expertise) { copy(expertise = list + new, qualification = "") }
        }
        state = state.copy(problems = state.problems + (ProfileField.Expertise to problem))
    }

    fun save() {
        if (state.busy) return
        val (first, last) = nameProblems(state.form.firstName, state.form.lastName)
        val problems = buildMap {
            if (first != null) put(ProfileField.FirstName, first)
            if (last != null) put(ProfileField.LastName, last)
            if (state.form.about.trim().length32 > 2000) put(ProfileField.About, "Use at most 2,000 characters.")
        }
        state = state.copy(notice = null, saved = false, problems = problems)
        addQualification() // typed, but not added yet
        if (state.problems.isNotEmpty()) {
            state = state.copy(attempt = state.attempt + 1)
            return
        }
        state = state.copy(busy = true)
        viewModelScope.launch {
            val edited = state.edited
            val typed = state.form
            try {
                val sent = send(edited, typed)
                account.refreshUser()
                // What they typed while it was saving stays.
                rebase(ProfileForm(sent), keeping = state.form.edited(ProfileForm(sent)) intersect sinceTyped(typed))
                state = state.copy(busy = false, saved = !state.hasChanges)
            } catch (e: ApiException) {
                // The server doesn't say which words it means.
                val field = if (e.code == "OBJECTIONABLE_CONTENT") edited.singleOrNull() else null
                state = state.copy(
                    busy = false, attempt = state.attempt + 1, notice = if (field == null) e.userMessage() else null,
                    problems = if (field == null) state.problems else state.problems + (field to e.userMessage()),
                )
            }
        }
    }

    private fun sinceTyped(typed: ProfileForm) =
        state.form.edited(typed.copy(firstName = typed.firstName.trim(), lastName = typed.lastName.trim(), about = typed.about.trim()))

    private suspend fun send(edited: Set<ProfileField>, form: ProfileForm): ProfileUpdate {
        // What they didn't change goes back as the server has it, which may be newer than here.
        val update = ProfileUpdate.of(
            account.user(),
            firstName = form.firstName.takeIf { ProfileField.FirstName in edited },
            lastName = form.lastName.takeIf { ProfileField.LastName in edited },
            about = form.about.takeIf { ProfileField.About in edited },
            expertise = form.expertise.takeIf { ProfileField.Expertise in edited },
        )
        try {
            account.save(update)
        } catch (e: ApiException) {
            if (!e.mayHaveWorked) throw e
            val latest = account.refreshUser() ?: throw e
            if (ProfileUpdate.of(latest) != update) throw e
        }
        return update
    }

    /** Takes what the server has as the start. Fields in [keeping] stay as they are on screen. */
    private fun rebase(now: ProfileForm, keeping: Set<ProfileField>) {
        val form = state.form
        state = state.copy(
            original = now,
            form = form.copy(
                firstName = if (ProfileField.FirstName in keeping) form.firstName else now.firstName,
                lastName = if (ProfileField.LastName in keeping) form.lastName else now.lastName,
                about = if (ProfileField.About in keeping) form.about else now.about,
                expertise = if (ProfileField.Expertise in keeping) form.expertise else now.expertise,
            ),
        )
        remember()
    }

    private fun edit(field: ProfileField, change: ProfileForm.() -> ProfileForm) {
        val form = state.form.change()
        if (form == state.form) return
        state = state.copy(form = form, problems = state.problems - field, saved = false)
        remember()
    }

    private fun remember() {
        saved.write(FORM, state.form)
        saved.write(ORIGINAL, state.original)
    }

    companion object {
        const val MAX_EXPERTISE = 12
        private const val FORM = "form"
        private const val ORIGINAL = "original"
    }
}
