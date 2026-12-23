package app.arza.ui

import androidx.compose.foundation.border
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.hideFromAccessibility
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

fun Modifier.fieldLabel(label: String) = semantics { contentDescription = label }

@Composable
fun Field(
    value: TextFieldValue,
    onChange: (TextFieldValue) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    placeholder: String = label,
    icon: ImageVector? = null,
    singleLine: Boolean = true,
    minLines: Int = 1,
    style: TextStyle = MaterialTheme.typography.bodyLarge,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    onClear: (() -> Unit)? = null,
    hidden: Boolean = false,
    end: (@Composable () -> Unit)? = null,
) {
    val colors = LocalArzaColors.current
    val ink = MaterialTheme.colorScheme.onBackground
    val touches = remember { MutableInteractionSource() }
    val focused by touches.collectIsFocusedAsState()
    BasicTextField(
        value = value,
        onValueChange = onChange,
        textStyle = style.copy(color = ink),
        cursorBrush = SolidColor(ink),
        singleLine = singleLine,
        minLines = minLines,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        interactionSource = touches,
        visualTransformation = if (hidden) PasswordVisualTransformation() else VisualTransformation.None,
        modifier = modifier,
        decorationBox = { inner ->
            Row(
                Modifier.fieldLabel(label)
                    .heightIn(min = 48.dp)
                    .border(1.dp, if (focused) colors.mutedText else MaterialTheme.colorScheme.outline, RowShape),
                verticalAlignment = if (singleLine) Alignment.CenterVertically else Alignment.Top,
            ) {
                if (icon != null) Icon(icon, null, tint = colors.mutedText, modifier = Modifier.padding(start = 12.dp).size(18.dp))
                Box(Modifier.weight(1f).padding(horizontal = 12.dp, vertical = 11.dp)) {
                    if (value.text.isEmpty())
                        Text(
                            placeholder,
                            style = style,
                            color = colors.mutedText,
                            maxLines = if (singleLine) 1 else Int.MAX_VALUE,
                            overflow = TextOverflow.Ellipsis,
                            modifier = if (placeholder == label) Modifier.semantics { hideFromAccessibility() } else Modifier,
                        )
                    inner()
                }
                if (onClear != null && value.text.isNotEmpty()) BarIcon(Lucide.X, "Clear", onClick = onClear)
                end?.invoke()
            }
        },
    )
}

@Composable
fun Field(
    value: String,
    onChange: (String) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    placeholder: String = label,
    icon: ImageVector? = null,
    singleLine: Boolean = true,
    minLines: Int = 1,
    style: TextStyle = MaterialTheme.typography.bodyLarge,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    onClear: (() -> Unit)? = null,
    hidden: Boolean = false,
    end: (@Composable () -> Unit)? = null,
) {
    var kept by remember { mutableStateOf(TextFieldValue(value, TextRange(value.length))) }
    val shown = if (kept.text == value) kept else TextFieldValue(value, TextRange(value.length))
    Field(
        value = shown,
        onChange = {
            kept = it
            if (it.text != value) onChange(it.text)
        },
        label = label,
        modifier = modifier,
        placeholder = placeholder,
        icon = icon,
        singleLine = singleLine,
        minLines = minLines,
        style = style,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        onClear = onClear,
        hidden = hidden,
        end = end,
    )
}

@Composable
fun FindField(value: String, onChange: (String) -> Unit, label: String, modifier: Modifier = Modifier) =
    Field(value, onChange, label, modifier, icon = Lucide.Search, onClear = { onChange("") })
