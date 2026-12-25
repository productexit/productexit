package com.productexit.app.feature.browse

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.saved.SavedModule
import com.productexit.app.ui.BrowseRoute
import com.productexit.app.ui.CategoryRoute
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map

class BrowseModule(val core: Core, val saved: SavedModule) {
    val listings: ListingSource = ListingRepository(core.api, core.settings, chosenCurrency = { core.currency.code.value })

    /** Who is looking, once it is known: until the saved sign-in is read, a search would run twice. */
    val person: Flow<String?> =
        core.session.state.filter { it != SessionState.Restoring }.map { (it as? SessionState.SignedIn)?.user?.id }
}

fun NavGraphBuilder.browseGraph(module: BrowseModule) {
    composable<BrowseRoute> {
        BrowseScreen(
            viewModel { BrowseViewModel(module.listings, module.person, module.core.currency.code, createSavedStateHandle()) },
            module.saved,
        )
    }
    composable<CategoryRoute> { entry ->
        val slug = entry.toRoute<CategoryRoute>().category
        CategoryScreen(viewModel { CategoryViewModel(slug, module.listings, module.person, module.core.currency.code) }, module.saved)
    }
}
