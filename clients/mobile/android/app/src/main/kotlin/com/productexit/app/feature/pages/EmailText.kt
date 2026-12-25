package com.productexit.app.feature.pages

/** What was typed as an email address. */
object EmailText {
    private const val WORDS = """[^\s@.,;:\\]+(\.[^\s@.,;:\\]+)*"""
    private val usual = Regex("$WORDS@$WORDS")
    private val aroundAt = Regex("""\s*@\s*""")

    /** Without the spaces around it, or around its @, that typing suggestions leave behind. */
    fun cleaned(text: String): String = text.trim().let { if (isUnusual(it)) it else it.replace(aroundAt, "@") }

    /** Catches a slip before sending, and never refuses what the server takes. The link it emails proves the address. */
    fun problem(email: String): String? = when {
        email.isEmpty() -> "Enter your email address."
        isUnusual(email) && "@" in email -> null
        usual.matches(email) -> null
        else -> "Enter a valid email address."
    }

    /** Quoted, in brackets or with a comment: valid forms with rules of their own, left to the server. */
    private fun isUnusual(email: String) = email.any { it in "\"<>()[]" }
}
