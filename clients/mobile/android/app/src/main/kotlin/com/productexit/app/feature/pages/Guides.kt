package com.productexit.app.feature.pages

import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.segment
import java.time.DateTimeException
import java.time.LocalDate
import java.time.ZoneOffset
import java.util.Locale
import kotlinx.serialization.Serializable

/** An article for people buying or selling a software business, shipped with the server. */
@Serializable
data class Guide(
    val slug: String,
    val title: String,
    val description: String = "",
    /** "2026-03-14". */
    val date: String = "",
    val author: String = "",
    val tags: List<String> = emptyList(),
    /** Markdown. Empty in the list. */
    val body: String = "",
) {
    /** The day as written, wherever the phone is. Null when it can't be read. */
    fun dateText(locale: Locale = Locale.getDefault()): String? = try {
        LocalDate.parse(date).atStartOfDay(ZoneOffset.UTC).toInstant().shortDate(ZoneOffset.UTC, locale)
    } catch (_: DateTimeException) {
        null
    }

    /** "Mar 14, 2026 · selling, valuation". */
    fun listLine(locale: Locale = Locale.getDefault()): String =
        listOfNotNull(dateText(locale), tags.joinToString(", ").ifEmpty { null }).joinToString(" · ")

    /** "By Product Exit · Mar 14, 2026". */
    fun byline(locale: Locale = Locale.getDefault()): String =
        listOfNotNull("By $author".takeIf { author.isNotEmpty() }, dateText(locale)).joinToString(" · ")
}

/** No account needed. */
class GuidesApi(private val api: ApiClient) {
    @Serializable
    private class ListReply(val guides: List<Guide>)

    @Serializable
    private class GuideReply(val guide: Guide)

    /** Newest first, without their text. */
    suspend fun list(): List<Guide> = api.get<ListReply>("/api/v1/guides", access = Access.Public).guides

    suspend fun guide(slug: String): Guide = api.get<GuideReply>("/api/v1/guides/${segment(slug)}", access = Access.Public).guide
}
