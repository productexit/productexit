package com.productexit.app.feature.account

import android.content.ActivityNotFoundException
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts.CreateDocument
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.PasswordField
import com.productexit.app.feature.auth.Success
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SubPage

/** Asks for a copy of everything Product Exit holds about them, and hands it over. */
@Composable
internal fun DataExportScreen() = Personal("Your data", "Sign in to download your data.") { user, account ->
    val context = LocalContext.current.applicationContext
    val core = LocalCore.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val export = viewModel(key = "export-${user.id}") {
        DataExportViewModel(account, SavedExportMemory(context)) { core.files.save("productexit-export.zip", it) }
    }
    val step = export.step
    LaunchedEffect(export, step == ExportStep.Building) { lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { export.watch() } }
    val place = rememberLauncherForActivityResult(CreateDocument("application/zip")) { uri ->
        if (uri != null) export.saveTo { context.contentResolver.openOutputStream(uri) }
    }

    SubPage("Your data") { modifier ->
        FormColumn(modifier) {
            Intro("Download your data", "A ZIP of JSON files with what we hold about you.")
            Muted(
                "Your profile and settings, products and listings, offers, bids, your side of deals, conversations, NDA signatures, " +
                    "reviews, notifications and purchases, and the files you uploaded. Other people's email addresses are never included.",
            )
            Notice(export.notice)
            when (step) {
                ExportStep.None -> Request(export)
                ExportStep.Building -> PeCard {
                    Working("Building your copy")
                    Muted("This usually takes a few minutes. You can leave: come back here, or use the link we email you.")
                }
                is ExportStep.Ready -> {
                    Success("Your copy is ready.")
                    PeButton("Save the ZIP", {
                        try {
                            place.launch("productexit-export.zip")
                        } catch (_: ActivityNotFoundException) {
                            export.cannotChoosePlace()
                        }
                    }, busy = export.busy)
                }
                ExportStep.Stored -> {
                    Success("Saved. The copy has been removed from this app.")
                    PeButton("Get the same copy again", export::fetchAgain, kind = ButtonKind.Outline)
                    Request(export)
                }
                ExportStep.Unstored -> PeButton("Try again", export::fetchAgain)
            }
        }
    }
}

@Composable
private fun Request(export: DataExportViewModel) {
    PasswordField("Password", export.password, { export.password = it }, onDone = export::request)
    PeButton("Request my data", export::request, busy = export.busy)
    Muted("You can ask once a day.")
}
