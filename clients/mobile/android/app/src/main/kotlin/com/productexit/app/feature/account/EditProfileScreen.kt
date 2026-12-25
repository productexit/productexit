package com.productexit.app.feature.account

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.InputChip
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.feature.auth.FieldAnchor
import com.productexit.app.feature.auth.FormField
import com.productexit.app.feature.auth.GoToProblem
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.LinkButton
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.Success
import com.productexit.app.feature.auth.rememberAnchors
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeButton
import com.productexit.app.model.User
import kotlin.math.roundToInt

private val personName = KeyboardOptions(KeyboardCapitalization.Words, autoCorrectEnabled = false, imeAction = ImeAction.Next)

/** What other people see: the photo, the name, a few words and qualifications. */
@Composable
internal fun EditProfileScreen() = Personal("Your profile", "Sign in to edit your profile.") { user, account ->
    val viewModel = viewModel(key = "profile-${user.id}") { EditProfileViewModel(account, user, createSavedStateHandle()) }
    val photo = viewModel(key = "photo-${user.id}") { ProfilePhotoViewModel(account) }
    if (photo.state.photo != null) CropPage(photo) else ProfilePage(viewModel, photo, user)
}

@Composable
private fun ProfilePage(viewModel: EditProfileViewModel, photo: ProfilePhotoViewModel, user: User) {
    val state = viewModel.state
    val anchors = rememberAnchors(ProfileField.entries)
    LaunchedEffect(viewModel) { viewModel.load() }
    GoToProblem(state.attempt, state.firstProblem, anchors)

    GuardedPage("Your profile", hasChanges = state.hasChanges) { modifier ->
        FormColumn(modifier) {
            Intro("Your profile", "Buyers and sellers see this. Your email stays private.")
            PhotoRow(photo, user)
            FormField(
                "First name", state.form.firstName, viewModel::setFirstName, problem = state.problems[ProfileField.FirstName],
                anchor = anchors[ProfileField.FirstName], autofill = ContentType.PersonFirstName, keyboard = personName,
            )
            FormField(
                "Last name", state.form.lastName, viewModel::setLastName, problem = state.problems[ProfileField.LastName],
                anchor = anchors[ProfileField.LastName], autofill = ContentType.PersonLastName, keyboard = personName,
            )
            FormField(
                "About you", state.form.about, viewModel::setAbout, hint = state.aboutHint, problem = state.problems[ProfileField.About],
                anchor = anchors[ProfileField.About], singleLine = false, minLines = 5,
                keyboard = KeyboardOptions(KeyboardCapitalization.Sentences),
            )
            Expertise(viewModel, state, anchors[ProfileField.Expertise])
            Notice(state.notice)
            Success("Profile saved.".takeIf { state.saved })
            PeButton("Save profile", viewModel::save, busy = state.busy)
        }
    }
}

@Composable
private fun PhotoRow(photo: ProfilePhotoViewModel, user: User) {
    val context = LocalContext.current.applicationContext
    val core = LocalCore.current
    val state = photo.state
    val picker = rememberLauncherForActivityResult(PickVisualMedia()) { uri ->
        if (uri != null) photo.open { readPicked(context, uri, name = "photo") }
    }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Avatar(user.displayName, core.imageUrl(user.avatarUrl), 72.dp)
            Column(Modifier.weight(1f)) {
                LinkButton(
                    if (user.avatarUrl.isEmpty()) "Add a photo" else "Change photo",
                    { picker.launch(PickVisualMediaRequest(PickVisualMedia.ImageOnly)) }, enabled = !state.opening,
                )
                Muted("People trust a clear picture of your face.")
            }
        }
        if (state.opening) Working("Opening the photo")
        Notice(state.notice)
        Success("Photo saved.".takeIf { state.saved })
    }
}

@Composable
private fun Expertise(viewModel: EditProfileViewModel, state: EditProfileState, anchor: FieldAnchor?) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        FormField(
            "Expertise", state.form.qualification, viewModel::setQualification,
            hint = "Skills, roles or credentials. Up to ${EditProfileViewModel.MAX_EXPERTISE}.",
            problem = state.problems[ProfileField.Expertise], anchor = anchor,
            keyboard = KeyboardOptions(KeyboardCapitalization.Sentences, imeAction = ImeAction.Done), onDone = viewModel::addQualification,
        )
        LinkButton("Add to your expertise", viewModel::addQualification)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            state.form.expertise.forEach { item ->
                InputChip(
                    selected = false,
                    onClick = { viewModel.removeQualification(item) },
                    label = { Text(item) },
                    trailingIcon = { Icon(Icons.Rounded.Close, contentDescription = null) },
                    modifier = Modifier.heightIn(min = 48.dp).semantics(mergeDescendants = true) { contentDescription = "Remove $item" },
                )
            }
        }
    }
}

/** Chooses the square to keep, by dragging and pinching or with the slider. */
@Composable
private fun CropPage(viewModel: ProfilePhotoViewModel) {
    val state = viewModel.state
    val photo = state.photo?.bitmap ?: return
    GuardedPage("Adjust your photo", hasChanges = true, busy = state.busy, onBack = viewModel::discard) { modifier ->
        FormColumn(modifier) {
            Muted("Drag to move it, and pinch to zoom.")
            val image = remember(photo) { photo.asImageBitmap() }
            val move = { right: Double, down: Double ->
                viewModel.adjust { copy(x = x + right, y = y + down) }
                true
            }
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Canvas(
                    Modifier.widthIn(max = 400.dp).fillMaxWidth().aspectRatio(1f).clip(RoundedCornerShape(16.dp))
                        .pointerInput(viewModel) {
                            detectTransformGestures { _, pan, pinch, _ ->
                                viewModel.adjust {
                                    copy(zoom = zoom * pinch, x = x + pan.x / size.width, y = y + pan.y / size.height)
                                }
                            }
                        }
                        .semantics {
                            role = Role.Image
                            contentDescription = "Your photo. Use actions to move it."
                            customActions = listOf(
                                CustomAccessibilityAction("Show more of the left") { move(0.1, 0.0) },
                                CustomAccessibilityAction("Show more of the right") { move(-0.1, 0.0) },
                                CustomAccessibilityAction("Show more of the top") { move(0.0, 0.1) },
                                CustomAccessibilityAction("Show more of the bottom") { move(0.0, -0.1) },
                            )
                        },
                ) {
                    drawRect(Color.White)
                    val from = state.crop.square(photo.width, photo.height)
                    drawImage(
                        image,
                        srcOffset = IntOffset(from.left.roundToInt(), from.top.roundToInt()),
                        srcSize = IntSize(from.side.toInt().coerceAtLeast(1), from.side.toInt().coerceAtLeast(1)),
                        dstSize = IntSize(size.width.roundToInt(), size.height.roundToInt()),
                        filterQuality = FilterQuality.Medium,
                    )
                    // How it will look, as photos are shown round.
                    val around = Path().apply {
                        fillType = PathFillType.EvenOdd
                        addRect(Rect(Offset.Zero, Size(size.width, size.height)))
                        addOval(Rect(Offset.Zero, Size(size.width, size.height)))
                    }
                    drawPath(around, Color.Black.copy(alpha = 0.5f))
                }
            }
            Slider(
                state.crop.zoom.toFloat(), { chosen -> viewModel.adjust { copy(zoom = chosen.toDouble()) } },
                Modifier.semantics { contentDescription = "Zoom" }, enabled = !state.busy, valueRange = 1f..PhotoCrop.MAX_ZOOM.toFloat(),
            )
            Notice(state.notice)
            PeButton("Use this photo", viewModel::save, busy = state.busy)
        }
    }
}
