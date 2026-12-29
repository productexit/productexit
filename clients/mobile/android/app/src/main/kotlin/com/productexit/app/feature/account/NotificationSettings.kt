package com.productexit.app.feature.account

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.auth.foldedForSearch
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import java.time.ZoneId
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.serialization.Serializable

/** `/api/v1/me/settings`. Saving replaces them all, so every field is here with no default, or it would be left out. */
@Serializable
data class AccountSettings(
    val notifyOffers: Boolean,
    val notifyBids: Boolean,
    val notifyDeals: Boolean,
    val notifyMessages: Boolean,
    val notifyMarketing: Boolean,
    val notifyWatchlist: Boolean,
    val notifyReports: Boolean,
    val notifyDigest: Boolean,
    /** For the daily and weekly emails about saved searches. */
    val timezone: String,
    /** A currency code. Empty for each listing's own. */
    val displayCurrency: String,
)

/** The emails someone can turn off, as the website words them. */
enum class EmailKind(
    val title: String,
    val detail: String,
    val isOn: (AccountSettings) -> Boolean,
    val set: (AccountSettings, Boolean) -> AccountSettings,
) {
    Offers(
        "Offers", "When a buyer makes an offer on one of your listings.",
        { it.notifyOffers }, { settings, on -> settings.copy(notifyOffers = on) },
    ),
    Bids(
        "Bids", "When someone bids on one of your auctions.",
        { it.notifyBids }, { settings, on -> settings.copy(notifyBids = on) },
    ),
    Deals(
        "Deal progress", "Agreements to sign, funding, handover steps, inspection and completion.",
        { it.notifyDeals }, { settings, on -> settings.copy(notifyDeals = on) },
    ),
    Messages(
        "Messages", "One email when you have unread messages, about 10 minutes after the first. Skipped if you read them first.",
        { it.notifyMessages }, { settings, on -> settings.copy(notifyMessages = on) },
    ),
    Watchlist(
        "Watchlist and saved searches",
        "Changes to listings you watch (at most one email an hour) and new listings that match your saved searches.",
        { it.notifyWatchlist }, { settings, on -> settings.copy(notifyWatchlist = on) },
    ),
    Reports(
        "Listing reports and reminders", "On Mondays, how each published listing did: views, watchers, inquiries and offers, and a tip. Also one reminder if you leave a draft unfinished.",
        { it.notifyReports }, { settings, on -> settings.copy(notifyReports = on) },
    ),
    Digest(
        "Weekly digest", "On Mondays, the best new listings, recent sales and one guide.",
        { it.notifyDigest }, { settings, on -> settings.copy(notifyDigest = on) },
    ),
    Marketing(
        "Product updates", "News about new Product Exit features. Off unless you turn it on.",
        { it.notifyMarketing }, { settings, on -> settings.copy(notifyMarketing = on) },
    ),
}

data class NotificationSettingsState(
    /** With what they are changing just now. */
    val settings: Loadable<AccountSettings> = Loadable.Loading,
    /** What prices can be shown in. Empty when that couldn't load. */
    val currencies: List<String> = emptyList(),
    val saving: Boolean = false,
    val saved: Boolean = false,
    /** Why the last change went back. */
    val notice: String? = null,
) {
    val value: AccountSettings? get() = (settings as? Loadable.Loaded)?.value

    /** Such as "7 of 8 on". */
    val summary: String? get() = value?.let { now -> "${EmailKind.entries.count { it.isOn(now) }} of ${EmailKind.entries.size} on" }

    /** Null for each listing's own. */
    val displayCurrency: String? get() = value?.displayCurrency?.ifEmpty { null }
}

/**
 * The settings of whoever is signed in, for the whole app. Each change saves at once; one that can't be saved goes
 * back, so what is on screen is always what the server has. Call everything on one thread, the main one.
 */
class NotificationSettings(
    private val session: SessionRepository,
    private val api: ApiClient,
    private val currencies: suspend () -> List<String>,
) {
    private class Change(val apply: (AccountSettings) -> AccountSettings)

    private val _state = MutableStateFlow(NotificationSettingsState())
    val state: StateFlow<NotificationSettingsState> = _state.asStateFlow()

    private var userId: String? = null

    /** Whose change is on its way. The answer may come after they have gone. */
    private var savingId: String? = null

    /** What the server has, as far as this knows. */
    private var saved: AccountSettings? = null

    /** What they changed and the server doesn't have yet, by setting. */
    private var changes = mapOf<String, Change>()

    /** Goes up with every load and every save. An answer older than [settled], the newest on screen, is dropped. */
    private var latest = 0
    private var settled = 0

    /** Call when the person signed in changes. */
    suspend fun sessionChanged() {
        val now = (session.state.value as? SessionState.SignedIn)?.user?.id
        if (now == userId) return
        userId = now
        settle()
        saved = null
        changes = emptyMap()
        _state.value = NotificationSettingsState()
        if (now != null) load()
    }

    /** For a new visit: the last one's "Saved" and what went wrong are old news. */
    fun clearMessages() = _state.update { it.copy(saved = false, notice = null) }

    /** Reads them again. An email's unsubscribe link changes them too. */
    suspend fun load() {
        val id = userId ?: return
        if (_state.value.saving) return
        val mine = ++latest
        _state.update {
            when (val now = it.settings) {
                is Loadable.Failed -> it.copy(settings = Loadable.Loading)
                is Loadable.Loaded -> it.copy(settings = now.copy(refreshing = true))
                Loadable.Loading -> it
            }
        }
        try {
            val settings = AccountApi(session, api, id).settings()
            if (mine <= settled) return
            settled = mine
            saved = settings
            show()
        } catch (e: ApiException) {
            if (mine <= settled) return
            _state.update {
                it.copy(
                    settings = when (val now = it.settings) {
                        is Loadable.Loaded -> now.copy(refreshing = false, refreshError = e.userMessage())
                        else -> Loadable.Failed(e.userMessage())
                    },
                )
            }
            return
        }
        try {
            val all = currencies()
            if (id == userId) _state.update { it.copy(currencies = all) }
        } catch (_: ApiException) {
            // The one they have stays in the list.
        }
    }

    suspend fun set(kind: EmailKind, on: Boolean) = change(kind.name) { kind.set(it, on) }
    suspend fun setTimeZone(id: String) = change("timezone") { it.copy(timezone = id) }
    suspend fun setCurrency(code: String) = change("displayCurrency") { it.copy(displayCurrency = code) }

    private suspend fun change(setting: String, apply: (AccountSettings) -> AccountSettings) {
        val shown = _state.value.value ?: return
        if (apply(shown) == shown) return
        changes = changes + (setting to Change(apply))
        show()
        clearMessages()
        val id = userId ?: return
        if (_state.value.saving) return // the save in progress goes on to this one
        savingId = id
        _state.update { it.copy(saving = true) }
        try {
            while (id == userId && changes.isNotEmpty()) save(changes, id)
        } finally {
            if (savingId == id) savingId = null
            if (id == userId) _state.update { it.copy(saving = false) }
        }
    }

    /**
     * Saving replaces all ten, so it starts from what the server has at that moment: they may have changed another one
     * on the website or in an email since.
     */
    private suspend fun save(sent: Map<String, Change>, id: String) {
        val account = AccountApi(session, api, id)
        var answer: AccountSettings? = null
        var failure: ApiException? = null
        try {
            val now = account.settings()
            if (id != userId) return
            val wanted = applying(sent, now)
            answer = if (wanted == now) now else account.save(wanted)
        } catch (e: ApiException) {
            failure = e
            // It may have been saved, and only the answer lost.
            if (e.mayHaveWorked) {
                answer = try {
                    account.settings()
                } catch (_: ApiException) {
                    null
                }
            }
        }
        if (id != userId) return
        settle() // a load on its way may tell of before this
        if (answer != null) saved = answer
        changes = changes.filter { sent[it.key] !== it.value }
        show()
        val isMissing = failure != null && (answer == null || applying(sent, answer) != answer)
        _state.update {
            if (isMissing) {
                val what = if (sent.size == 1) "That change wasn't" else "Your last changes weren't"
                it.copy(saved = false, notice = "$what saved. ${failure.userMessage()}")
            } else {
                it.copy(saved = changes.isEmpty() && it.notice == null)
            }
        }
    }

    /** Drops the answers of every load on its way. */
    private fun settle() {
        settled = ++latest
    }

    private fun applying(changes: Map<String, Change>, settings: AccountSettings) =
        changes.values.fold(settings) { now, change -> change.apply(now) }

    private fun show() {
        val settings = saved ?: return
        _state.update { it.copy(settings = Loadable.Loaded(applying(changes, settings))) }
    }
}

/** A time zone as the server knows it, such as "America/Denver". */
data class TimeZoneChoice(val id: String) {
    val name: String get() = id.replace('_', ' ').replace("/", ", ")

    companion object {
        /** Java also knows aliases such as "US/Mountain" and "Etc/GMT+7", which nobody looks for. */
        private val regions = setOf(
            "Africa", "America", "Antarctica", "Arctic", "Asia", "Atlantic", "Australia", "Europe", "Indian", "Pacific",
        )

        val all: List<TimeZoneChoice> by lazy {
            val zones = ZoneId.getAvailableZoneIds().filter { it.substringBefore('/', "") in regions }.sorted()
            (listOf("UTC") + zones).map(::TimeZoneChoice)
        }

        /** Those with a word that starts with each word of [text]. */
        fun matching(text: String): List<TimeZoneChoice> {
            val wanted = words(text)
            return all.filter { zone ->
                val words = words(zone.name)
                wanted.all { word -> words.any { it.startsWith(word) } }
            }
        }

        private fun words(text: String) = foldedForSearch(text).split(' ', ',').filter { it.isNotEmpty() }
    }
}
