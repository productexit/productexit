package com.productexit.app.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

// The web's palette (clients/web/src/index.css).
private val Brand50 = Color(0xFFF4F1FF)
private val Brand100 = Color(0xFFEBE5FF)
private val Brand200 = Color(0xFFD4C9FF)
private val Brand300 = Color(0xFFB8A6FD)
private val Brand600 = Color(0xFF5B2FE0)
private val Brand700 = Color(0xFF4C22C9)
private val Brand800 = Color(0xFF3D1BA3)
private val Ink = Color(0xFF16141F)
private val InkSoft = Color(0xFF2A2736)
private val Slate = Color(0xFF5A5668)
private val SlateLight = Color(0xFFC3BFD0)
private val Amber50 = Color(0xFFFFF3DC)
private val Amber900 = Color(0xFF7A3E00)

private val LightColors = lightColorScheme(
    primary = Brand600,
    onPrimary = Color.White,
    primaryContainer = Brand100,
    onPrimaryContainer = Brand800,
    inversePrimary = Brand300,
    secondary = Brand700,
    onSecondary = Color.White,
    secondaryContainer = Brand100,
    onSecondaryContainer = Brand800,
    tertiary = Amber900,
    onTertiary = Color.White,
    tertiaryContainer = Amber50,
    onTertiaryContainer = Amber900,
    background = Color.White,
    onBackground = Ink,
    surface = Color.White,
    onSurface = Ink,
    surfaceVariant = Brand50,
    onSurfaceVariant = Slate,
    surfaceTint = Brand600,
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Color(0xFFFAF9FD),
    surfaceContainer = Brand50,
    surfaceContainerHigh = Brand50,
    surfaceContainerHighest = Brand100,
    outline = Color(0xFF7B778A),
    outlineVariant = Color(0xFFE3E0EC),
)

private val DarkColors = darkColorScheme(
    // Brand600 is too dark to read on ink, so dark mode uses the lighter tints.
    primary = Brand300,
    onPrimary = Color(0xFF25106B),
    primaryContainer = Brand700,
    onPrimaryContainer = Brand100,
    inversePrimary = Brand600,
    secondary = Brand200,
    onSecondary = Color(0xFF25106B),
    secondaryContainer = Brand800,
    onSecondaryContainer = Brand100,
    tertiary = Color(0xFFFFC98A),
    onTertiary = Color(0xFF452200),
    tertiaryContainer = Color(0xFF5A2E00),
    onTertiaryContainer = Color(0xFFFFE0BD),
    background = Ink,
    onBackground = Color(0xFFEDEAF6),
    surface = Ink,
    onSurface = Color(0xFFEDEAF6),
    surfaceVariant = InkSoft,
    onSurfaceVariant = SlateLight,
    surfaceTint = Brand300,
    surfaceContainerLowest = Color(0xFF100E17),
    surfaceContainerLow = Color(0xFF1C1926),
    surfaceContainer = Color(0xFF211E2C),
    surfaceContainerHigh = InkSoft,
    surfaceContainerHighest = Color(0xFF343042),
    outline = Color(0xFF928DA3),
    outlineVariant = Color(0xFF3B3749),
)

/** The brand's colours on Material 3, with the system font and text size. */
@Composable
fun ProductExitTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = if (dark) DarkColors else LightColors, content = content)
}
