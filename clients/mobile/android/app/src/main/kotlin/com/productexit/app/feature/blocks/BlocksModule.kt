package com.productexit.app.feature.blocks

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.BlockedPeopleRoute
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.Blocks

class BlocksModule(val core: Core) {
    val blocks: Blocks = object : Blocks {
        override suspend fun isBlocked(userId: String) = false
        override suspend fun block(userId: String) = throw ApiException.SignedOut()
        override suspend fun unblock(userId: String) = throw ApiException.SignedOut()
    }
}

fun NavGraphBuilder.blocksGraph(module: BlocksModule) {
    composable<BlockedPeopleRoute> { Stub("BlockedPeopleRoute") }
}
