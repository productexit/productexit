package com.productexit.app.feature.saved

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.browse.ListingFilter
import com.productexit.app.feature.common.Watches
import com.productexit.app.ui.BrowseRoute
import com.productexit.app.ui.Navigator
import com.productexit.app.ui.SavedRoute
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

class SavedModule(val core: Core) {
    /** Ends with the app. On the main thread, so a tap shows at once and nothing here needs a lock. */
    private val scope = CoroutineScope(core.scope.coroutineContext + Dispatchers.Main.immediate)
    private val me = { core.user?.id }

    val watchlist = Watchlist(scope, core.api, core.settings, core.clock, me)
    val watches: Watches get() = watchlist
    val searches = SavedSearches(scope, core.api, core.settings, me)
    val invitations = Invitations(scope, core.api, me)

    private var searchToOpen: ListingFilter? = null

    init {
        scope.launch {
            core.userId.collect {
                searchToOpen = null
                watchlist.personChanged()
                searches.personChanged()
                invitations.personChanged()
            }
        }
    }

    /** Runs a search in the Browse tab. */
    fun openInBrowse(filter: ListingFilter, navigator: Navigator) {
        searchToOpen = filter
        navigator.tab(BrowseRoute)
    }

    /** For Browse: the search it was opened for, once. */
    fun takeSearch(): ListingFilter? = searchToOpen.also { searchToOpen = null }
}

/** @param person who asked for it. A form of somebody else's never shows. */
@Serializable data class SaveSearchRoute(val person: String, val name: String, val filter: String)
@Serializable data class EditSearchRoute(val person: String, val search: String)

/** Opens the form that saves [filter] as a search, signing in first if need be. */
fun Navigator.saveSearch(core: Core, filter: ListingFilter, name: String) = requireSignIn {
    core.user?.let { go(SaveSearchRoute(it.id, name, WireJson.encodeToString(filter))) }
}

fun NavGraphBuilder.savedGraph(module: SavedModule) {
    composable<SavedRoute> { SavedScreen(module, it.toRoute<SavedRoute>().part) }
    composable<SaveSearchRoute> { entry ->
        val route = entry.toRoute<SaveSearchRoute>()
        SearchFormScreen(
            route.person,
            viewModel {
                val filter = WireJson.decodeFromString<ListingFilter>(route.filter)
                SearchFormViewModel(module.searches, route.person, route.name, AlertFrequency.Daily, filter, null, createSavedStateHandle())
            },
        )
    }
    composable<EditSearchRoute> { entry ->
        val route = entry.toRoute<EditSearchRoute>()
        SearchFormScreen(
            route.person,
            viewModel {
                val search = WireJson.decodeFromString<SavedSearch>(route.search)
                SearchFormViewModel(module.searches, route.person, search.name, search.alertFrequency, null, search, createSavedStateHandle())
            },
        )
    }
}
