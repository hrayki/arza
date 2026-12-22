package app.arza.ui

import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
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
import androidx.compose.ui.unit.sp
import app.arza.R
import app.arza.arza

@Immutable
data class ArzaColors(
    val isDark: Boolean,
    val mutedText: Color,
    val subtleText: Color,
    val border: Color,
    val surfaceCard: Color,
    val surfaceRaised: Color,
    val rubric: Color,
    val azurite: Color,
    val ochre: Color,
    val earth: Color,
    val sap: Color,
    val verdigris: Color,
    val indigo: Color,
    val slate: Color,
    val madder: Color,
    val tyrian: Color,
)

private val light =
    lightColorScheme(
        background = Color(0xFFFAF6EE),
        onBackground = Color(0xFF1C1814),
        surface = Color(0xFFFAF6EE),
        onSurface = Color(0xFF1C1814),
        surfaceVariant = Color(0xFFF1EADB),
        onSurfaceVariant = Color(0xFF6D6356),
        surfaceContainer = Color(0xFFF3EDE0),
        surfaceContainerLow = Color(0xFFFFFDF8),
        surfaceContainerHigh = Color(0xFFFFFDF8),
        surfaceContainerHighest = Color(0xFFF1EADB),
        primary = Color(0xFF1C1814),
        onPrimary = Color(0xFFFAF6EE),
        secondary = Color(0xFF463E35),
        onSecondary = Color(0xFFFAF6EE),
        secondaryContainer = Color(0xFFF1EADB),
        onSecondaryContainer = Color(0xFF1C1814),
        error = Color(0xFFB3261E),
        outline = Color(0xFFDCD2BF),
        outlineVariant = Color(0xFFDCD2BF),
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
        surfaceContainer = Color(0xFF1D1915),
        surfaceContainerLow = Color(0xFF1D1915),
        surfaceContainerHigh = Color(0xFF1D1915),
        surfaceContainerHighest = Color(0xFF26201A),
        primary = Color(0xFFF1E8D8),
        onPrimary = Color(0xFF1C1814),
        secondary = Color(0xFFD6CCBB),
        onSecondary = Color(0xFF1C1814),
        secondaryContainer = Color(0xFF26201A),
        onSecondaryContainer = Color(0xFFF1E8D8),
        error = Color(0xFFE5604F),
        outline = Color(0xFF3A332B),
        outlineVariant = Color(0xFF3A332B),
        inverseSurface = Color(0xFFF1E8D8),
        inverseOnSurface = Color(0xFF1C1814),
        inversePrimary = Color(0xFF7A5710),
    )

private val lightExtra =
    ArzaColors(
        isDark = false,
        mutedText = Color(0xFF6D6356),
        subtleText = Color(0xFF938775),
        border = Color(0xFFE6DECE),
        surfaceCard = Color(0xFFFFFDF8),
        surfaceRaised = Color(0xFFF3EDE0),
        rubric = Color(0xFFB93E27),
        azurite = Color(0xFF3E6A9E),
        ochre = Color(0xFFA87A1F),
        earth = Color(0xFF567753),
        sap = Color(0xFF476B45),
        verdigris = Color(0xFF356B6E),
        indigo = Color(0xFF455880),
        slate = Color(0xFF5C636E),
        madder = Color(0xFFA8506A),
        tyrian = Color(0xFF7C4D6F),
    )

private val darkExtra =
    ArzaColors(
        isDark = true,
        mutedText = Color(0xFFA69A87),
        subtleText = Color(0xFF837868),
        border = Color(0xFF2E2822),
        surfaceCard = Color(0xFF1D1915),
        surfaceRaised = Color(0xFF26201A),
        rubric = Color(0xFFEC6F50),
        azurite = Color(0xFF86ABD9),
        ochre = Color(0xFFE0B050),
        earth = Color(0xFF8FB48A),
        sap = Color(0xFF88B884),
        verdigris = Color(0xFF77B4B8),
        indigo = Color(0xFF93A8D1),
        slate = Color(0xFFA1A8B3),
        madder = Color(0xFFDC8AA2),
        tyrian = Color(0xFFC193B4),
    )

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
    val extra = if (isDark) darkExtra else lightExtra
    val base = Typography()
    val sans = { t: TextStyle -> t.copy(fontFamily = Sans, letterSpacing = 0.sp) }
    val serif = { t: TextStyle -> t.copy(fontFamily = Serif, fontWeight = FontWeight.Medium, letterSpacing = (-0.2).sp) }
    MaterialTheme(
        colorScheme = if (isDark) dark else light,
        typography =
            Typography(
                displaySmall = serif(base.displaySmall).copy(fontSize = 34.sp, lineHeight = 38.sp),
                headlineMedium = serif(base.headlineMedium).copy(fontSize = 28.sp, lineHeight = 34.sp),
                titleLarge = serif(base.titleLarge).copy(fontSize = 24.sp, lineHeight = 29.sp),
                titleMedium = sans(base.titleMedium).copy(fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold),
                titleSmall = sans(base.titleSmall).copy(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.SemiBold),
                bodyLarge = sans(base.bodyLarge).copy(fontSize = 16.sp, lineHeight = 24.sp),
                bodyMedium = sans(base.bodyMedium).copy(fontSize = 15.sp, lineHeight = 22.sp),
                bodySmall = sans(base.bodySmall).copy(fontSize = 13.sp, lineHeight = 18.sp),
                labelLarge = sans(base.labelLarge).copy(fontSize = 14.sp, fontWeight = FontWeight.Medium),
                labelMedium = sans(base.labelMedium).copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                labelSmall = sans(base.labelSmall).copy(fontSize = 11.sp, fontWeight = FontWeight.Medium),
            ),
    ) {
        androidx.compose.runtime.CompositionLocalProvider(LocalArzaColors provides extra, content = content)
    }
}
