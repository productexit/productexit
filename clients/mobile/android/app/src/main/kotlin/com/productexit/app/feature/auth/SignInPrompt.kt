package com.productexit.app.feature.auth

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Asks for a sign-in that isn't the person's own idea, such as to use an emailed link. The sign-in pages say why. */
class SignInPrompt {
    /** @param number goes up each time, even for the same reason. */
    data class Ask(val reason: String, val number: Int)

    private val _ask = MutableStateFlow<Ask?>(null)
    val ask: StateFlow<Ask?> = _ask.asStateFlow()

    private var count = 0
    private var opened = 0

    /** The sign-in pages are on screen, and will show the reason themselves. */
    var isShowing = false

    fun ask(reason: String) {
        _ask.value = Ask(reason, ++count)
    }

    /** Whether the sign-in pages must be opened for [ask]. True once for each. */
    fun takeOpening(ask: Ask): Boolean {
        if (ask.number <= opened) return false
        opened = ask.number
        return !isShowing
    }

    /** The person left the sign-in pages, one way or the other. */
    fun clear() {
        _ask.value = null
    }
}
