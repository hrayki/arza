package app.arza.ui

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.QrCodeScanner
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import app.arza.arza
import app.arza.data.FoodDaySummary
import app.arza.data.FoodSearchResult
import java.time.LocalDate
import java.util.concurrent.Executors
import kotlin.math.roundToInt
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import zxingcpp.BarcodeReader

@Composable
fun FoodScreen() {
    val app = LocalContext.current.arza
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val today = remember { LocalDate.now().toString() }

    var day by remember { mutableStateOf<FoodDaySummary?>(null) }
    var query by remember { mutableStateOf("") }
    var results by remember { mutableStateOf<List<FoodSearchResult>>(emptyList()) }
    var scanning by remember { mutableStateOf(false) }
    var status by remember { mutableStateOf("") }

    fun reload() {
        scope.launch { runCatching { app.api.foodDay(today) }.onSuccess { day = it } }
    }

    LaunchedEffect(Unit) { reload() }

    val camPerm =
        rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
            if (granted) scanning = true else status = "Camera permission needed to scan barcodes"
        }

    if (scanning) {
        BarcodeScannerView(
            onFound = { code ->
                scanning = false
                status = "Looking up $code..."
                scope.launch {
                    runCatching { app.api.foodLookup(barcode = code) }
                        .onSuccess {
                            results = it
                            status = if (it.isEmpty()) "No product found for $code" else "Scanned $code"
                        }
                        .onFailure { status = it.message ?: "Lookup failed" }
                }
            },
            onCancel = { scanning = false },
        )
        return
    }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
        val left = ((day?.calorieTarget ?: 2000.0) - (day?.kcal ?: 0.0)).coerceAtLeast(0.0).roundToInt()
        Text("$left kcal left", style = MaterialTheme.typography.headlineMedium, color = LocalArzaColors.current.ochre)
        Text(
            "${day?.kcal?.roundToInt() ?: 0} / ${day?.calorieTarget?.roundToInt() ?: 2000} kcal · ${day?.protein?.roundToInt() ?: 0}g protein",
            style = MaterialTheme.typography.bodySmall,
            color = LocalArzaColors.current.mutedText,
        )
        Spacer(Modifier.height(12.dp))

        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                label = { Text("Search food or barcode") },
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            IconButton(
                onClick = {
                    if (ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
                        scanning = true
                    } else {
                        camPerm.launch(Manifest.permission.CAMERA)
                    }
                }
            ) {
                Icon(Icons.Default.QrCodeScanner, contentDescription = "Scan barcode")
            }
        }
        Spacer(Modifier.height(8.dp))
        Button(
            onClick = {
                if (query.isNotBlank()) {
                    scope.launch { runCatching { app.api.foodLookup(q = query) }.onSuccess { results = it } }
                }
            }
        ) {
            Text("Search")
        }

        if (status.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(status, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
        }

        Spacer(Modifier.height(12.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (results.isNotEmpty()) {
                items(results) { f ->
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Row(modifier = Modifier.fillMaxWidth().padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(f.name, style = MaterialTheme.typography.bodyMedium)
                                Text(
                                    "${f.kcal.roundToInt()} kcal · ${f.protein.roundToInt()}g P",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = LocalArzaColors.current.mutedText,
                                )
                            }
                            OutlinedButton(
                                onClick = {
                                    scope.launch {
                                        runCatching {
                                            app.api.createEntity(
                                                type = "meal",
                                                title = f.name,
                                                properties =
                                                    buildJsonObject {
                                                        put("date", today)
                                                        put("meal", "lunch")
                                                        put("kcal", f.kcal)
                                                        put("protein", f.protein)
                                                        put("carbs", f.carbs)
                                                        put("fat", f.fat)
                                                    },
                                            )
                                        }
                                        results = emptyList()
                                        query = ""
                                        reload()
                                    }
                                }
                            ) {
                                Text("Log")
                            }
                        }
                    }
                }
            }
            items(day?.meals.orEmpty()) { m ->
                Card(modifier = Modifier.fillMaxWidth()) {
                    Row(modifier = Modifier.fillMaxWidth().padding(12.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(m.title, style = MaterialTheme.typography.bodyMedium)
                        Text(m.properties["kcal"]?.toString()?.plus(" kcal") ?: "", style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
    }
}

@Composable
private fun BarcodeScannerView(onFound: (String) -> Unit, onCancel: () -> Unit) {
    val lifecycle = LocalLifecycleOwner.current
    val reader = remember { BarcodeReader() }
    val executor = remember { Executors.newSingleThreadExecutor() }
    var handled by remember { mutableStateOf(false) }

    Box(modifier = Modifier.fillMaxSize()) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { ctx ->
                val previewView = PreviewView(ctx)
                val future = ProcessCameraProvider.getInstance(ctx)
                future.addListener(
                    {
                        val provider = future.get()
                        val preview = Preview.Builder().build().also { it.surfaceProvider = previewView.surfaceProvider }
                        val analysis =
                            ImageAnalysis.Builder().setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST).build().also {
                                it.setAnalyzer(executor) { image ->
                                    if (!handled) {
                                        runCatching {
                                            val hits = reader.read(image)
                                            val text = hits.firstOrNull()?.text
                                            if (!text.isNullOrBlank()) {
                                                handled = true
                                                previewView.post { onFound(text) }
                                            }
                                        }
                                    }
                                    image.close()
                                }
                            }
                        runCatching {
                            provider.unbindAll()
                            provider.bindToLifecycle(lifecycle, CameraSelector.DEFAULT_BACK_CAMERA, preview, analysis)
                        }
                    },
                    ContextCompat.getMainExecutor(ctx),
                )
                previewView
            },
        )
        Button(onClick = onCancel, modifier = Modifier.align(Alignment.BottomCenter).padding(24.dp)) { Text("Cancel") }
    }
}
