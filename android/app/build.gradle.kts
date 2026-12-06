plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val goAar = file("libs/openrtc-mobile.aar")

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
        versionCode = 1
        versionName = "0.1.0"

        // The gomobile AAR ships these two ABIs.
        ndk {
            abiFilters += listOf("arm64-v8a", "x86_64")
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
