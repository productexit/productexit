package com.productexit.app.feature.account

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.common.SignInRequired
import com.productexit.app.feature.common.TitledScreen

@Composable
fun AccountScreen(state: SessionState, onSignIn: () -> Unit, onRetry: () -> Unit, onSignOut: () -> Unit) {
    TitledScreen("Account") { modifier ->
        SignInRequired(state, "See your profile and settings.", onSignIn, onRetry, modifier) { user ->
            Column(modifier.verticalScroll(rememberScrollState()).padding(24.dp)) {
                Text(user.displayName, style = MaterialTheme.typography.headlineSmall)
                Text(
                    user.email,
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 4.dp),
                )
                if (!user.emailVerified) {
                    Text(
                        "Confirm your email with the link we sent you.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.tertiary,
                        modifier = Modifier.padding(top = 8.dp),
                    )
                }
                OutlinedButton(onSignOut, Modifier.padding(top = 32.dp).fillMaxWidth().heightIn(min = 48.dp)) {
                    Text("Sign out")
                }
            }
        }
    }
}
