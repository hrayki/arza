package app.arza.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp

private val roomy = PaddingValues(horizontal = 16.dp, vertical = 8.dp)
private val snug = PaddingValues(horizontal = 12.dp, vertical = 6.dp)

@Composable
fun MainButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) =
    Button(onClick, modifier, enabled, shape = RowShape, contentPadding = roomy, content = content)

@Composable
fun OutlineButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) =
    OutlinedButton(
        onClick,
        modifier,
        enabled,
        shape = RowShape,
        colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.onBackground),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        contentPadding = roomy,
        content = content,
    )

@Composable
fun SmallButton(text: String, modifier: Modifier = Modifier, icon: ImageVector? = null, enabled: Boolean = true, onClick: () -> Unit) =
    OutlinedButton(
        onClick,
        modifier.heightIn(min = 36.dp),
        enabled,
        shape = RowShape,
        colors = ButtonDefaults.outlinedButtonColors(contentColor = LocalArzaColors.current.mutedText),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        contentPadding = snug,
    ) {
        Text(text, style = MaterialTheme.typography.labelLarge)
        if (icon != null) Icon(icon, null, modifier = Modifier.padding(start = 6.dp).size(14.dp))
    }

@Composable
fun QuietButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    color: Color = MaterialTheme.colorScheme.onBackground,
    content: @Composable RowScope.() -> Unit,
) =
    TextButton(
        onClick,
        modifier,
        enabled,
        shape = RowShape,
        colors = ButtonDefaults.textButtonColors(contentColor = color),
        contentPadding = snug,
        content = content,
    )

@Composable fun ButtonIcon(icon: ImageVector) = Icon(icon, null, modifier = Modifier.padding(end = 8.dp).size(16.dp))

@Composable
fun BarIcon(icon: ImageVector, label: String, enabled: Boolean = true, tint: Color? = null, onClick: () -> Unit) =
    IconButton(onClick = onClick, enabled = enabled) {
        val colour = tint ?: LocalArzaColors.current.mutedText
        Icon(icon, contentDescription = label, tint = if (enabled) colour else colour.copy(alpha = 0.4f), modifier = Modifier.size(22.dp))
    }

class MenuScope(private val close: () -> Unit) {
    @Composable
    fun Item(
        text: String,
        icon: ImageVector? = null,
        danger: Boolean = false,
        checked: Boolean = false,
        enabled: Boolean = true,
        before: (@Composable () -> Unit)? = null,
        onClick: () -> Unit,
    ) {
        val rubric = LocalArzaColors.current.rubric
        val muted = LocalArzaColors.current.mutedText
        DropdownMenuItem(
            text = { Text(text, style = MaterialTheme.typography.bodyLarge, color = if (danger) rubric else Color.Unspecified) },
            leadingIcon = before ?: icon?.let { { Icon(it, null, tint = if (danger) rubric else muted, modifier = Modifier.size(20.dp)) } },
            trailingIcon = if (checked) ({ Icon(Lucide.Check, "Chosen", modifier = Modifier.size(18.dp)) }) else null,
            enabled = enabled,
            onClick = {
                close()
                onClick()
            },
        )
    }

    @Composable fun Rule() = HorizontalDivider(Modifier.padding(vertical = 4.dp), color = LocalArzaColors.current.border)
}

@Composable
fun IconMenu(icon: ImageVector, label: String, modifier: Modifier = Modifier, items: @Composable MenuScope.() -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box(modifier) {
        BarIcon(icon, label) { open = true }
        Menu(open, onClose = { open = false }, items)
    }
}

@Composable
fun MoreMenu(label: String, modifier: Modifier = Modifier, items: @Composable MenuScope.() -> Unit) =
    IconMenu(Lucide.Ellipsis, label, modifier, items)

@Composable
fun Menu(open: Boolean, onClose: () -> Unit, items: @Composable MenuScope.() -> Unit) {
    DropdownMenu(expanded = open, onDismissRequest = onClose, shape = CardShape) { MenuScope(onClose).items() }
}

@Composable
fun rememberTicked(): (on: Boolean) -> Unit {
    val haptics = LocalHapticFeedback.current
    return remember(haptics) {
        { on -> haptics.performHapticFeedback(if (on) HapticFeedbackType.ToggleOn else HapticFeedbackType.ToggleOff) }
    }
}
