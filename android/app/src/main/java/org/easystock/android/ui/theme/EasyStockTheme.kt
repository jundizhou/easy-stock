package org.easystock.android.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

@Immutable
data class EasyStockPalette(
    val isDark: Boolean,
    val canvas: Color,
    val surface: Color,
    val surfaceElevated: Color,
    val surfaceMuted: Color,
    val border: Color,
    val divider: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val textMuted: Color,
    val brand: Color,
    val brandSoft: Color,
    val up: Color,
    val upSoft: Color,
    val down: Color,
    val downSoft: Color,
    val flat: Color,
    val flatSoft: Color,
    val accentAmber: Color,
    val accentAmberSoft: Color,
    val accentJade: Color,
    val accentJadeSoft: Color,
)

private val LightPalette = EasyStockPalette(
    isDark = false,
    canvas = Color(0xFFF3F5F8),
    surface = Color(0xFFFFFFFF),
    surfaceElevated = Color(0xFFFFFFFF),
    surfaceMuted = Color(0xFFF7F9FC),
    border = Color(0xFFE5EAF2),
    divider = Color(0xFFEDF1F7),
    textPrimary = Color(0xFF0F172A),
    textSecondary = Color(0xFF475569),
    textMuted = Color(0xFF94A3B8),
    brand = Color(0xFF165DFF),
    brandSoft = Color(0xFFEBF2FF),
    up = Color(0xFFDF2935),
    upSoft = Color(0xFFFFF1F2),
    down = Color(0xFF00A870),
    downSoft = Color(0xFFECFDF5),
    flat = Color(0xFF64748B),
    flatSoft = Color(0xFFF1F5F9),
    accentAmber = Color(0xFFD97706),
    accentAmberSoft = Color(0xFFFFFBEB),
    accentJade = Color(0xFF0F766E),
    accentJadeSoft = Color(0xFFF0FDFA),
)

private val DarkPalette = EasyStockPalette(
    isDark = true,
    canvas = Color(0xFF0B0E14),
    surface = Color(0xFF131822),
    surfaceElevated = Color(0xFF1A2130),
    surfaceMuted = Color(0xFF171D28),
    border = Color(0xFF232C3D),
    divider = Color(0xFF1D2433),
    textPrimary = Color(0xFFF1F5F9),
    textSecondary = Color(0xFF94A3B8),
    textMuted = Color(0xFF64748B),
    brand = Color(0xFF4080FF),
    brandSoft = Color(0xFF162440),
    up = Color(0xFFF43F5E),
    upSoft = Color(0xFF2C141D),
    down = Color(0xFF10B981),
    downSoft = Color(0xFF0E2920),
    flat = Color(0xFF94A3B8),
    flatSoft = Color(0xFF1E2533),
    accentAmber = Color(0xFFF59E0B),
    accentAmberSoft = Color(0xFF2A2112),
    accentJade = Color(0xFF14B8A6),
    accentJadeSoft = Color(0xFF0E2726),
)

val LocalEasyStockColors = staticCompositionLocalOf { LightPalette }

val AShareUpColor = Color(0xFFDF2935)
val AShareDownColor = Color(0xFF00A870)
val AShareFlatColor = Color(0xFF64748B)

val TabularNumberBase = TextStyle(
    fontFeatureSettings = "tnum",
)

private val EasyStockTypography = Typography(
    titleLarge = TextStyle(fontSize = 20.sp, lineHeight = 26.sp, fontWeight = FontWeight.Bold),
    titleMedium = TextStyle(fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold),
    titleSmall = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.SemiBold),
    bodyLarge = TextStyle(fontSize = 15.sp, lineHeight = 22.sp, fontWeight = FontWeight.Normal),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.Normal),
    bodySmall = TextStyle(fontSize = 12.sp, lineHeight = 17.sp, fontWeight = FontWeight.Normal),
    labelLarge = TextStyle(fontSize = 13.sp, lineHeight = 18.sp, fontWeight = FontWeight.Medium),
    labelMedium = TextStyle(fontSize = 11.sp, lineHeight = 15.sp, fontWeight = FontWeight.Medium),
    labelSmall = TextStyle(fontSize = 10.sp, lineHeight = 14.sp, fontWeight = FontWeight.Medium),
)

@Composable
fun EasyStockTheme(
    themeMode: String = "system",
    content: @Composable () -> Unit,
) {
    val dark = when (themeMode) {
        "dark" -> true
        "light" -> false
        else -> isSystemInDarkTheme()
    }
    val palette = if (dark) DarkPalette else LightPalette
    val colorScheme = if (dark) {
        darkColorScheme(
            primary = palette.brand,
            onPrimary = Color.White,
            primaryContainer = palette.brandSoft,
            onPrimaryContainer = palette.brand,
            secondary = palette.accentJade,
            onSecondary = Color.White,
            background = palette.canvas,
            onBackground = palette.textPrimary,
            surface = palette.surface,
            onSurface = palette.textPrimary,
            surfaceVariant = palette.surfaceMuted,
            onSurfaceVariant = palette.textSecondary,
            outline = palette.border,
            outlineVariant = palette.divider,
            error = palette.up,
        )
    } else {
        lightColorScheme(
            primary = palette.brand,
            onPrimary = Color.White,
            primaryContainer = palette.brandSoft,
            onPrimaryContainer = palette.brand,
            secondary = palette.accentJade,
            onSecondary = Color.White,
            background = palette.canvas,
            onBackground = palette.textPrimary,
            surface = palette.surface,
            onSurface = palette.textPrimary,
            surfaceVariant = palette.surfaceMuted,
            onSurfaceVariant = palette.textSecondary,
            outline = palette.border,
            outlineVariant = palette.divider,
            error = palette.up,
        )
    }

    CompositionLocalProvider(LocalEasyStockColors provides palette) {
        MaterialTheme(
            colorScheme = colorScheme,
            typography = EasyStockTypography,
            content = content,
        )
    }
}
