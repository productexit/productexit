package com.productexit.app.feature.blocks

import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.SubPage
import com.productexit.app.ui.BlockedPeopleRoute

class BlocksModule(val core: Core) {
    val blocks = BlocksRepository(core.api, core.session)
}

fun NavGraphBuilder.blocksGraph(module: BlocksModule) {
    composable<BlockedPeopleRoute> {
        SubPage("Blocked people") { modifier ->
            SignedInOnly("Sign in to see who you've blocked.", modifier) { user ->
                // One for each person who signs in while this is open.
                BlockedPeopleScreen(
                    viewModel(key = user.id) { BlockedPeopleViewModel(user.id, module.blocks, module.core.session) }, modifier,
                )
            }
        }
    }
}
