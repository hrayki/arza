package app.arza.ui

import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.arza.R
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.SignInRequest
import app.arza.data.VerifyTOTPRequest
import app.arza.data.attempt
import kotlinx.coroutines.launch
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

private enum class SignInStep {
    Name,
    Code,
    Recovery,
}

@Composable
fun SignInScreen() {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val focus = LocalFocusManager.current

    val expired = remember { app.session.state.value.expired }
    var serverUrl by rememberSaveable { mutableStateOf(app.session.state.value.serverUrl) }
    var username by rememberSaveable { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var challenge by remember { mutableStateOf("") }
    var recovery by remember { mutableStateOf(false) }
    var code by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var asks by remember { mutableStateOf(false) }
    val asked = if (challenge.isEmpty()) SignInStep.Name else if (recovery) SignInStep.Recovery else SignInStep.Code
    val ready =
        if (asked == SignInStep.Name) serverUrl.isNotBlank() && username.isNotBlank() && password.isNotEmpty() else code.isNotBlank()

    fun startAgain() {
        challenge = ""
        code = ""
        error = ""
        recovery = false
    }
    BackHandler(enabled = asked != SignInStep.Name, onBack = ::startAgain)

    fun signIn() {
        asks = false
        busy = true
        error = ""
        scope.launch {
            attempt {
                val server = app.api.at(serverUrl)
                if (challenge.isEmpty()) {
                    val res = server.signIn(SignInRequest(username = username.trim(), password = password))
                    val token = res.token
                    if (token != null) app.signedIn(serverUrl, token, res.username.orEmpty()) else challenge = res.challengeToken.orEmpty()
                } else {
                    val res = server.verifyTOTP(VerifyTOTPRequest(challengeToken = challenge, code = code.trim()))
                    app.signedIn(serverUrl, res.token, res.username)
                }
            }
                .onFailure { error = signInError(it, asked) }
            busy = false
        }
    }

    fun submit() {
        if (busy || !ready) return
        focus.clearFocus()
        if (app.wordsBelongTo(serverUrl)) signIn() else asks = true
    }

    Column(
        Modifier.fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .safeDrawingPadding()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Column(Modifier.widthIn(max = 400.dp).padding(top = 72.dp, bottom = 32.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Column(Modifier.fillMaxWidth().padding(bottom = 8.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Image(painterResource(R.drawable.seal), null, Modifier.size(56.dp).shadow(8.dp, CircleShape))
                Text(
                    if (asked == SignInStep.Name) "Sign in to Arza" else "Two-factor sign-in",
                    style = MaterialTheme.typography.headlineLarge,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(top = 14.dp).semantics { heading() },
                )
            }
            if (expired && asked == SignInStep.Name) NoticeBox("Your session ended. Sign in again to go on.")
            WaitingWords()
            if (asked == SignInStep.Name) {
                Labelled("Server address") {
                    Field(
                        serverUrl,
                        { serverUrl = it },
                        "Server address",
                        Modifier.fillMaxWidth(),
                        placeholder = "arza.example.com",
                        keyboardOptions =
                            KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next),
                    )
                    if (isUnencryptedRemote(serverUrl))
                        Text(
                            "This address isn't encrypted: your password and library would cross the network readable. " +
                                "Use https:// unless the server is on your own network.",
                            style = MaterialTheme.typography.bodySmall,
                            color = LocalArzaColors.current.rubric,
                            modifier = Modifier.padding(top = 6.dp),
                        )
                }
                Labelled("Username") {
                    Field(
                        username,
                        { username = it },
                        "Username",
                        Modifier.fillMaxWidth().semantics { contentType = ContentType.Username },
                        placeholder = "",
                        keyboardOptions =
                            KeyboardOptions(KeyboardCapitalization.None, autoCorrectEnabled = false, imeAction = ImeAction.Next),
                    )
                }
                Labelled("Password") { PasswordField(password, { password = it }, ::submit) }
            } else
                Labelled(if (asked == SignInStep.Recovery) "Recovery code" else "Code from your authenticator app") {
                    val first = remember { FocusRequester() }
                    LaunchedEffect(asked) { first.requestFocus() }
                    Field(
                        code,
                        { code = it },
                        if (asked == SignInStep.Recovery) "Recovery code" else "Code from your authenticator app",
                        Modifier.fillMaxWidth().focusRequester(first).semantics { contentType = ContentType.SmsOtpCode },
                        placeholder = if (asked == SignInStep.Recovery) "xxxxx-xxxxx" else "123456",
                        keyboardOptions =
                            KeyboardOptions(
                                autoCorrectEnabled = false,
                                keyboardType = if (asked == SignInStep.Recovery) KeyboardType.Ascii else KeyboardType.Number,
                                imeAction = ImeAction.Go,
                            ),
                        keyboardActions = KeyboardActions(onGo = { submit() }),
                    )
                }
            if (error.isNotEmpty())
                Text(
                    error,
                    color = LocalArzaColors.current.rubric,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                )
            MainButton(::submit, Modifier.fillMaxWidth(), enabled = !busy && ready) {
                Text(
                    when {
                        asked == SignInStep.Name -> if (busy) "Signing in…" else "Sign in"
                        busy -> "Checking…"
                        else -> "Continue"
                    }
                )
            }
            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                if (asked == SignInStep.Name)
                    Text(
                        "Forgot your password? Run arza reset-password on the server for a reset link.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = LocalArzaColors.current.mutedText,
                        textAlign = TextAlign.Center,
                    )
                else {
                    QuietButton({
                        recovery = !recovery
                        code = ""
                        error = ""
                    }) {
                        Text(if (recovery) "Use the authenticator app instead" else "Lost your phone? Use a recovery code")
                    }
                    QuietButton(::startAgain) { Text("Back to sign in") }
                }
            }
        }
    }
    if (asks) OtherServer(onCancel = { asks = false }, onGo = ::signIn)
}

@Composable
private fun Labelled(label: String, content: @Composable ColumnScope.() -> Unit) = Column {
    Text(label, style = MaterialTheme.typography.labelLarge, modifier = Modifier.padding(bottom = 6.dp).clearAndSetSemantics {})
    content()
}

@Composable
private fun PasswordField(value: String, onChange: (String) -> Unit, onGo: () -> Unit) {
    var shown by remember { mutableStateOf(false) }
    Field(
        value,
        onChange,
        "Password",
        Modifier.fillMaxWidth().semantics { contentType = ContentType.Password },
        placeholder = "",
        keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Password, imeAction = ImeAction.Go),
        keyboardActions = KeyboardActions(onGo = { onGo() }),
        hidden = !shown,
        end = {
            BarIcon(if (shown) Lucide.EyeOff else Lucide.Eye, if (shown) "Hide the password" else "Show the password") { shown = !shown }
        },
    )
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
                QuietButton(onClick = { copy() }) { Text("Download a copy") }
                QuietButton(onClick = onGo) { Text("Drop them and sign in", color = LocalArzaColors.current.rubric) }
                QuietButton(onClick = onCancel) { Text("Cancel") }
            }
        },
    )
}

private fun signInError(e: Throwable, asked: SignInStep): String =
    when {
        e is ApiException && e.code == 401 -> if (asked == SignInStep.Name) "Wrong username or password" else "That code isn't right"
        e is ApiException && e.code == 429 -> "Too many tries. Wait a minute and try again."
        e is ApiException -> "The server answered ${e.code}"
        e is IllegalArgumentException -> "That isn't a server address"
        else -> "The server can't be reached at that address"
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
