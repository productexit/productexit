package com.productexit.app.feature.offers

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.OfferThreadRoute
import com.productexit.app.ui.OffersRoute

class OffersModule(val core: Core)

fun NavGraphBuilder.offersGraph(module: OffersModule) {
    composable<OffersRoute> { Stub("OffersRoute") }
    composable<OfferThreadRoute> { Stub("OfferThreadRoute") }
}
