plugins {
	id("com.android.application") version "9.5.3"
	id("org.jetbrains.kotlin.plugin.compose") version "2.4.21"
}

// The release workflow sets both, a build by hand neither.
val version = providers.environmentVariable("PANDO_VERSION").getOrElse("0.0.1")
val keystore = providers.environmentVariable("PANDO_KEYSTORE").orNull

android {
	namespace = "pando"

	compileSdk {
		version = release(37) {
			minorApiLevel = 1
		}
	}

	defaultConfig {
		applicationId = "io.github.xseman.pando"
		minSdk = 31 // the colors of the phone's wallpaper
		targetSdk = 36
		versionCode = version.split(".").fold(0) { code, part -> code * 1000 + part.toInt() } // 0.24.1 is 24001
		versionName = version
	}

	signingConfigs {
		if (keystore != null) {
			create("release") {
				storeFile = file(keystore)
				storePassword = System.getenv("PANDO_KEYSTORE_PASSWORD")
				keyAlias = "pando"
				keyPassword = storePassword
			}
		}
	}

	buildTypes {
		release {
			isMinifyEnabled = true
			isShrinkResources = true
			proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
			signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
		}
	}
}

dependencies {
	implementation(platform("androidx.compose:compose-bom:2026.12.00"))
	implementation("androidx.compose.material3:material3")
	implementation("androidx.activity:activity-compose:1.13.1")
	implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1")
	testImplementation(kotlin("test-junit"))
	testImplementation("org.json:json:20261213") // which Android has only on a phone
}

// make runs Gradle quiet, which says only how many tests failed.
tasks.withType<Test>().configureEach {
	testLogging.quiet {
		events("failed")
		setExceptionFormat("full")
	}
}
