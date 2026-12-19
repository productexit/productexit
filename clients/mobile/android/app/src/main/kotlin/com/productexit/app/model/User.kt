package com.productexit.app.model

import kotlinx.serialization.Serializable

/** The signed-in person. The API sends more fields; add them when a screen needs them. */
@Serializable
data class User(
    val id: String,
    val email: String,
    val displayName: String,
    val emailVerified: Boolean = true,
)
