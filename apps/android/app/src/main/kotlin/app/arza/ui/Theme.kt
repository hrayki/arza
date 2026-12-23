package app.arza.ui

import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import app.arza.R
import app.arza.arza

@Immutable
data class ArzaColors(
    val isDark: Boolean,
    val mutedText: Color,
    val faint: Color,
    val border: Color,
    val input: Color,
    val card: Color,
    val muted: Color,
    val accent: Color,
    val popover: Color,
    val link: Color,
    val rubric: Color,
    val rubricSoft: Color,
    val azurite: Color,
    val ochre: Color,
    val ochreSoft: Color,
    val earth: Color,
    val sap: Color,
    val verdigris: Color,
    val indigo: Color,
    val slate: Color,
    val tyrian: Color,
    val madder: Color,
    val cobalt: Color,
    val malachite: Color,
    val umber: Color,
    val seal: Color,
    val sealGold: Color,
)

private val light =
    lightColorScheme(
        background = Color(0xFFFAF6EE),
        onBackground = Color(0xFF1C1814),
        surface = Color(0xFFFAF6EE),
        onSurface = Color(0xFF1C1814),
        surfaceVariant = Color(0xFFF1EADB),
        onSurfaceVariant = Color(0xFF6D6356),
        surfaceContainerLowest = Color(0xFFFAF6EE),
        surfaceContainerLow = Color(0xFFFAF6EE),
        surfaceContainer = Color(0xFFFFFDF8),
        surfaceContainerHigh = Color(0xFFFFFDF8),
        surfaceContainerHighest = Color(0xFFF1EADB),
        primary = Color(0xFF1C1814),
        onPrimary = Color(0xFFFAF6EE),
        primaryContainer = Color(0xFFF1EADB),
        onPrimaryContainer = Color(0xFF1C1814),
        secondary = Color(0xFF6D6356),
        onSecondary = Color(0xFFFAF6EE),
        secondaryContainer = Color(0xFFF1EADB),
        onSecondaryContainer = Color(0xFF1C1814),
        tertiary = Color(0xFF3E6A9E),
        onTertiary = Color(0xFFFAF6EE),
        tertiaryContainer = Color(0xFFF1EADB),
        onTertiaryContainer = Color(0xFF1C1814),
        error = Color(0xFFB3261E),
        outline = Color(0xFFDCD2BF),
        outlineVariant = Color(0xFFE6DECE),
        inverseSurface = Color(0xFF1C1814),
        inverseOnSurface = Color(0xFFFAF6EE),
        inversePrimary = Color(0xFFE0B050),
    )

private val dark =
    darkColorScheme(
        background = Color(0xFF15120F),
        onBackground = Color(0xFFF1E8D8),
        surface = Color(0xFF15120F),
        onSurface = Color(0xFFF1E8D8),
        surfaceVariant = Color(0xFF26201A),
        onSurfaceVariant = Color(0xFFA69A87),
        surfaceContainerLowest = Color(0xFF15120F),
        surfaceContainerLow = Color(0xFF15120F),
        surfaceContainer = Color(0xFF221D18),
        surfaceContainerHigh = Color(0xFF221D18),
        surfaceContainerHighest = Color(0xFF26201A),
        primary = Color(0xFFF1E8D8),
        onPrimary = Color(0xFF1C1814),
        primaryContainer = Color(0xFF26201A),
        onPrimaryContainer = Color(0xFFF1E8D8),
        secondary = Color(0xFFA69A87),
        onSecondary = Color(0xFF15120F),
        secondaryContainer = Color(0xFF26201A),
        onSecondaryContainer = Color(0xFFF1E8D8),
        tertiary = Color(0xFF86ABD9),
        onTertiary = Color(0xFF15120F),
        tertiaryContainer = Color(0xFF26201A),
        onTertiaryContainer = Color(0xFFF1E8D8),
        error = Color(0xFFE5604F),
        outline = Color(0xFF3A332B),
        outlineVariant = Color(0xFF2E2822),
        inverseSurface = Color(0xFFF1E8D8),
        inverseOnSurface = Color(0xFF15120F),
        inversePrimary = Color(0xFFA87A1F),
    )

private val lightExtra =
    ArzaColors(
        isDark = false,
        mutedText = Color(0xFF6D6356),
        faint = Color(0xFFA89F90),
        border = Color(0xFFE6DECE),
        input = Color(0xFFDCD2BF),
        card = Color(0xFFFFFDF8),
        muted = Color(0xFFF1EADB),
        accent = Color(0xFFEFE7D6),
        popover = Color(0xFFFFFDF8),
        link = Color(0xFF3E6A9E),
        rubric = Color(0xFFB93E27),
        rubricSoft = Color(0xFFF7E3DA),
        azurite = Color(0xFF3E6A9E),
        ochre = Color(0xFFA87A1F),
        ochreSoft = Color(0xFFF6EBD0),
        earth = Color(0xFF567753),
        sap = Color(0xFF77802A),
        verdigris = Color(0xFF2A706C),
        indigo = Color(0xFF5B4FA0),
        slate = Color(0xFF5D6A78),
        tyrian = Color(0xFF803764),
        madder = Color(0xFFA95265),
        cobalt = Color(0xFF2B65A2),
        malachite = Color(0xFF3B8349),
        umber = Color(0xFFBA8335),
        seal = Color(0xFF66023C),
        sealGold = Color(0xFFD8B46A),
    )

private val darkExtra =
    ArzaColors(
        isDark = true,
        mutedText = Color(0xFFA69A87),
        faint = Color(0xFF74695B),
        border = Color(0xFF2E2822),
        input = Color(0xFF3A332B),
        card = Color(0xFF1D1915),
        muted = Color(0xFF26201A),
        accent = Color(0xFF2C251F),
        popover = Color(0xFF221D18),
        link = Color(0xFF86ABD9),
        rubric = Color(0xFFEC6F50),
        rubricSoft = Color(0xFF3B1F17),
        azurite = Color(0xFF86ABD9),
        ochre = Color(0xFFE0B050),
        ochreSoft = Color(0xFF33290F),
        earth = Color(0xFF8FB48A),
        sap = Color(0xFFB9C26A),
        verdigris = Color(0xFF7CC4BD),
        indigo = Color(0xFFA99FE6),
        slate = Color(0xFFA3B0BE),
        tyrian = Color(0xFFA95C8A),
        madder = Color(0xFFA54F62),
        cobalt = Color(0xFF5B96D6),
        malachite = Color(0xFF51995D),
        umber = Color(0xFFBD8638),
        seal = Color(0xFF66023C),
        sealGold = Color(0xFFD8B46A),
    )

fun colorsOf(isDark: Boolean): ArzaColors = if (isDark) darkExtra else lightExtra

val LocalArzaColors = staticCompositionLocalOf { lightExtra }

private fun face(regular: Int, italic: Int) =
    FontFamily(
        listOf(FontWeight.Normal, FontWeight.Medium, FontWeight.SemiBold, FontWeight.Bold).flatMap { w ->
            val at = FontVariation.Settings(FontVariation.weight(w.weight))
            listOf(Font(regular, w, FontStyle.Normal, variationSettings = at), Font(italic, w, FontStyle.Italic, variationSettings = at))
        }
    )

val Serif = face(R.font.eb_garamond, R.font.eb_garamond_italic)
val Sans = face(R.font.source_sans_3, R.font.source_sans_3_italic)

private const val TIGHT = -0.02f
private const val SANS_IS_LARGER = 1.06f
private const val SERIF_IS_LARGER = 1.14f

private fun sans(size: Int, line: Int, weight: FontWeight = FontWeight.Normal) =
    TextStyle(
        fontFamily = Sans,
        fontWeight = weight,
        fontSize = (size * SANS_IS_LARGER).sp,
        lineHeight = line.sp,
        letterSpacing = 0.sp,
        fontFeatureSettings = "lnum, tnum",
    )

private fun serif(size: Int, line: Int, tracking: Float = 0f) =
    TextStyle(
        fontFamily = Serif,
        fontWeight = FontWeight.Medium,
        fontSize = (size * SERIF_IS_LARGER).sp,
        lineHeight = line.sp,
        letterSpacing = tracking.em,
        fontFeatureSettings = "onum, pnum",
    )

private val type =
    Typography(
        displayLarge = serif(40, 46, TIGHT),
        displayMedium = serif(40, 46, TIGHT),
        displaySmall = serif(40, 46, TIGHT),
        headlineLarge = serif(32, 40, TIGHT),
        headlineMedium = serif(32, 40, TIGHT),
        headlineSmall = serif(24, 32),
        titleLarge = serif(20, 28),
        titleMedium = serif(18, 26),
        titleSmall = sans(15, 22, FontWeight.Medium),
        bodyLarge = sans(16, 24),
        bodyMedium = sans(15, 22),
        bodySmall = sans(13, 19),
        labelLarge = sans(14, 20, FontWeight.Medium),
        labelMedium = sans(12, 17, FontWeight.Medium),
        labelSmall = sans(11, 15, FontWeight.Medium),
    )

val RowShape = RoundedCornerShape(6.dp)
val CardShape = RoundedCornerShape(12.dp)
val PictureShape = RoundedCornerShape(3.dp)

private val shapes =
    Shapes(
        extraSmall = RowShape,
        small = RowShape,
        medium = CardShape,
        large = RoundedCornerShape(16.dp),
        extraLarge = RoundedCornerShape(16.dp),
    )

@Composable
fun ArzaTheme(content: @Composable () -> Unit) {
    val context = LocalContext.current
    val sess by context.arza.session.state.collectAsState()
    val isDark =
        when (sess.theme) {
            "light" -> false
            "dark" -> true
            else -> isSystemInDarkTheme()
        }
    val activity = context as? ComponentActivity
    LaunchedEffect(activity, isDark) {
        activity?.enableEdgeToEdge(
            statusBarStyle =
                if (isDark) SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
                else SystemBarStyle.light(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT),
            navigationBarStyle =
                if (isDark) SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
                else SystemBarStyle.light(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT),
        )
    }
    MaterialTheme(colorScheme = if (isDark) dark else light, typography = type, shapes = shapes) {
        CompositionLocalProvider(
            LocalArzaColors provides colorsOf(isDark),
            LocalContentColor provides MaterialTheme.colorScheme.onBackground,
            content = content,
        )
    }
}
