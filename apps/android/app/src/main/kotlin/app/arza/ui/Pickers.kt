package app.arza.ui

import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.FlowRowScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TimePicker
import androidx.compose.material3.getSelectedDate
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import app.arza.data.Repeat
import java.time.LocalDate
import java.time.LocalTime

private const val MOST_EVERY = 366

@Composable
fun FormRow(label: String, content: @Composable () -> Unit) {
    val colors = LocalArzaColors.current
    val say: @Composable (Modifier) -> Unit = {
        Text(label, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, modifier = it)
    }
    if (textIsLarge())
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            say(Modifier)
            content()
        }
    else
        Row(Modifier.fillMaxWidth()) {
            say(Modifier.width(grown(76.dp)).padding(top = 14.dp))
            Box(Modifier.weight(1f)) { content() }
        }
}

@Composable
fun FormFlow(content: @Composable FlowRowScope.() -> Unit) =
    FlowRow(
        Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
        content = content,
    )

@Composable
fun Picker(
    text: String,
    label: String,
    modifier: Modifier = Modifier,
    empty: Boolean = false,
    onClear: (() -> Unit)? = null,
    onOpen: () -> Unit,
) {
    val colors = LocalArzaColors.current
    Row(
        modifier
            .heightIn(min = 48.dp)
            .clip(RowShape)
            .border(1.dp, MaterialTheme.colorScheme.outline, RowShape)
            .clickable(onClickLabel = "change", role = Role.DropdownList, onClick = onOpen)
            .semantics(mergeDescendants = true) { contentDescription = "$label: $text" }
            .padding(start = 12.dp, end = if (onClear == null) 12.dp else 0.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            color = if (empty) colors.mutedText else MaterialTheme.colorScheme.onBackground,
            modifier = Modifier.clearAndSetSemantics {}.weight(1f, fill = false),
        )
        if (onClear != null) BarIcon(Lucide.X, "Clear $label", onClick = onClear)
        else Icon(Lucide.ChevronDown, null, tint = colors.mutedText, modifier = Modifier.padding(start = 8.dp).size(16.dp))
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DateField(
    label: String,
    value: String?,
    onChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    placeholder: String = "",
    onClear: (() -> Unit)? = null,
) {
    var open by remember { mutableStateOf(false) }
    val day = dateIn(value)
    Picker(
        day?.let { "${weekday(it).take(3)} ${shortDay(it)}" } ?: placeholder,
        label,
        modifier,
        empty = day == null,
        onClear = onClear.takeIf { day != null },
    ) {
        open = true
    }
    if (!open) return
    val state = rememberDatePickerState(initialSelectedDate = day ?: LocalDate.now())
    DatePickerDialog(
        onDismissRequest = { open = false },
        confirmButton = {
            QuietButton(
                onClick = {
                    state.getSelectedDate()?.takeIf { it != day }?.let { onChange("$it") }
                    open = false
                }
            ) {
                Text("Done")
            }
        },
        dismissButton = { QuietButton(onClick = { open = false }) { Text("Cancel") } },
    ) {
        DatePicker(state = state, modifier = Modifier.verticalScroll(rememberScrollState()))
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TimeField(
    label: String,
    value: String?,
    onChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    placeholder: String = "",
    onClear: (() -> Unit)? = null,
) {
    var open by remember { mutableStateOf(false) }
    Picker(value ?: placeholder, label, modifier, empty = value == null, onClear = onClear.takeIf { value != null }) { open = true }
    if (!open) return
    val at = timeIn(value) ?: LocalTime.of(9, 0)
    val state = rememberTimePickerState(initialHour = at.hour, initialMinute = at.minute, is24Hour = true)
    AlertDialog(
        onDismissRequest = { open = false },
        confirmButton = {
            QuietButton(
                onClick = {
                    LocalTime.of(state.hour, state.minute).takeIf { it != timeIn(value) }?.let { onChange(timeOf(it)) }
                    open = false
                }
            ) {
                Text("Done")
            }
        },
        dismissButton = { QuietButton(onClick = { open = false }) { Text("Cancel") } },
        text = { Box(Modifier.verticalScroll(rememberScrollState())) { TimePicker(state = state) } },
    )
}

@Composable
fun <T> PickField(label: String, options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    var open by remember { mutableStateOf(false) }
    Box(modifier) {
        Picker(options.firstOrNull { it.first == selected }?.second.orEmpty(), label) { open = true }
        Menu(open, onClose = { open = false }) {
            for ((value, words) in options) Item(words, checked = value == selected) { if (value != selected) onSelect(value) }
        }
    }
}

@Composable
fun RepeatFields(
    repeat: Repeat?,
    every: Int,
    until: String?,
    onRepeat: (Repeat?) -> Unit,
    onEvery: (Int) -> Unit,
    onUntil: (String?) -> Unit,
) {
    val muted = LocalArzaColors.current.mutedText
    val words = MaterialTheme.typography.bodyMedium
    FormFlow {
        PickField("Repeat", listOf(null to "Never") + Repeat.entries.map { it to it.name }, repeat, onRepeat)
        if (repeat == null) return@FormFlow
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("every", style = words, color = muted)
            BarIcon(Lucide.Minus, "Fewer", enabled = every > 1) { onEvery(every - 1) }
            Text(plural(every, repeat.unit), style = words)
            BarIcon(Lucide.Plus, "More", enabled = every < MOST_EVERY) { onEvery(every + 1) }
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("until", style = words, color = muted)
            DateField("Until", until, onUntil, placeholder = "Forever", onClear = { onUntil(null) })
        }
    }
}
