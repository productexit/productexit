package com.productexit.app.feature.pages

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import kotlinx.coroutines.launch

private const val OWNER = "form.owner"

/**
 * Forms that work signed out are still somebody's. Calls [forget] when the person who was signed in while filling one in
 * has left, also when that was before the process ended. Signing in on the way keeps what they typed.
 */
fun ViewModel.forgetWhenPersonLeaves(session: SessionRepository, saved: SavedStateHandle, forget: () -> Unit) {
    viewModelScope.launch {
        session.state.collect { state ->
            val now = when (state) {
                SessionState.Restoring, SessionState.Offline -> return@collect
                is SessionState.SignedOut -> null
                is SessionState.SignedIn -> state.user.id
            }
            val owner = saved.get<String>(OWNER)
            if (owner != null && owner != now) forget()
            saved[OWNER] = now
        }
    }
}
