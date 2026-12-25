package com.productexit.app.feature.browse

import com.productexit.app.core.SettingsRepository
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.segment
import com.productexit.app.model.AssetType
import com.productexit.app.model.ListingPage
import com.productexit.app.model.ListingSummary
import java.util.Currency
import java.util.Locale
import kotlinx.serialization.Serializable

/** A category's name, the intro of its page and how many listings it has. */
@Serializable
data class CategoryPage(
    /** The slug, as listings and filters name it. */
    val category: String,
    val label: String,
    /** Plain text; a blank line starts a new paragraph. */
    val intro: String = "",
    val listings: Int = 0,
) {
    val paragraphs: List<String>
        get() = intro.split(Regex("\\n\\s*\\n")).map { it.replace(Regex("\\s+"), " ").trim() }.filter { it.isNotEmpty() }

    val heading: String get() = "$label software and SaaS businesses for sale"

    companion object {
        /** The categories whose name or slug contain [text], and those already chosen, as the website finds them. */
        fun matching(text: String, all: List<CategoryPage>, chosen: List<String>): List<CategoryPage> {
            val needle = text.trim().lowercase()
            if (needle.isEmpty()) return all
            return all.filter {
                needle in it.label.lowercase() || needle in it.category.replace('_', ' ') || it.category in chosen
            }
        }
    }
}

/** What Browse needs, so its tests can stand in for the network. */
interface ListingSource {
    /** One page of the listings [filter] matches, priced in the currency it names. */
    suspend fun page(filter: ListingFilter, offset: Int): ListingPage

    suspend fun count(filter: ListingFilter): Int

    /** What the marketplace's listings are built with. */
    suspend fun techStacks(): List<String>

    /** What can be filtered by as a type. */
    suspend fun assetTypes(): List<AssetType>
    suspend fun categories(): List<CategoryPage>
    suspend fun category(slug: String): CategoryPage

    /** At most six paid placements, for Browse or for one category. */
    suspend fun featured(category: String? = null): List<ListingSummary>

    /** What the person's prices are shown in. Null: each listing's own currency. */
    suspend fun currency(): String?
}

/** Works signed out. Signed-in Pro buyers also see early-access listings. */
class ListingRepository(
    private val api: ApiClient,
    private val settings: SettingsRepository,
    /** What they chose in their account to see prices in, if they did. */
    private val chosenCurrency: () -> String?,
    private val deviceCurrency: () -> String? = { runCatching { Currency.getInstance(Locale.getDefault())?.currencyCode }.getOrNull() },
) : ListingSource {
    override suspend fun page(filter: ListingFilter, offset: Int): ListingPage = search(filter, PAGE_SIZE, offset)

    override suspend fun count(filter: ListingFilter): Int = search(filter, 1, 0).total

    private suspend fun search(filter: ListingFilter, limit: Int, offset: Int): ListingPage =
        api.get("/api/v1/listings", filter.query + listOf("limit" to "$limit", "offset" to "$offset"), Access.Public)

    override suspend fun techStacks(): List<String> =
        api.get<Facets>("/api/v1/listings/facets", access = Access.Public).techStacks.map { it.name }

    /** Asked afresh, because channels can be switched on or off. Nothing from a server that has no types. */
    override suspend fun assetTypes(): List<AssetType> {
        val channels = settings.get(fresh = true).channelListingsEnabled ?: return emptyList()
        return AssetType.entries.filter { it != AssetType.Unknown && (it != AssetType.SocialChannel || channels) }
    }

    override suspend fun categories(): List<CategoryPage> = api.get<Categories>("/api/v1/categories", access = Access.Public).categories

    override suspend fun category(slug: String): CategoryPage =
        api.get<OneCategory>("/api/v1/categories/${segment(slug)}", access = Access.Public).category

    override suspend fun featured(category: String?): List<ListingSummary> =
        api.get<Featured>("/api/v1/listings/featured", listOfNotNull(category?.let { "category" to it }), Access.Public).listings

    /** The server refuses a search that names a currency it doesn't convert to. */
    override suspend fun currency(): String? {
        val wanted = chosenCurrency() ?: deviceCurrency() ?: return null
        return try {
            wanted.takeIf { it in settings.get().supportedCurrencies }
        } catch (_: ApiException) {
            null // Converted prices are a nicety: the next search asks again.
        }
    }

    @Serializable private class Facets(val techStacks: List<Tech>)
    @Serializable private class Tech(val name: String)
    @Serializable private class Categories(val categories: List<CategoryPage>)
    @Serializable private class OneCategory(val category: CategoryPage)
    @Serializable private class Featured(val listings: List<ListingSummary>)

    private companion object {
        const val PAGE_SIZE = 24
    }
}
