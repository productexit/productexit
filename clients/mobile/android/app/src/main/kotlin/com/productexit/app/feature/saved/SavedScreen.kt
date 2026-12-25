package com.productexit.app.feature.saved

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SecondaryScrollableTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.browse.ListingFilter
import com.productexit.app.feature.browse.ListingGrid
import com.productexit.app.feature.browse.wide
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.ListingCard
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.TabScreen
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.common.rememberNow
import com.productexit.app.model.ListingSummary
import com.productexit.app.ui.BuyerProfileRoute
import com.productexit.app.ui.ListingRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.SavedPart
import java.time.Instant

/** What a listing's card can do, wherever it shows. */
class CardActions(
    val watched: Set<String>,
    val now: Instant,
    val open: (ListingSummary) -> Unit,
    val watch: (ListingSummary, Boolean) -> Unit,
)

/** Opens listings and works their hearts, saying why when one goes back. Signed out, a heart asks them to sign in first. */
@Composable
fun rememberCardActions(watchlist: Watchlist): CardActions {
    val navigator = LocalNavigator.current
    val watched by watchlist.ids.collectAsStateWithLifecycle()
    val problem by watchlist.problem.collectAsStateWithLifecycle()
    LifecycleEventEffect(Lifecycle.Event.ON_START) { watchlist.freshen() }
    problem?.let {
        AlertDialog(
            watchlist::clearProblem,
            title = { Text(it.title) },
            text = { Text(it.message) },
            confirmButton = { TextButton(watchlist::clearProblem) { Text("OK") } },
        )
    }
    return CardActions(
        watched, rememberNow(),
        open = { navigator.go(ListingRoute(it.id)) },
        watch = { listing, on -> navigator.requireSignIn { watchlist.tap(listing.id, on) } },
    )
}

/** What they follow: listings they watch, their saved searches, and invitations from sellers. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SavedScreen(module: SavedModule, first: SavedPart) {
    var part by rememberSaveable(first) { mutableStateOf(first) }
    TabScreen("Saved") { modifier ->
        SignedInOnly("Sign in to see the listings you watch, your saved searches and invitations from sellers.", modifier) {
            Column(modifier) {
                SecondaryScrollableTabRow(part.ordinal, edgePadding = 8.dp) {
                    SavedPart.entries.forEach { Tab(it == part, { part = it }, text = { Text(it.name) }) }
                }
                when (part) {
                    SavedPart.Watching -> Watching(module)
                    SavedPart.Searches -> Searches(module, it.id)
                    SavedPart.Invitations -> InvitationList(module)
                }
            }
        }
    }
}

/** An introduction, then a list with its loading, empty and error states. Pulling works in all of them. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun <T> SavedList(
    state: Loadable<List<T>>,
    errorTitle: String,
    onLoad: (Boolean) -> Unit,
    intro: @Composable () -> Unit,
    empty: @Composable () -> Unit,
    items: LazyGridScope.(List<T>) -> Unit,
) {
    val grid = rememberLazyGridState()
    val loaded = state as? Loadable.Loaded
    PullToRefreshBox(loaded?.refreshing == true, { onLoad(true) }, Modifier.fillMaxSize()) {
        ListingGrid(grid) {
            wide("intro", intro)
            loaded?.refreshError?.let { error -> wide("refresh-error") { InlineError("Couldn't refresh. $error", { onLoad(false) }) } }
            when (state) {
                Loadable.Loading -> wide("loading") { Loading(Modifier.fillMaxWidth().padding(48.dp)) }
                is Loadable.Failed -> wide("error") {
                    Message(errorTitle, state.message, Modifier.fillMaxWidth(), Action("Try again") { onLoad(false) })
                }
                is Loadable.Loaded -> if (state.value.isEmpty()) wide("empty", empty) else items(state.value)
            }
        }
    }
}

@Composable
private fun Intro(text: String) = Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant)

@Composable
private fun Watching(module: SavedModule) {
    val state by module.watchlist.state.collectAsStateWithLifecycle()
    val cards = rememberCardActions(module.watchlist)
    val navigator = LocalNavigator.current
    LifecycleEventEffect(Lifecycle.Event.ON_START) { module.watchlist.loadIfStale() }
    SavedList(
        state,
        "Couldn't load your watchlist",
        module.watchlist::load,
        intro = { Intro("We tell you when the price drops, an auction is ending, or a listing is under offer or sold.") },
        empty = {
            Message(
                "You're not watching anything yet",
                "Tap the heart on a listing to follow it here. To hear about listings that aren't up yet, save a search in Browse instead.",
                Modifier.fillMaxWidth(),
                Action("Browse listings") { module.openInBrowse(ListingFilter(), navigator) },
            )
        },
    ) { listings ->
        items(listings, key = { it.id }) { listing ->
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                listing.watchLabel?.let { Badge(it, if (listing.isGone) Tone.Neutral else Tone.Ink) }
                ListingCard(
                    listing, { cards.open(listing) }, Modifier.alpha(if (listing.isGone) 0.6f else 1f), cards.now,
                    watching = listing.id in cards.watched, onWatch = { cards.watch(listing, it) },
                )
            }
        }
    }
}

@Composable
private fun Searches(module: SavedModule, person: String) {
    val searches = module.searches
    val state by searches.searches.collectAsStateWithLifecycle()
    val work by searches.work.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val now = rememberNow()
    var deleting by rememberSaveable { mutableStateOf<String?>(null) }
    LifecycleEventEffect(Lifecycle.Event.ON_START) { searches.loadIfStale() }
    SavedList(
        state,
        "Couldn't load your saved searches",
        searches::load,
        intro = {
            val limit = work.limit?.let { " The free plan keeps $it with daily or weekly alerts." }.orEmpty()
            Intro("Save the filters you use in Browse and we'll email you when a new listing matches.$limit")
        },
        empty = {
            Message(
                "No saved searches yet",
                "Filter Browse by category, price or metrics, then choose “Save this search”. We'll email you when a new listing matches.",
                Modifier.fillMaxWidth(),
                Action("Go to Browse") { module.openInBrowse(ListingFilter(), navigator) },
            )
        },
    ) { list ->
        items(list, key = { it.id }) { search ->
            PeCard {
                Column(Modifier.semantics(mergeDescendants = true) {}) {
                    Text(search.name, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleMedium)
                    Text(search.alerts(now), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                search.pausedReason(work.limit)?.let { Banner(it, Modifier.padding(top = 10.dp), Tone.Amber) }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    val height = Modifier.heightIn(min = 48.dp)
                    TextButton({ module.openInBrowse(search.filter, navigator) }, height) {
                        Text("Open in Browse", Modifier.semantics { contentDescription = "Open ${search.name} in Browse" })
                    }
                    TextButton({ navigator.go(EditSearchRoute(person, WireJson.encodeToString(search))) }, height) {
                        Text("Edit", Modifier.semantics { contentDescription = "Edit ${search.name}" })
                    }
                    val busy = search.id in work.deleting
                    TextButton({ deleting = search.id }, height, enabled = !busy) {
                        Text(
                            if (busy) "Deleting" else "Delete",
                            Modifier.semantics { contentDescription = "${if (busy) "Deleting" else "Delete"} ${search.name}" },
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                }
                ErrorText(work.problems[search.id])
            }
        }
    }
    (state as? Loadable.Loaded)?.value?.firstOrNull { it.id == deleting }?.let { search ->
        ConfirmDialog(
            "Delete “${search.name}”?", "You'll stop getting emails about new listings that match it.", "Delete",
            onConfirm = {
                deleting = null
                searches.delete(search.id)
            },
            onDismiss = { deleting = null }, danger = true, dismiss = "Keep it",
        )
    }
}

@Composable
private fun InvitationList(module: SavedModule) {
    val invitations = module.invitations
    val state by invitations.invitations.collectAsStateWithLifecycle()
    val work by invitations.work.collectAsStateWithLifecycle()
    val cards = rememberCardActions(module.watchlist)
    val navigator = LocalNavigator.current
    LifecycleEventEffect(Lifecycle.Event.ON_START) { invitations.loadIfStale() }
    SavedList(
        state,
        "Couldn't load your invitations",
        invitations::load,
        intro = {
            Column {
                Intro("Sellers whose listings fit what you buy. Tell us when one isn't for you; sellers see only the totals.")
                work.invitable?.let { Text(it.text, Modifier.padding(top = 8.dp)) }
                TextButton({ navigator.go(BuyerProfileRoute) }, Modifier.heightIn(min = 48.dp)) {
                    Text(if (work.invitable == Invitable.TurnedOff) "Change what you buy or turn invitations on" else "Change what you buy or turn invitations off")
                }
            }
        },
        empty = {
            Message(
                "No invitations yet",
                "A complete buyer profile, with invitations turned on, helps sellers find you.",
                Modifier.fillMaxWidth(),
                Action("Open your buyer profile") { navigator.go(BuyerProfileRoute) },
            )
        },
    ) { list ->
        items(list, key = { it.id }) { invitation ->
            val listing = invitation.listing
            Column {
                ListingCard(
                    listing, { cards.open(listing) }, Modifier.alpha(if (invitation.isDeclined) 0.6f else 1f), cards.now,
                    watching = listing.id in cards.watched, onWatch = { cards.watch(listing, it) },
                )
                val declined = invitation.declinedText
                if (declined != null) {
                    Text(
                        declined,
                        Modifier.padding(top = 8.dp).semantics { liveRegion = LiveRegionMode.Polite },
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    DeclineMenu(listing.name, busy = invitation.id in work.declining) { invitations.decline(invitation.id, it) }
                    ErrorText(work.problems[invitation.id])
                }
            }
        }
    }
}

@Composable
private fun DeclineMenu(name: String, busy: Boolean, onDecline: (DeclineReason) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        TextButton({ open = true }, Modifier.heightIn(min = 48.dp), enabled = !busy) {
            Text(if (busy) "Sending" else "Not interested…", Modifier.semantics { contentDescription = if (busy) "Sending" else "Not interested in $name" })
        }
        DropdownMenu(open, { open = false }) {
            DeclineReason.choices.forEach { reason ->
                DropdownMenuItem({ Text(reason.label) }, {
                    open = false
                    onDecline(reason)
                })
            }
        }
    }
}
