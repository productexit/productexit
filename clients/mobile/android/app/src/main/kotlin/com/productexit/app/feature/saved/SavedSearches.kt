package com.productexit.app.feature.saved

import com.productexit.app.core.SettingsRepository
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.net.segment
import com.productexit.app.core.net.status
import com.productexit.app.feature.browse.ListingFilter
import com.productexit.app.feature.browse.SavedSearchQuery
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import java.time.Duration
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/** How often a saved search emails new matches. */
@Serializable(with = AlertFrequencySerializer::class)
enum class AlertFrequency(override val wire: String, val label: String) : WireEnum {
    Instant("instant", "Instantly (Pro)"),
    Daily("daily", "Daily digest"),
    Weekly("weekly", "Weekly digest"),
    Off("off", "No alerts"),
    Unknown("", "");

    companion object {
        /** What can be chosen, in the website's order. */
        val choices = listOf(Instant, Daily, Weekly, Off)
    }
}

object AlertFrequencySerializer : WireEnumSerializer<AlertFrequency>("AlertFrequency", AlertFrequency.entries, AlertFrequency.Unknown)

@Serializable
data class SavedSearch(
    val id: String,
    val name: String,
    val query: SavedSearchQuery = SavedSearchQuery(),
    val alertFrequency: AlertFrequency = AlertFrequency.Unknown,
    @Serializable(with = InstantSerializer::class) val lastAlertedAt: Instant? = null,
    /** Over the free limit: kept, but sending no alerts. */
    val paused: Boolean = false,
) {
    /** What it stands for, to run in Browse. */
    val filter: ListingFilter get() = ListingFilter.fromSaved(query)

    /** @param limit how many saved searches the free plan alerts on, when it is known. */
    fun pausedReason(limit: Int?): String? {
        if (!paused) return null
        val over = if (limit == null) {
            "This search is over the free plan's limit"
        } else {
            "The free plan sends alerts for $limit saved ${searches(limit)}, and this one is over that"
        }
        return "Paused. $over, so it sends no alerts. Delete an older one to start it again."
    }

    /** "Daily digest · Last alert 3 days ago". */
    fun alerts(now: Instant): String =
        listOf(alertFrequency.label, lastAlertedAt?.let { "Last alert ${timeAgo(it, now)}" } ?: "No alerts sent yet")
            .filter { it.isNotEmpty() }.joinToString(" · ")
}

private fun searches(count: Int) = if (count == 1) "search" else "searches"

internal fun timeAgo(then: Instant, now: Instant): String {
    val minutes = Duration.between(then, now).toMinutes()
    val days = minutes / 1440
    fun ago(count: Long, unit: String) = if (count == 1L) "1 $unit ago" else "$count ${unit}s ago"
    return when {
        minutes < 1 -> "just now"
        minutes < 60 -> ago(minutes, "minute")
        days < 1 -> ago(minutes / 60, "hour")
        days == 1L -> "yesterday"
        days < 14 -> ago(days, "day")
        days < 60 -> ago(days / 7, "week")
        days < 730 -> ago(days / 30, "month")
        else -> ago(days / 365, "year")
    }
}

/** What goes on around the list of saved searches. */
data class SearchesWork(
    /** How many the free plan keeps, when it is known. */
    val limit: Int? = null,
    /** Searches being deleted. */
    val deleting: Set<String> = emptySet(),
    /** Why deleting each one failed. */
    val problems: Map<String, String> = emptyMap(),
)

/** What saving a search came to. */
sealed interface SaveResult {
    data class Saved(val search: SavedSearch) : SaveResult
    data class Refused(val name: String? = null, val frequency: String? = null, val notice: String? = null) : SaveResult
}

/** The signed-in person's saved searches. One for the whole app, so a search saved in Browse is in Saved. */
class SavedSearches(
    private val scope: CoroutineScope,
    private val api: ApiClient,
    private val settings: SettingsRepository,
    private val me: () -> String?,
) {
    private val list = PersonalList(scope, me, { api.get<Many>(PATH).searches })
    val searches: StateFlow<Loadable<List<SavedSearch>>> = list.state

    private val _work = MutableStateFlow(SearchesWork())

    val work: StateFlow<SearchesWork> = _work.asStateFlow()

    fun personChanged() {
        if (list.personChanged()) _work.update { SearchesWork(limit = it.limit) }
    }

    fun load(refreshing: Boolean = false) {
        personChanged()
        list.load(refreshing)
        scope.launch { limit() }
    }

    fun loadIfStale() {
        personChanged()
        list.loadIfStale()
        scope.launch { limit() }
    }

    /** The row goes once the server agrees. */
    fun delete(id: String) {
        personChanged()
        val owner = list.owner ?: return
        if (id in _work.value.deleting) return
        _work.update { it.copy(deleting = it.deleting + id, problems = it.problems - id) }
        scope.launch {
            var problem: String? = null
            try {
                api.call("DELETE", "$PATH/${segment(id)}")
            } catch (e: ApiException) {
                // Not found: already gone, from another device.
                if (e.status != 404) problem = e.userMessage()
                if (isStill(owner) && e.mayHaveWorked) {
                    list.changed()
                    list.load()
                }
            }
            if (!isStill(owner)) return@launch
            _work.update { it.copy(deleting = it.deleting - id, problems = if (problem == null) it.problems else it.problems + (id to problem)) }
            if (problem == null) {
                list.edit { all -> all.filter { it.id != id } }
                list.load() // The next one may have been paused.
            }
        }
    }

    /**
     * Saves a new search, or what changed of [editing].
     *
     * @param person who the form was opened for.
     */
    suspend fun save(person: String, name: String, frequency: AlertFrequency, filter: ListingFilter?, editing: SavedSearch?): SaveResult {
        val trimmed = name.trim()
        val max = ListingFilter.SAVED_NAME_MAX
        val nameProblem = when {
            trimmed.isEmpty() -> "Enter a name."
            trimmed.codePointCount(0, trimmed.length) > max -> "Use at most $max characters."
            else -> null
        }
        val frequencyProblem = if (frequency == AlertFrequency.Unknown) "Choose how often to be emailed." else null
        if (nameProblem != null || frequencyProblem != null) return SaveResult.Refused(nameProblem, frequencyProblem)
        if (me() != person) return SaveResult.Refused(notice = SIGN_IN_CHANGED)
        // In this scope, so that the list hears of it even when the form is gone.
        return scope.async { send(person, trimmed, frequency, filter, editing) }.await()
    }

    private suspend fun send(person: String, name: String, frequency: AlertFrequency, filter: ListingFilter?, editing: SavedSearch?): SaveResult {
        personChanged()
        try {
            val search = if (editing != null) {
                // Only what changed: the query stays exactly as the server has it.
                val change = Change(name.takeIf { it != editing.name }, frequency.takeIf { it != editing.alertFrequency })
                if (change.name == null && change.alertFrequency == null) return SaveResult.Saved(editing)
                api.patch<Change, One>("$PATH/${segment(editing.id)}", change).search
            } else {
                api.post<New, One>(PATH, New(name, (filter ?: ListingFilter()).toSaved(), frequency)).search
            }
            if (!isStill(person)) return SaveResult.Refused(notice = SIGN_IN_CHANGED)
            list.edit { all -> if (all.any { it.id == search.id }) all.map { if (it.id == search.id) search else it } else listOf(search) + all }
            return SaveResult.Saved(search)
        } catch (e: ApiException) {
            if (!isStill(person)) return SaveResult.Refused(notice = SIGN_IN_CHANGED)
            if (e.mayHaveWorked) {
                list.changed()
                list.load()
            }
            return refusal(e, frequency, isNew = editing == null)
        }
    }

    private suspend fun refusal(e: ApiException, frequency: AlertFrequency, isNew: Boolean): SaveResult.Refused {
        val message = e.userMessage()
        return when {
            // The server's own words offer an upgrade, which the app must not.
            e.code == ErrorCode.MEMBERSHIP_REQUIRED && frequency == AlertFrequency.Instant ->
                SaveResult.Refused(frequency = "$NEEDS_PRO Choose daily or weekly alerts.")
            e.code == ErrorCode.MEMBERSHIP_REQUIRED -> {
                val limit = limit()?.let { " The free plan keeps $it saved ${searches(it)}." }.orEmpty()
                SaveResult.Refused(notice = "$NEEDS_PRO$limit Delete one to save another.")
            }
            e.code == ErrorCode.VALIDATION_FAILED && message.startsWith("Name") -> SaveResult.Refused(name = message)
            e.code == ErrorCode.VALIDATION_FAILED && message.startsWith("Alerts") -> SaveResult.Refused(frequency = message)
            e.status == 404 && !isNew -> SaveResult.Refused(notice = "This search was deleted, perhaps on another device.")
            // Sending it again would save it twice.
            e.mayHaveWorked && isNew -> SaveResult.Refused(notice = "$message It may have been saved: look in Saved, under Searches, before you try again.")
            else -> SaveResult.Refused(notice = message)
        }
    }

    private suspend fun limit(): Int? = try {
        settings.get().freeSavedSearchLimit.also { limit -> _work.update { it.copy(limit = limit) } }
    } catch (_: ApiException) {
        _work.value.limit
    }

    private fun isStill(owner: String) = list.owner == owner && me() == owner

    @Serializable private class Many(val searches: List<SavedSearch>)
    @Serializable private class One(val search: SavedSearch)
    @Serializable private class New(val name: String, val query: SavedSearchQuery, val alertFrequency: AlertFrequency)
    @Serializable private class Change(val name: String? = null, val alertFrequency: AlertFrequency? = null)

    companion object {
        private const val PATH = "/api/v1/me/saved-searches"
        const val SIGN_IN_CHANGED = "Your sign-in changed. Close this and try again."
    }
}
