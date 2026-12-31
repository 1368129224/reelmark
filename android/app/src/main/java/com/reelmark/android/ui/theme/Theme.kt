package com.reelmark.android.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

val ReelBackground = Color(0xFF0B0F1A)
val ReelSurface = Color(0xFF141B2D)
val ReelSurfaceVariant = Color(0xFF1E293B)
val ReelAccent = Color(0xFF3B82F6)
val ReelStar = Color(0xFFFBBF24)
val ReelWatched = Color(0xFF22C55E)
val ReelDanger = Color(0xFFEF4444)
val ReelMuted = Color(0xFF94A3B8)

private val DarkColors =
    darkColorScheme(
        primary = ReelAccent,
        onPrimary = Color.White,
        secondary = ReelStar,
        onSecondary = Color.Black,
        background = ReelBackground,
        onBackground = Color(0xFFF1F5F9),
        surface = ReelSurface,
        onSurface = Color(0xFFF1F5F9),
        surfaceVariant = ReelSurfaceVariant,
        onSurfaceVariant = ReelMuted,
        error = ReelDanger,
    )

@Composable
fun ReelmarkTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = DarkColors,
        content = content,
    )
}
