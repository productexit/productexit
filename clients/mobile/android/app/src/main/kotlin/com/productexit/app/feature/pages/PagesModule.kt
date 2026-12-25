package com.productexit.app.feature.pages

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.feature.blocks.BlocksRepository
import com.productexit.app.ui.GuideRoute
import com.productexit.app.ui.GuidesRoute
import com.productexit.app.ui.NewsletterRoute
import com.productexit.app.ui.ProfileRoute
import com.productexit.app.ui.SaleRoute
import com.productexit.app.ui.SoldRoute
import com.productexit.app.ui.StoryRoute
import com.productexit.app.ui.ValuationRoute

/** The public pages. All of them work signed out. */
class PagesModule(val core: Core, val blocks: BlocksRepository) {
    val profiles = ProfilesApi(core.api)
    val sold = SoldApi(core.api)
    val guides = GuidesApi(core.api)
}

fun NavGraphBuilder.pagesGraph(module: PagesModule) {
    val core = module.core
    composable<ProfileRoute> { entry ->
        val id = entry.toRoute<ProfileRoute>().userId
        ProfileScreen(viewModel { ProfileViewModel(id, module.profiles, module.blocks, core.session, createSavedStateHandle()) })
    }
    composable<SoldRoute> { SoldScreen(viewModel { SoldViewModel(module.sold) }) }
    composable<SaleRoute> { entry ->
        val id = entry.toRoute<SaleRoute>().id
        SaleScreen(viewModel { PageViewModel("This sale isn't public, or the link is wrong.") { module.sold.sale(id) } })
    }
    composable<StoryRoute> { entry ->
        val id = entry.toRoute<StoryRoute>().id
        StoryScreen(viewModel { PageViewModel("This story isn't public, or the link is wrong.") { module.sold.story(id) } })
    }
    composable<GuidesRoute> { GuidesScreen(viewModel { PageViewModel { module.guides.list() } }) }
    composable<GuideRoute> { entry ->
        val slug = entry.toRoute<GuideRoute>().slug
        GuideScreen(viewModel { PageViewModel("There's no guide at this address.") { module.guides.guide(slug) } })
    }
    composable<ValuationRoute> {
        ValuationScreen(viewModel { ValuationViewModel(core.api, core.session, createSavedStateHandle(), core.settings::botCheckKey) })
    }
    composable<NewsletterRoute> {
        NewsletterScreen(viewModel { NewsletterViewModel(core.api, core.session, createSavedStateHandle(), core.settings::botCheckKey) })
    }
}
