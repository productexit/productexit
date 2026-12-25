package com.productexit.app.feature.common

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.core.session.StepUpQuestion
import kotlinx.coroutines.launch

/** Asks for a fresh two-factor code whenever a request needs one. One of these, at the root. */
@Composable
fun StepUpHost(api: ApiClient) {
    // Collecting it also tells the gate that there is a screen to ask on, so not only while visible:
    // people leave for their authenticator app.
    val question by api.stepUp.question.collectAsState()
    question?.let { StepUpDialog(it, api) }
}

@Composable
private fun StepUpDialog(question: StepUpQuestion, api: ApiClient) {
    var code by remember(question) { mutableStateOf("") }
    var recovery by remember(question) { mutableStateOf(false) }
    var busy by remember(question) { mutableStateOf(false) }
    var error by remember(question) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    fun submit() {
        if (busy) return
        if (code.isBlank()) {
            error = if (recovery) "Enter a recovery code." else "Enter the six-digit code."
            return
        }
        busy = true
        error = null
        scope.launch {
            try {
                api.confirmStepUp(if (recovery) SecondFactor.RecoveryCode(code) else SecondFactor.Code(code))
                question.close(confirmed = true)
            } catch (e: ApiException) {
                error = e.userMessage()
            }
            busy = false
        }
    }

    AlertDialog(
        onDismissRequest = { question.close(confirmed = false) },
        title = { Text("Confirm it's you") },
        text = {
            Column {
                Text(if (recovery) "Enter one of the recovery codes you saved." else "Enter the code from your authenticator app.")
                OutlinedTextField(
                    code,
                    { code = it },
                    label = { Text(if (recovery) "Recovery code" else "Six-digit code") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(
                        autoCorrectEnabled = false,
                        keyboardType = if (recovery) KeyboardType.Text else KeyboardType.Number,
                    ),
                    modifier = Modifier.fillMaxWidth().padding(top = 16.dp),
                )
                ErrorText(error)
                TextButton({
                    recovery = !recovery
                    code = ""
                    error = null
                }) { Text(if (recovery) "Use an authenticator code" else "Use a recovery code") }
            }
        },
        confirmButton = { TextButton(::submit, enabled = !busy) { Text(if (busy) "Please wait" else "Continue") } },
        dismissButton = { TextButton({ question.close(confirmed = false) }) { Text("Cancel") } },
    )
}
