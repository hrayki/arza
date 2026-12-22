import com.ncorti.ktfmt.gradle.tasks.KtfmtBaseTask
import groovy.json.JsonSlurper
import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
    id("com.ncorti.ktfmt.gradle")
}

ktfmt {
    kotlinLangStyle()
    maxWidth.set(140)
}

tasks.withType<KtfmtBaseTask>().configureEach { exclude("**/data/Schema.kt") }

fun firebase(appId: String): Map<String, String> {
    val f = file("google-services.json")
    if (!f.exists()) return emptyMap()
    @Suppress("UNCHECKED_CAST") val root = JsonSlurper().parse(f) as Map<String, Any?>
    val project = root["project_info"] as Map<String, Any?>
    @Suppress("UNCHECKED_CAST")
    val client =
        (root["client"] as List<Map<String, Any?>>).firstOrNull {
            val info = it["client_info"] as Map<String, Any?>
            (info["android_client_info"] as Map<String, Any?>)["package_name"] == appId
        } ?: return emptyMap()
    @Suppress("UNCHECKED_CAST") val key = ((client["api_key"] as List<Map<String, Any?>>).first())["current_key"] as String
    return mapOf(
        "FIREBASE_PROJECT" to project["project_id"] as String,
        "FIREBASE_SENDER" to project["project_number"] as String,
        "FIREBASE_APP" to (client["client_info"] as Map<String, Any?>)["mobilesdk_app_id"] as String,
        "FIREBASE_KEY" to key,
    )
}

val signing =
    Properties().apply {
        val f = file(System.getenv("ARZA_ANDROID_SIGNING") ?: "${System.getProperty("user.home")}/.config/arza/android/keystore.properties")
        if (f.exists()) f.inputStream().use { load(it) }
    }

android {
    namespace = "app.arza"
    compileSdk = 37

    defaultConfig {
        applicationId = "app.arza"
        minSdk = 29
        targetSdk = 37
        val version = rootProject.file("../../VERSION").readText().trim()
        versionName = version
        versionCode = version.split(".").map { it.toInt() }.let { (major, minor, patch) -> major * 10000 + minor * 100 + patch }
    }

    signingConfigs {
        if (signing.getProperty("storeFile") != null) {
            create("release") {
                storeFile = file(signing.getProperty("storeFile"))
                storePassword = signing.getProperty("storePassword")
                keyAlias = signing.getProperty("keyAlias")
                keyPassword = signing.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            signingConfigs.findByName("release")?.let { signingConfig = it }
            buildConfigField("String", "DEFAULT_SERVER", "\"\"")
            firebase("app.arza")
                .withDefault { "" }
                .let { fb ->
                    listOf("FIREBASE_PROJECT", "FIREBASE_SENDER", "FIREBASE_APP", "FIREBASE_KEY").forEach {
                        buildConfigField("String", it, "\"${fb.getValue(it)}\"")
                    }
                }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
        debug {
            applicationIdSuffix = ".dev"
            buildConfigField("String", "DEFAULT_SERVER", "\"http://localhost:7700\"")
            firebase("app.arza.dev")
                .withDefault { "" }
                .let { fb ->
                    listOf("FIREBASE_PROJECT", "FIREBASE_SENDER", "FIREBASE_APP", "FIREBASE_KEY").forEach {
                        buildConfigField("String", it, "\"${fb.getValue(it)}\"")
                    }
                }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }
}

tasks.withType<Test>().configureEach { inputs.file("../../../testdata/quick-add.json") }

val releaseSigned = signing.getProperty("storeFile") != null

tasks
    .matching { it.name in setOf("packageRelease", "bundleRelease") }
    .configureEach {
        val signed = releaseSigned
        doFirst {
            if (!signed) {
                throw GradleException(
                    "A release build needs a signing key: point ARZA_ANDROID_SIGNING at a keystore.properties " +
                        "(storeFile, storePassword, keyAlias, keyPassword)"
                )
            }
        }
    }

dependencies {
    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    debugImplementation("androidx.compose.ui:ui-tooling")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.11.0")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.core:core-ktx:1.19.1")
    implementation("androidx.work:work-runtime-ktx:2.12.0")
    implementation("androidx.media3:media3-exoplayer:1.11.1")
    implementation("androidx.media3:media3-session:1.11.1")
    implementation("androidx.media3:media3-datasource-okhttp:1.11.1")
    implementation("com.squareup.okhttp3:okhttp:5.5.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.11.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    implementation("io.coil-kt.coil3:coil-compose:3.6.3")
    implementation("io.coil-kt.coil3:coil-network-okhttp:3.6.3")
    implementation("io.coil-kt.coil3:coil-svg:3.6.3")
    implementation(platform("com.google.firebase:firebase-bom:35.0.0"))
    implementation("com.google.firebase:firebase-messaging")
    implementation("com.google.firebase:firebase-installations")
}
