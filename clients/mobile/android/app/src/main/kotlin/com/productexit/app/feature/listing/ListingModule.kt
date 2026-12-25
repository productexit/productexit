package com.productexit.app.feature.listing

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Blocks
import com.productexit.app.feature.common.Watches
import com.productexit.app.ui.ListingRef
import com.productexit.app.ui.ListingRoute
import kotlinx.serialization.Serializable

/** @param share the seller's share token, for a listing that isn't public yet */
@Serializable data class NdaRoute(val listingId: String, val share: String? = null)
@Serializable data class SignedCopiesRoute(val listingId: String)
@Serializable data class DataRoomRoute(val listingId: String, val name: String)
@Serializable data class ReportRoute(val listingId: String)
@Serializable data class AskSellerRoute(val listingId: String, val name: String, val seller: String)

class ListingModule(val core: Core, val watches: Watches, val blocks: Blocks) {
    val api = core.listings()
    val visits = Visits()
}

/** Listings in the currency the person reads prices in. */
fun Core.listings() = ListingApi(api, { currency.code.value }, { settings.get().supportedCurrencies })

fun NavGraphBuilder.listingGraph(module: ListingModule) {
    val core = module.core
    val api = module.api
    val person = core.session.state.person()
    composable<ListingRoute> { entry ->
        val route = entry.toRoute<ListingRoute>()
        val model = viewModel {
            ListingViewModel(
                ListingRef(route.ref, route.share, route.src), api, module.watches, module.visits, person, core.currency.code, core.files::save,
            )
        }
        ListingScreen(model, route.share)
    }
    composable<NdaRoute> { entry ->
        val route = entry.toRoute<NdaRoute>()
        NdaScreen(
            viewModel {
                NdaViewModel(
                    route.listingId, api, { api.load(ListingRef(route.listingId, route.share)) }, core.files::save, person,
                    Draft(createSavedStateHandle()),
                )
            },
        )
    }
    composable<SignedCopiesRoute> { entry ->
        val id = entry.toRoute<SignedCopiesRoute>().listingId
        SignedCopiesScreen(viewModel { SignedCopiesViewModel(id, api, core.files::save, person) })
    }
    composable<DataRoomRoute> { entry ->
        val route = entry.toRoute<DataRoomRoute>()
        DataRoomScreen(
            viewModel { DataRoomViewModel(route.listingId, api, core.files::save, person, Draft(createSavedStateHandle())) }, route.name,
        )
    }
    composable<ReportRoute> { entry ->
        val id = entry.toRoute<ReportRoute>().listingId
        ReportScreen(viewModel { ReportViewModel(id, api, person, Draft(createSavedStateHandle())) })
    }
    composable<AskSellerRoute> { entry ->
        val route = entry.toRoute<AskSellerRoute>()
        AskSellerScreen(
            viewModel { AskSellerViewModel(route.listingId, api, person, Draft(createSavedStateHandle())) }, route.name, route.seller,
        )
    }
}
