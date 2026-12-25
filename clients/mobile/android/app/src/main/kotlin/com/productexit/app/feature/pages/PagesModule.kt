package com.productexit.app.feature.pages

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.GuideRoute
import com.productexit.app.ui.GuidesRoute
import com.productexit.app.ui.NewsletterRoute
import com.productexit.app.ui.ProfileRoute
import com.productexit.app.ui.SaleRoute
import com.productexit.app.ui.SoldRoute
import com.productexit.app.ui.StoryRoute
import com.productexit.app.ui.ValuationRoute
import com.productexit.app.feature.common.Blocks

class PagesModule(val core: Core, val blocks: Blocks)

fun NavGraphBuilder.pagesGraph(module: PagesModule) {
    composable<ProfileRoute> { Stub("ProfileRoute") }
    composable<SoldRoute> { Stub("SoldRoute") }
    composable<SaleRoute> { Stub("SaleRoute") }
    composable<StoryRoute> { Stub("StoryRoute") }
    composable<GuidesRoute> { Stub("GuidesRoute") }
    composable<GuideRoute> { Stub("GuideRoute") }
    composable<ValuationRoute> { Stub("ValuationRoute") }
    composable<NewsletterRoute> { Stub("NewsletterRoute") }
}
