package com.productexit.app.feature.listing

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.ListingRoute
import com.productexit.app.feature.common.Blocks
import com.productexit.app.feature.common.Watches

class ListingModule(val core: Core, val watches: Watches, val blocks: Blocks)

fun NavGraphBuilder.listingGraph(module: ListingModule) {
    composable<ListingRoute> { Stub("ListingRoute") }
}
