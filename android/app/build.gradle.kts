plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val goAar = file("libs/openrtc-mobile.aar")

val appVersionName = providers.gradleProperty("openrtcVersionName").orNull
    ?: "0.1.0"
val appVersionCode = providers.gradleProperty("openrtcVersionCode").orNull
    ?.toIntOrNull()
    ?: 1

// Optional release signing. The release workflow decodes a keystore from
// repository secrets and exports these variables. Local builds without them
// fall back to the debug key so `assembleRelease` still produces something
// installable for testing.
val releaseKeystorePath = System.getenv("OPENRTC_KEYSTORE_PATH")
val releaseKeystorePassword = System.getenv("OPENRTC_KEYSTORE_PASSWORD")
val releaseKeyAlias = System.getenv("OPENRTC_KEY_ALIAS")
val releaseKeyPassword = System.getenv("OPENRTC_KEY_PASSWORD")
val hasReleaseSigning = !releaseKeystorePath.isNullOrBlank() &&
    !releaseKeystorePassword.isNullOrBlank() &&
    !releaseKeyAlias.isNullOrBlank() &&
    !releaseKeyPassword.isNullOrBlank() &&
    file(releaseKeystorePath).exists()

// Build the gomobile AAR once, before the Android sources are compiled.
// Pass -PforceGoAar to rebuild it, or run scripts/build-android-aar.sh
// yourself and place the result in app/libs.
val buildGoAar = tasks.register<Exec>("buildGoAar") {
    val repositoryRoot = rootProject.projectDir.parentFile
    workingDir(repositoryRoot)
    commandLine("bash", "scripts/build-android-aar.sh")
    environment("OUT", goAar.absolutePath)
    if (System.getenv("TARGETS").isNullOrBlank()) {
        environment("TARGETS", "android/arm64,android/amd64")
    }
    doFirst {
        // The Gradle Android plugin knows the SDK and NDK paths even when
        // ANDROID_HOME / ANDROID_NDK_HOME are not exported in the shell.
        environment("ANDROID_HOME", android.sdkDirectory.absolutePath)
        environment("ANDROID_NDK_HOME", android.ndkDirectory.absolutePath)
    }
    onlyIf { !goAar.exists() || project.hasProperty("forceGoAar") }
}

tasks.named("preBuild").configure { dependsOn(buildGoAar) }

android {
    namespace = "com.leadrider.openrtc"
    compileSdk = 35
    ndkVersion = "27.2.12479018"

    defaultConfig {
        applicationId = "com.leadrider.openrtc"
        minSdk = 26
        targetSdk = 35
        versionCode = appVersionCode
        versionName = appVersionName

        // The gomobile AAR ships these two ABIs.
        ndk {
            abiFilters += listOf("arm64-v8a", "x86_64")
        }
    }

    signingConfigs {
        if (hasReleaseSigning) {
            create("release") {
                storeFile = file(releaseKeystorePath!!)
                storePassword = releaseKeystorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
        }
        release {
            isMinifyEnabled = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            signingConfig = if (hasReleaseSigning) {
                signingConfigs.getByName("release")
            } else {
                // Explicit dev fallback: release artifacts built without the
                // signing secrets are debug-signed and must not be published
                // as production builds.
                signingConfigs.getByName("debug")
            }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    packaging {
        resources.excludes += setOf(
            "META-INF/LICENSE*",
            "META-INF/NOTICE*",
            "META-INF/*.SF",
            "META-INF/*.DSA",
            "META-INF/*.RSA",
            "META-INF/versions/**/module-info.class",
        )
    }
}

dependencies {
    implementation(files(goAar))

    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.7")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.7")

    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")

    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")

    debugImplementation("androidx.compose.ui:ui-tooling")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
