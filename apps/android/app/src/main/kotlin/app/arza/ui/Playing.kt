package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Slider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SeekLine(at: Long, length: Long, ink: Color, track: Color, label: String, modifier: Modifier = Modifier, onSeek: (Long) -> Unit) {
    var held by remember(length) { mutableStateOf<Float?>(null) }
    val part = held ?: if (length > 0) (at.toFloat() / length).coerceIn(0f, 1f) else 0f
    Slider(
        value = part,
        onValueChange = { held = it },
        onValueChangeFinished = {
            held?.let { onSeek((it * length).toLong()) }
            held = null
        },
        thumb = { Box(Modifier.size(16.dp).clip(CircleShape).background(ink)) },
        track = {
            Box(Modifier.fillMaxWidth().height(4.dp).clip(CircleShape).background(track.copy(alpha = 0.35f))) {
                Box(Modifier.fillMaxWidth(part).height(4.dp).background(ink))
            }
        },
        modifier =
            modifier.height(40.dp).semantics {
                contentDescription = label
                stateDescription = "${formatDurationMs((part * length).toLong())} of ${formatDurationMs(length)}"
            },
    )
}
