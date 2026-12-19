package com.productexit.app.feature.browse

import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.model.ListingPage

/** What Browse needs, so its tests can stand in for the network. */
fun interface ListingSource {
    suspend fun search(query: String, offset: Int): ListingPage
}

class ListingRepository(private val api: ApiClient) : ListingSource {
    override suspend fun search(query: String, offset: Int): ListingPage = api.get(
        "/api/v1/listings",
        query = buildList {
            if (query.isNotBlank()) add("q" to query.trim())
            add("limit" to PAGE_SIZE.toString())
            add("offset" to offset.toString())
        },
        // Signed-in Pro buyers also see early-access listings.
        access = Access.Public,
    )

    private companion object {
        const val PAGE_SIZE = 24
    }
}
