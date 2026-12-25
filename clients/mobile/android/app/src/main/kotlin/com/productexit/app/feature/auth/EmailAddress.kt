package com.productexit.app.feature.auth

object EmailAddress {
    /** Without the spaces around it, or around its @, that typing suggestions leave behind. */
    fun cleaned(text: String): String = text.trim().let { if (isUnusual(it)) it else it.replace(Regex("\\s*@\\s*"), "@") }

    /**
     * Catches a slip before sending, and never refuses what the server takes (Go's `mail.ParseAddress`). The link it
     * emails proves the address.
     */
    fun problem(email: String): String? = when {
        email.isEmpty() -> "Enter your email address."
        isUnusual(email) && '@' in email -> null
        VALID.matches(email) -> null
        else -> "Enter a valid email address."
    }

    /** Quoted, in brackets or with a comment: valid forms with rules of their own, left to the server. */
    private fun isUnusual(email: String) = email.any { it in "\"<>()[]" }

    /** Words joined by single dots, on both sides. */
    private val VALID = Regex("""[^\s@.,;:\\]+(\.[^\s@.,;:\\]+)*@[^\s@.,;:\\]+(\.[^\s@.,;:\\]+)*""")
}

/** Characters as the server counts them: Unicode code points. */
internal val String.length32: Int get() = codePointCount(0, length)
