package com.productexit.app.feature.browse

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.BrowseRoute
import com.productexit.app.ui.CategoryRoute
import com.productexit.app.feature.common.Watches

class BrowseModule(val core: Core, val watches: Watches)

fun NavGraphBuilder.browseGraph(module: BrowseModule) {
    composable<BrowseRoute> { Stub("BrowseRoute") }
    composable<CategoryRoute> { Stub("CategoryRoute") }
}
