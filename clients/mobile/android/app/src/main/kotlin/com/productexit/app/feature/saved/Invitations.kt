package com.productexit.app.feature.saved

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.net.segment
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.ListingSummary
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/** Why a buyer isn't interested in a listing they were invited to, in the website's words and order. Sellers see only the totals. */
@Serializable(with = DeclineReasonSerializer::class)
enum class DeclineReason(override val wire: String, val label: String) : WireEnum {
    Price("price", "The price doesn’t work"),
    Category("category", "Not a market I buy in"),
    Revenue("revenue", "Revenue doesn’t fit"),
    Tech("tech", "The technology doesn’t fit"),
    NotBuying("not_buying", "I’m not buying right now"),
    Other("other", "Another reason"),
    Unknown("", "Another reason");

    companion object {
        val choices = entries - Unknown
    }
}

object DeclineReasonSerializer : WireEnumSerializer<DeclineReason>("DeclineReason", DeclineReason.entries, DeclineReason.Unknown)

/** A seller asked this buyer to look at their listing. */
@Serializable
data class Invitation(
    val id: String,
    @Serializable(with = InstantSerializer::class) val declinedAt: Instant? = null,
    val declineReason: DeclineReason? = null,
    val listing: ListingSummary,
) {
    val isDeclined: Boolean get() = declineReason != null || declinedAt != null

    /** "Not interested: the price doesn’t work." */
    val declinedText: String?
        get() {
            if (!isDeclined) return null
            val words = declineReason?.label ?: return "Not interested."
            return "Not interested: ${if (words.startsWith("I’")) words else words.replaceFirstChar { it.lowercase() }}."
        }
}

/** Whether sellers can find this buyer to invite them. */
enum class Invitable(val text: String) {
    Yes("Sellers whose listings fit your buyer profile can invite you."),
    TurnedOff("Invitations are off, so sellers can't invite you."),
    NoProfile("Sellers can't invite you until you save a buyer profile."),
}

data class InvitationsWork(
    /** Null while it isn't known. */
    val invitable: Invitable? = null,
    /** Invitations being declined. */
    val declining: Set<String> = emptySet(),
    /** Why declining each one failed, shown on it. */
    val problems: Map<String, String> = emptyMap(),
)

/** Listings sellers have invited the signed-in person to look at. */
class Invitations(private val scope: CoroutineScope, private val api: ApiClient, private val me: () -> String?) {
    private val list = PersonalList(scope, me, { api.get<Answer>(PATH).invitations })
    val invitations: StateFlow<Loadable<List<Invitation>>> = list.state

    private val _work = MutableStateFlow(InvitationsWork())
    val work: StateFlow<InvitationsWork> = _work.asStateFlow()

    fun personChanged() {
        if (list.personChanged()) _work.value = InvitationsWork()
    }

    fun load(refreshing: Boolean = false) {
        personChanged()
        list.load(refreshing)
        readInvitable()
    }

    fun loadIfStale() {
        personChanged()
        list.loadIfStale()
        readInvitable() // They may be back from changing it.
    }

    fun decline(id: String, reason: DeclineReason) {
        personChanged()
        val owner = list.owner ?: return
        if (id in _work.value.declining || list.value?.firstOrNull { it.id == id }?.isDeclined != false) return
        _work.update { it.copy(declining = it.declining + id, problems = it.problems - id) }
        scope.launch {
            var problem: String? = null
            try {
                api.call("POST", "$PATH/${segment(id)}/decline", Body(reason))
            } catch (e: ApiException) {
                problem = e.userMessage()
                if (isStill(owner) && e.mayHaveWorked) {
                    list.changed()
                    list.load()
                }
            }
            if (!isStill(owner)) return@launch
            _work.update { it.copy(declining = it.declining - id, problems = if (problem == null) it.problems else it.problems + (id to problem)) }
            if (problem == null) {
                list.edit { all -> all.map { if (it.id == id) it.copy(declinedAt = Instant.now(), declineReason = reason) else it } }
            }
        }
    }

    private fun readInvitable() {
        val owner = list.owner ?: return
        scope.launch {
            try {
                val profile = api.get<ProfileAnswer>("/api/v1/me/buyer-profile").profile
                if (!isStill(owner)) return@launch
                val now = when {
                    !profile.saved -> Invitable.NoProfile
                    !profile.openToInvitations -> Invitable.TurnedOff
                    else -> Invitable.Yes
                }
                _work.update { it.copy(invitable = now) }
            } catch (_: ApiException) {
                // The list says when something is wrong.
            }
        }
    }

    private fun isStill(owner: String) = list.owner == owner && me() == owner

    @Serializable private class Answer(val invitations: List<Invitation>)
    @Serializable private class Body(val reason: DeclineReason)
    @Serializable private class ProfileAnswer(val profile: Profile)
    @Serializable private class Profile(val saved: Boolean = true, val openToInvitations: Boolean = true)

    private companion object {
        const val PATH = "/api/v1/me/invitations"
    }
}
