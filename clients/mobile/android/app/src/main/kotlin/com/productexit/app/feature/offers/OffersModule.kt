package com.productexit.app.feature.offers

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.listings
import com.productexit.app.feature.listing.person
import com.productexit.app.ui.ListingRef
import com.productexit.app.ui.OfferThreadRoute
import com.productexit.app.ui.OffersRoute
import kotlinx.serialization.Serializable

/** @param share the seller's share token, for a listing that isn't public yet */
@Serializable data class OfferFormRoute(val listingId: String, val share: String? = null, val atAskingPrice: Boolean = false)
@Serializable data class BidRoute(val listingId: String, val share: String? = null)
@Serializable data class CounterRoute(val threadId: String)

class OffersModule(val core: Core)

fun NavGraphBuilder.offersGraph(module: OffersModule) {
    val core = module.core
    val api = OffersApi(core.api)
    val listings = core.listings()
    val person = core.session.state.person()
    composable<OffersRoute> { OffersScreen(viewModel { OffersViewModel(api, person) }) }
    composable<OfferThreadRoute> { entry ->
        val id = entry.toRoute<OfferThreadRoute>().threadId
        OfferThreadScreen(viewModel { OfferThreadViewModel(id, api, { core.settings.get().escrowFeePayer }, person) })
    }
    composable<OfferFormRoute> { entry ->
        val route = entry.toRoute<OfferFormRoute>()
        val model = viewModel {
            OfferFormViewModel(
                route.atAskingPrice, { listings.load(ListingRef(route.listingId, route.share)) }, api, person, Draft(createSavedStateHandle()),
            )
        }
        OfferFormScreen(model, route.atAskingPrice)
    }
    composable<BidRoute> { entry ->
        val route = entry.toRoute<BidRoute>()
        BidScreen(
            viewModel {
                BidViewModel({ listings.load(ListingRef(route.listingId, route.share)) }, listings::bid, person, Draft(createSavedStateHandle()))
            },
        )
    }
    composable<CounterRoute> { entry ->
        val id = entry.toRoute<CounterRoute>().threadId
        CounterScreen(viewModel { CounterViewModel(id, api, { core.settings.get() }, person, Draft(createSavedStateHandle())) })
    }
}
