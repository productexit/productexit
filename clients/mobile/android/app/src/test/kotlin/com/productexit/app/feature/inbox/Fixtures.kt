package com.productexit.app.feature.inbox

import com.productexit.app.TestApi

internal const val TIME = "2026-12-19T11:24:48.938114-07:00"

internal fun summary(id: String = "c1", unread: Int = 0, role: String = "buyer", last: String = "Is it **still** for sale?") = """
    {"id":"$id","listingId":"l1","listingName":"Invoicely","role":"$role",
     "other":{"id":"u2","displayName":"Sam Lee","avatarUrl":""},
     "lastMessage":"$last","lastMessageAt":"$TIME","unreadCount":$unread}
""".trim()

internal fun inbox(vararg rows: String) = TestApi.json("""{"conversations":[${rows.joinToString(",")}]}""")

internal fun message(
    id: String, from: String, body: String = "Hello", likes: Int = 0, removed: Boolean = false, attachments: String = "",
) = """
    {"id":"$id","senderId":"$from","body":"$body","removed":$removed,"createdAt":"$TIME",
     "likeCount":$likes,"likedByMe":false,"reportedByMe":false,"attachments":[$attachments],"futureField":1}
""".trim()

internal const val BUYER = """
    {"id":"u2","displayName":"Sam Lee","avatarUrl":"","buyerType":"company","budgetMinCents":5000000,"budgetMaxCents":25000000,
     "currency":"USD","identityVerified":true,"backgroundClear":false,"proofOfFunds":true,"proofTier":"50k_250k",
     "memberSince":"2024-03-01T00:00:00Z","acquisitions":2,"responseRateBps":8500,"ratingAverage":4.5,"ratingCount":3,"proBuyer":true}
"""

internal fun conversation(
    vararg messages: String, unread: Int = 0, role: String = "buyer", blocked: Boolean = false, buyer: String = "null",
) = TestApi.json(
    """{"conversation":${summary("c1", unread, role).dropLast(1)},"messages":[${messages.joinToString(",")}],"buyer":$buyer,"blockedByMe":$blocked}}""",
)

internal val sent get() = TestApi.json("""{"conversationId":"c1","messageId":"m9"}""", 201)
