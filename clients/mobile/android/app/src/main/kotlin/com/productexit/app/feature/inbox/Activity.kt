package com.productexit.app.feature.inbox

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.InstantSerializer
import java.time.Instant
import kotlinx.serialization.Serializable

/** One notification, as the website's bell shows it. */
@Serializable
data class ActivityItem(
    val id: String,
    val title: String,
    val body: String = "",
    /** A path on the site. */
    val link: String = "",
    @Serializable(with = InstantSerializer::class) val readAt: Instant? = null,
    @Serializable(with = InstantSerializer::class) val createdAt: Instant,
) {
    val isUnread: Boolean get() = readAt == null
}

/** @param nextCursor empty on the last page. */
@Serializable
data class ActivityPage(val notifications: List<ActivityItem>, val nextCursor: String = "")

@Serializable
private class ReadIds(val ids: List<String>)

@Serializable
private class ReadAll(val all: Boolean)

class ActivityApi(private val api: ApiClient) {
    /** Newest first. */
    suspend fun page(cursor: String? = null): ActivityPage =
        api.get("/api/v1/me/notifications", listOf("limit" to "30") + listOfNotNull(cursor?.let { "cursor" to it }))

    suspend fun unreadCount(): Int = api.get<CountReply>("/api/v1/me/notifications/unread-count").count

    suspend fun markRead(id: String) = api.call("POST", "/api/v1/me/notifications/read", ReadIds(listOf(id)))

    suspend fun markAllRead() = api.call("POST", "/api/v1/me/notifications/read", ReadAll(true))
}
