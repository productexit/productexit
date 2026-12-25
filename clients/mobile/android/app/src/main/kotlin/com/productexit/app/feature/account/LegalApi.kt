package com.productexit.app.feature.account

import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.ui.LegalKind
import java.time.Instant
import kotlinx.serialization.Serializable

/** The version of a document that is in force. */
@Serializable
data class LegalSummary(val kind: String, val title: String, val version: Int)

@Serializable
data class LegalDocument(
    val kind: String,
    val title: String,
    val version: Int,
    @Serializable(with = InstantSerializer::class) val effectiveAt: Instant,
    /** Markdown. */
    val body: String,
)

/** Public: it works signed out. */
class LegalApi(private val api: ApiClient) {
    @Serializable private class Documents(val documents: List<LegalSummary>)
    @Serializable private class One(val document: LegalDocument)

    /** What is in force now. A kind that has nothing in force is left out. */
    suspend fun current(): List<LegalSummary> = api.get<Documents>("/api/v1/legal", access = Access.Public).documents

    /** @param version a published version, or null for the one in force. */
    suspend fun document(kind: LegalKind, version: Int? = null): LegalDocument =
        api.get<One>("/api/v1/legal/${kind.slug}" + version?.let { "/versions/$it" }.orEmpty(), access = Access.Public).document
}

internal fun legalKind(wire: String): LegalKind? = LegalKind.entries.firstOrNull { it.wire == wire }
