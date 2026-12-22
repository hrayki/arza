package app.arza.ui

import android.net.Uri
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.SignInRequest
import app.arza.data.VerifyTOTPRequest
import app.arza.data.attempt
import kotlinx.coroutines.launch
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

@Composable
fun SignInScreen() {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()

    val expired = remember { app.session.state.value.expired }
    var serverUrl by remember { mutableStateOf(app.session.state.value.serverUrl) }
    var username by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var challenge by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var asks by remember { mutableStateOf(false) }

    fun signIn() {
        asks = false
        busy = true
        error = ""
        scope.launch {
            attempt {
                val server = app.api.at(serverUrl)
                if (challenge.isBlank()) {
                    val res = server.signIn(SignInRequest(username = username.trim(), password = password))
                    val token = res.token
                    if (token != null) app.signedIn(serverUrl, token, res.username.orEmpty()) else challenge = res.challengeToken.orEmpty()
                } else {
                    val res = server.verifyTOTP(VerifyTOTPRequest(challengeToken = challenge, code = code.trim()))
                    app.signedIn(serverUrl, res.token, res.username)
                }
            }
                .onFailure { error = signInError(it) }
            busy = false
        }
    }

    fun submit() {
        if (busy) return
        if (app.wordsBelongTo(serverUrl)) signIn() else asks = true
    }

    Surface(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier.fillMaxSize().statusBarsPadding().imePadding().verticalScroll(rememberScrollState()).padding(24.dp),
            verticalArrangement = Arrangement.Center,
        ) {
            Text("Arza", style = MaterialTheme.typography.headlineMedium)
            Spacer(Modifier.height(6.dp))
            Text("Sign in to your server", style = MaterialTheme.typography.bodyMedium, color = LocalArzaColors.current.mutedText)
            if (expired) {
                Spacer(Modifier.height(12.dp))
                Text(
                    "Your session ended. Sign in again.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = LocalArzaColors.current.rubric,
                )
            }
            WaitingWords(Modifier.padding(top = 16.dp))
            Spacer(Modifier.height(24.dp))

            if (challenge.isBlank()) {
                OutlinedTextField(
                    value = serverUrl,
                    onValueChange = { serverUrl = it },
                    label = { Text("Server address") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false),
                    modifier = Modifier.fillMaxWidth(),
                )
                if (isUnencryptedRemote(serverUrl)) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "This address isn't encrypted: your password and library would cross the network readable. " +
                            "Use https:// unless the server is on your own network.",
                        style = MaterialTheme.typography.bodySmall,
                        color = LocalArzaColors.current.rubric,
                    )
                }
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = username,
                    onValueChange = { username = it },
                    label = { Text("Username") },
                    singleLine = true,
                    keyboardOptions =
                        KeyboardOptions(
                            capitalization = KeyboardCapitalization.None,
                            keyboardType = KeyboardType.Email,
                            autoCorrectEnabled = false,
                        ),
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    label = { Text("Password") },
                    singleLine = true,
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions =
                        KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false, imeAction = ImeAction.Go),
                    keyboardActions = KeyboardActions(onGo = { submit() }),
                    modifier = Modifier.fillMaxWidth(),
                )
            } else {
                OutlinedTextField(
                    value = code,
                    onValueChange = { code = it },
                    label = { Text("Two-factor code") },
                    singleLine = true,
                    keyboardOptions =
                        KeyboardOptions(keyboardType = KeyboardType.Number, autoCorrectEnabled = false, imeAction = ImeAction.Go),
                    keyboardActions = KeyboardActions(onGo = { submit() }),
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            if (error.isNotBlank()) {
                Spacer(Modifier.height(10.dp))
                Text(error, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            }

            Spacer(Modifier.height(20.dp))
            Button(
                enabled = !busy,
                modifier = Modifier.fillMaxWidth(),
                onClick = ::submit,
            ) {
                Text(if (busy) "Signing in…" else if (challenge.isBlank()) "Sign in" else "Verify")
            }
        }
    }
    if (asks) OtherServer(onCancel = { asks = false }, onGo = ::signIn)
}

@Composable
private fun OtherServer(onCancel: () -> Unit, onGo: () -> Unit) {
    val app = LocalContext.current.arza
    val session by app.session.state.collectAsState()
    val words = remember { unsavedWords(app) }
    val copy = rememberCopyOfWords()
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Sign in to another server?", style = MaterialTheme.typography.titleLarge) },
        text = { Text("Your last words in ${namesOf(words)} belong to ${session.serverUrl}. Signing in here drops them.") },
        confirmButton = {
            Column(horizontalAlignment = Alignment.End) {
                TextButton(onClick = { copy() }) { Text("Download a copy") }
                TextButton(onClick = onGo) { Text("Drop them and sign in", color = LocalArzaColors.current.rubric) }
                TextButton(onClick = onCancel) { Text("Cancel") }
            }
        },
    )
}

private fun signInError(e: Throwable): String =
    when {
        e is ApiException && e.code == 401 -> "Wrong username, password or code"
        e is ApiException && e.code == 429 -> "Too many tries. Wait a minute and try again."
        e is ApiException -> "The server answered ${e.code}"
        e is IllegalArgumentException -> "That isn't a server address"
        else -> "Couldn't reach the server"
    }

fun isUnencryptedRemote(address: String): Boolean {
    val url = address.trim().toHttpUrlOrNull() ?: return false
    if (url.scheme != "http") return false
    val host = url.host.lowercase()
    if (host == "localhost" || host.endsWith(".local") || host.endsWith(".lan") || host.endsWith(".home.arpa")) return false
    val parts = host.split(".").mapNotNull { it.toIntOrNull() }
    if (parts.size == 4) {
        val (a, b) = parts
        return !(a == 10 ||
            a == 127 ||
            (a == 172 && b in 16..31) ||
            (a == 192 && b == 168) ||
            (a == 100 && b in 64..127) ||
            (a == 169 && b == 254))
    }
    if (host.contains(":")) return !(host == "::1" || host.startsWith("fc") || host.startsWith("fd") || host.startsWith("fe80"))
    return true
}
