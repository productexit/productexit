package com.productexit.app.feature.blocks

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Block
import androidx.compose.material.icons.rounded.Flag
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.ui.LocalNavigator

/**
 * The "More" button for a person: report them, and block or unblock them. Signed out, it asks them to sign in first.
 * Don't show it to someone about themselves.
 *
 * @param blocked whether the signed-in person has blocked them. Never whether they were blocked: the server doesn't say.
 * @param report what Report does, or null where there is nothing to report.
 */
@Composable
fun BlockMenu(
    blocking: Blocking,
    userId: String,
    name: String,
    blocked: Boolean,
    onConfirm: () -> Unit,
    reportLabel: String = "Report",
    reportNeedsAccount: Boolean = true,
    report: (() -> Unit)? = null,
) {
    val state by blocking.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    var open by remember { mutableStateOf(false) }
    val change = if (blocked) BlockChange.Unblock else BlockChange.Block
    Box {
        IconButton({ open = true }, enabled = !state.working) {
            if (state.working) {
                CircularProgressIndicator(Modifier.size(24.dp).semantics { contentDescription = "In progress" }, strokeWidth = 2.dp)
            } else {
                Icon(Icons.Rounded.MoreVert, "More about $name")
            }
        }
        DropdownMenu(open, { open = false }) {
            if (report != null) {
                DropdownMenuItem(
                    text = { Text(reportLabel) },
                    onClick = {
                        open = false
                        if (reportNeedsAccount) navigator.requireSignIn(report) else report()
                    },
                    leadingIcon = { Icon(Icons.Rounded.Flag, null) },
                )
            }
            DropdownMenuItem(
                text = { Text(change.verb) },
                onClick = {
                    open = false
                    navigator.requireSignIn { blocking.ask(change, userId, name) }
                },
                leadingIcon = { Icon(Icons.Rounded.Block, null) },
            )
        }
    }
    BlockDialogs(blocking, onConfirm, report)
}

/** The question, and why it didn't work. */
@Composable
fun BlockDialogs(blocking: Blocking, onConfirm: () -> Unit, report: (() -> Unit)? = null) {
    val state by blocking.state.collectAsStateWithLifecycle()
    state.question?.let { question ->
        val isBlock = question.change == BlockChange.Block
        AlertDialog(
            onDismissRequest = blocking::dismiss,
            title = { Text(question.change.question(question.name)) },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    Text(question.change.explanation)
                    if (isBlock && report != null) {
                        TextButton({
                            blocking.dismiss()
                            report()
                        }) { Text("Report instead") }
                    }
                }
            },
            confirmButton = {
                TextButton(onConfirm) { Text(question.change.verb, color = if (isBlock) MaterialTheme.colorScheme.error else Color.Unspecified) }
            },
            dismissButton = { TextButton(blocking::dismiss) { Text("Cancel") } },
        )
    }
    state.problem?.let { problem ->
        AlertDialog(
            onDismissRequest = blocking::dismiss,
            title = { Text(problem.title) },
            text = { Text(problem.message, Modifier.verticalScroll(rememberScrollState())) },
            confirmButton = { TextButton(blocking::dismiss) { Text("OK") } },
        )
    }
}
