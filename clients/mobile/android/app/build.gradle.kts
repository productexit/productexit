import com.android.build.api.variant.BuildConfigField
import java.net.URI
import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

android {
    namespace = "com.productexit.app"
    compileSdk {
        version = release(37) { minorApiLevel = 1 }
    }

    defaultConfig {
        applicationId = "com.productexit.app"
        // 26 (Android 8): java.time without desugaring, and adaptive icons everywhere.
        minSdk = 26
        // 37 puts the local network behind a runtime permission, which would
        // block the dev API at 10.0.2.2. Raise it together with that prompt.
        targetSdk = 36
        versionCode = 1
        versionName = "1.0.0"
    }

    // The upload key stays outside the repository: README.md, "Release".
    val signing = providers.gradleProperty("productexit.signing").orNull?.let { path ->
        Properties().apply { file(path).inputStream().use(::load) }
    }
    if (signing != null) {
        signingConfigs.create("upload") {
            storeFile = file(signing.getProperty("storeFile"))
            storePassword = signing.getProperty("storePassword")
            keyAlias = signing.getProperty("keyAlias")
            keyPassword = signing.getProperty("keyPassword")
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("upload")
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    lint {
        warningsAsErrors = false
        abortOnError = true
        // Versions are raised on purpose, and targetSdk is explained above.
        disable += listOf("GradleDependency", "NewerVersionAvailable", "AndroidGradlePluginVersion", "OldTargetApi")
    }
}

/**
 * The release API origin. There is no default: a release must say which server it
 * talks to. A ValueSource, so that only building a release evaluates (and can fail) it.
 */
abstract class ReleaseApiBaseUrl : ValueSource<String, ReleaseApiBaseUrl.Parameters> {
    interface Parameters : ValueSourceParameters {
        val value: Property<String>
    }

    override fun obtain(): String {
        val value = parameters.value.orNull?.trim().orEmpty()
        val help = "Pass the production API origin, for example -Pproductexit.apiBaseUrl=https://api.example.com"
        if (value.isEmpty()) throw GradleException("A release build needs the Gradle property 'productexit.apiBaseUrl'. $help")
        val uri = runCatching { URI(value) }.getOrNull()
        val isOrigin = uri != null && uri.scheme == "https" && !uri.host.isNullOrBlank() && uri.userInfo == null &&
            uri.path in listOf("", "/") && uri.query == null && uri.fragment == null
        if (!isOrigin) throw GradleException("'productexit.apiBaseUrl' must be an https origin with no path, but is '$value'. $help")
        return "https://${uri!!.authority}"
    }
}

androidComponents {
    onVariants { variant ->
        val url = if (variant.buildType == "release") {
            providers.of(ReleaseApiBaseUrl::class.java) {
                parameters.value.set(providers.gradleProperty("productexit.apiBaseUrl"))
            }
        } else {
            // Cleartext is allowed for local hosts only (src/debug/res/xml/network_security_config.xml).
            providers.gradleProperty("productexit.debugApiBaseUrl").orElse("http://10.0.2.2:8080")
        }
        variant.buildConfigFields!!.put("API_BASE_URL", url.map { BuildConfigField("String", "\"$it\"", null) })
    }
}

dependencies {
    implementation(platform(libs.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.browser)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.navigation.compose)
    implementation(libs.coil.compose)
    implementation(libs.coil.network.okhttp)
    implementation(libs.commonmark)
    implementation(libs.commonmark.autolink)
    implementation(libs.commonmark.strikethrough)
    implementation(libs.commonmark.tables)
    implementation(libs.compose.foundation)
    // Frozen, but complete. R8 keeps only the icons used.
    implementation(libs.compose.icons)
    implementation(libs.compose.material3)
    implementation(libs.compose.ui)
    implementation(libs.compose.ui.tooling.preview)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    implementation(libs.okhttp.coroutines)
    debugImplementation(libs.compose.ui.tooling)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.mockwebserver)
}
