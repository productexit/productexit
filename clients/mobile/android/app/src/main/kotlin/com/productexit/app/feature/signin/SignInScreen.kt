package com.productexit.app.feature.signin

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedSecureTextField
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.R
import com.productexit.app.feature.common.TitledScreen

@Composable
fun SignInScreen(viewModel: SignInViewModel, onClose: () -> Unit) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    LaunchedEffect(state.step) { if (state.step == SignInStep.Done) onClose() }
    BackHandler(enabled = state.step == SignInStep.SecondFactor) { viewModel.backToPassword() }

    val back = { if (state.step == SignInStep.SecondFactor) viewModel.backToPassword() else onClose() }
    TitledScreen(
        title = if (state.step == SignInStep.SecondFactor) "Two-factor code" else "Sign in",
        navigationIcon = { IconButton(back) { Icon(painterResource(R.drawable.ic_back), "Back") } },
    ) { modifier ->
        Column(modifier.imePadding().verticalScroll(rememberScrollState()).padding(24.dp)) {
            when (state.step) {
                SignInStep.Password, SignInStep.Done -> PasswordStep(state, viewModel::submitPassword)
                SignInStep.SecondFactor -> SecondFactorStep(state, viewModel::submitCode, viewModel::useRecoveryCode)
            }
        }
    }
}

@Composable
private fun PasswordStep(state: SignInUiState, onSubmit: (String, String) -> Unit) {
    var email by rememberSaveable { mutableStateOf("") }
    // Not rememberTextFieldState: saved state is written to disk.
    val password = remember { TextFieldState() }
    val submit = { onSubmit(email, password.text.toString()) }

    OutlinedTextField(
        value = email,
        onValueChange = { email = it },
        label = { Text("Email") },
        singleLine = true,
        keyboardOptions = KeyboardOptions(
            capitalization = KeyboardCapitalization.None,
            autoCorrectEnabled = false,
            keyboardType = KeyboardType.Email,
            imeAction = ImeAction.Next,
        ),
        modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.Username },
    )
    OutlinedSecureTextField(
        state = password,
        label = { Text("Password") },
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
        onKeyboardAction = { submit() },
        modifier = Modifier.fillMaxWidth().padding(top = 16.dp).semantics { contentType = ContentType.Password },
    )
    ErrorText(state.error)
    SubmitButton("Sign in", state.busy, submit)
}

@Composable
private fun SecondFactorStep(state: SignInUiState, onSubmit: (String) -> Unit, onUseRecoveryCode: (Boolean) -> Unit) {
    val recovery = state.useRecoveryCode
    var code by remember(recovery) { mutableStateOf("") }
    val focus = remember { FocusRequester() }
    LaunchedEffect(recovery) { focus.requestFocus() }

    Text(
        if (recovery) "Enter one of the recovery codes you saved." else "Enter the code from your authenticator app.",
        style = MaterialTheme.typography.bodyLarge,
        modifier = Modifier.padding(bottom = 16.dp),
    )
    OutlinedTextField(
        value = code,
        onValueChange = { code = it },
        label = { Text(if (recovery) "Recovery code" else "Six-digit code") },
        singleLine = true,
        keyboardOptions = KeyboardOptions(
            capitalization = if (recovery) KeyboardCapitalization.Characters else KeyboardCapitalization.None,
            autoCorrectEnabled = false,
            keyboardType = if (recovery) KeyboardType.Text else KeyboardType.Number,
            imeAction = ImeAction.Done,
        ),
        keyboardActions = KeyboardActions(onDone = { onSubmit(code) }),
        modifier = Modifier.fillMaxWidth().focusRequester(focus),
    )
    ErrorText(state.error)
    SubmitButton("Continue", state.busy) { onSubmit(code) }
    TextButton({ onUseRecoveryCode(!recovery) }, Modifier.padding(top = 8.dp).heightIn(min = 48.dp)) {
        Text(if (recovery) "Use an authenticator code" else "Use a recovery code")
    }
}

@Composable
private fun ErrorText(error: String?) {
    if (error == null) return
    Text(
        error,
        color = MaterialTheme.colorScheme.error,
        style = MaterialTheme.typography.bodyMedium,
        // Read out by TalkBack when it appears.
        modifier = Modifier.padding(top = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
    )
}

@Composable
private fun SubmitButton(label: String, busy: Boolean, onClick: () -> Unit) {
    Button(onClick, Modifier.fillMaxWidth().padding(top = 20.dp).heightIn(min = 48.dp), enabled = !busy) {
        Text(if (busy) "Please wait" else label)
    }
}
