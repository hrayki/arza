package app.arza.ui

import androidx.compose.ui.graphics.vector.ImageVector

enum class SettingPart(val title: String, val icon: ImageVector) {
    Phone("This phone", Lucide.Smartphone),
    You("You", Lucide.CircleUserRound),
    Look("Look and time", Lucide.SunMoon),
    Ai("Your AI", Lucide.Waypoints),
    Copies("Import and export", Lucide.HardDriveDownload),
    Server("This server", Lucide.Server),
}

enum class SettingRow(val part: SettingPart, val label: String, val words: String, val web: String? = null) {
    Backup(SettingPart.Phone, "Camera backup", "photos videos upload roll wi-fi"),
    Notifications(SettingPart.Phone, "Notifications", "reminders alerts sound"),
    Music(SettingPart.Phone, "Music on this phone", "songs offline download keep space"),
    Username(SettingPart.You, "Username", "account name server address sign out log out"),
    Password(SettingPart.You, "Password", "account change", "password"),
    TwoFactor(SettingPart.You, "Two-factor sign-in", "2fa totp authenticator code recovery security", "two-factor"),
    Devices(SettingPart.You, "Where you're signed in", "sessions devices browsers phones sign out everywhere"),
    Theme(SettingPart.Look, "Theme", "light dark colour appearance mode"),
    TimeZone(SettingPart.Look, "Time zone", "clock reminders"),
    Connect(SettingPart.Ai, "Connect an AI app", "mcp claude chatgpt codex cursor address", "connect"),
    Tokens(SettingPart.Ai, "Tokens", "mcp api key script new revoke", "tokens"),
    Copy(SettingPart.Copies, "Download a backup", "export zip save", "backup"),
    Readable(SettingPart.Copies, "Download a readable copy", "export zip markdown ics", "readable"),
    Import(SettingPart.Copies, "Import a backup", "restore upload zip move", "import"),
    Updates(SettingPart.Server, "Updates", "version release new"),
    AiUpdates(SettingPart.Server, "AI clients can install updates", "version release permission"),
    Storage(SettingPart.Server, "Where files are kept", "disk bucket s3 storage");

    fun answers(asked: String): Boolean {
        val text = "$label $words ${part.title}".lowercase()
        return asked.trim().lowercase().split(' ').all { it in text }
    }
}
