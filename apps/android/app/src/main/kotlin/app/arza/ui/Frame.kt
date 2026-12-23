package app.arza.ui

import androidx.compose.animation.ContentTransform
import androidx.compose.animation.core.EaseOutCubic
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.NavigationRailItemDefaults
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.R
import kotlinx.coroutines.delay

private const val NOTICEABLE = 400L
private val WIDE = 600.dp

@Composable fun isWide(): Boolean = with(LocalDensity.current) { LocalWindowInfo.current.containerSize.width.toDp() } >= WIDE

private const val QUICK = 180
private val stays = fadeOut(tween(QUICK), targetAlpha = 0.999f)

enum class Motion {
    Switch,
    Forward,
    Back;

    fun transform(): ContentTransform =
        when (this) {
            Switch -> fadeIn(tween(QUICK / 2)) togetherWith stays
            Forward -> fadeIn(tween(QUICK)) + slideInHorizontally(tween(QUICK, easing = EaseOutCubic)) { it / 10 } togetherWith stays
            Back ->
                ContentTransform(
                    fadeIn(tween(QUICK), initialAlpha = 0.6f),
                    fadeOut(tween(QUICK / 3, delayMillis = QUICK - QUICK / 3)) +
                        slideOutHorizontally(tween(QUICK)) { it / 3 } +
                        scaleOut(tween(QUICK), targetScale = 0.9f),
                    targetContentZIndex = -1f,
                )
        }
}

val LocalNoticeUp = compositionLocalOf { false }

@Composable
fun Notices(state: SnackbarHostState, modifier: Modifier = Modifier) =
    SnackbarHost(state, modifier) { Snackbar(it, shape = CardShape, actionColor = MaterialTheme.colorScheme.inversePrimary) }

@Composable
fun MainBar(
    title: String,
    unread: Int,
    catchingUp: Boolean,
    beside: Boolean,
    onPlaces: () -> Unit,
    onAdd: () -> Unit,
    onSearch: () -> Unit,
    onReminders: () -> Unit,
) {
    val colors = LocalArzaColors.current
    val insets = WindowInsets.systemBars.union(WindowInsets.displayCutout)
    val sides = WindowInsetsSides.Top + if (beside) WindowInsetsSides.End else WindowInsetsSides.Horizontal
    Column(Modifier.windowInsetsPadding(insets.only(sides))) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(start = 10.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.weight(1f)) {
                Row(
                    modifier =
                        Modifier.clip(RowShape)
                            .clickable(onClickLabel = "go to another page", onClick = onPlaces)
                            .heightIn(min = 48.dp)
                            .padding(horizontal = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(9.dp),
                ) {
                    Image(painterResource(R.drawable.seal), null, Modifier.size(26.dp))
                    val style = MaterialTheme.typography.titleLarge
                    Text(
                        title,
                        style = style,
                        maxLines = 1,
                        autoSize = TextAutoSize.StepBased(minFontSize = 12.sp, maxFontSize = style.fontSize, stepSize = 1.sp),
                        modifier = Modifier.weight(1f, fill = false).semantics { heading() },
                    )
                    Icon(Lucide.ChevronDown, null, tint = colors.mutedText, modifier = Modifier.padding(top = 3.dp).size(18.dp))
                }
            }
            BarIcon(Lucide.Plus, "Add", tint = MaterialTheme.colorScheme.onBackground, onClick = onAdd)
            BarIcon(Lucide.Search, "Search", onClick = onSearch)
            IconButton(onClick = onReminders) {
                Box {
                    Icon(
                        Lucide.Bell,
                        contentDescription = if (unread > 0) "Reminders, $unread new" else "Reminders",
                        tint = colors.mutedText,
                        modifier = Modifier.size(22.dp),
                    )
                    if (unread > 0) Box(Modifier.align(Alignment.TopEnd).size(8.dp).clip(CircleShape).background(colors.rubric))
                }
            }
        }
        Box(Modifier.fillMaxWidth().height(2.dp)) {
            HorizontalDivider(color = colors.border)
            if (catchingUp) CatchingUp()
        }
    }
}

@Composable
private fun CatchingUp() {
    var late by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(NOTICEABLE)
        late = true
    }
    if (late)
        LinearProgressIndicator(
            color = LocalArzaColors.current.mutedText,
            trackColor = LocalArzaColors.current.border,
            modifier = Modifier.fillMaxWidth().height(2.dp),
        )
}

@Composable
fun PlacesBar(here: Place, onGo: (Place) -> Unit) {
    val colors = LocalArzaColors.current
    HorizontalDivider(color = colors.border)
    NavigationBar(containerColor = MaterialTheme.colorScheme.background, tonalElevation = 0.dp) {
        for (place in barPlaces) {
            NavigationBarItem(
                selected = place == here,
                onClick = { onGo(place) },
                icon = { Icon(place.icon, null, modifier = Modifier.size(22.dp)) },
                label = {
                    val style = MaterialTheme.typography.labelSmall
                    val fits = TextAutoSize.StepBased(minFontSize = 6.sp, maxFontSize = style.fontSize, stepSize = 0.5.sp)
                    Text(place.label, style = style, maxLines = 1, autoSize = fits)
                },
                colors =
                    NavigationBarItemDefaults.colors(
                        selectedIconColor = MaterialTheme.colorScheme.onBackground,
                        selectedTextColor = MaterialTheme.colorScheme.onBackground,
                        indicatorColor = colors.muted,
                        unselectedIconColor = colors.mutedText,
                        unselectedTextColor = colors.mutedText,
                    ),
            )
        }
    }
}

@Composable
fun PlacesRail(here: Place, onGo: (Place) -> Unit) {
    val colors = LocalArzaColors.current
    NavigationRail(
        containerColor = MaterialTheme.colorScheme.background,
        windowInsets = WindowInsets.systemBars.union(WindowInsets.displayCutout).only(WindowInsetsSides.Vertical + WindowInsetsSides.Start),
        modifier = Modifier.verticalScroll(rememberScrollState()),
    ) {
        for (place in barPlaces) {
            NavigationRailItem(
                selected = place == here,
                onClick = { onGo(place) },
                icon = { Icon(place.icon, null, modifier = Modifier.size(22.dp)) },
                label = { Text(place.label, style = MaterialTheme.typography.labelSmall, maxLines = 1) },
                colors =
                    NavigationRailItemDefaults.colors(
                        selectedIconColor = MaterialTheme.colorScheme.onBackground,
                        selectedTextColor = MaterialTheme.colorScheme.onBackground,
                        indicatorColor = colors.muted,
                        unselectedIconColor = colors.mutedText,
                        unselectedTextColor = colors.mutedText,
                    ),
            )
        }
    }
    VerticalDivider(color = colors.border)
}
