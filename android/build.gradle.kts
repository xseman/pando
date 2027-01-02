plugins {
	id("com.android.application") version "9.5.3"
	id("org.jetbrains.kotlin.plugin.compose") version "2.4.21"
}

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
		versionCode = 1
		versionName = "1"
	}

	buildTypes {
		release {
			isMinifyEnabled = true
			isShrinkResources = true
			proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
			signingConfig = signingConfigs.getByName("debug") // installed by hand, from no store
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
