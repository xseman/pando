import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
	kotlin("jvm")
}

java.sourceCompatibility = JavaVersion.VERSION_17
kotlin.compilerOptions.jvmTarget = JvmTarget.JVM_17

dependencies {
	val version = "1.8.0"

	implementation("com.pinterest.ktlint:ktlint-cli-ruleset-core:$version")
	runtimeOnly("com.pinterest.ktlint:ktlint-cli:$version")
	testImplementation("com.pinterest.ktlint:ktlint-rule-engine:$version")
	testImplementation("com.pinterest.ktlint:ktlint-ruleset-standard:$version")
	testImplementation(kotlin("test-junit"))
}

// or Java 24 and newer warns of the parser ktlint brings
val quiet = listOf("-XX:+IgnoreUnrecognizedVMOptions", "--sun-misc-unsafe-memory-access=allow")

tasks.test {
	jvmArgs(quiet)
}

// ktlint with these rules over all the Kotlin of android/, as .editorconfig has it
for ((name, flags) in mapOf("ktlint" to emptyList(), "ktlintFormat" to listOf("--format"))) {
	tasks.register<JavaExec>(name) {
		workingDir = rootDir
		classpath = sourceSets.main.get().runtimeClasspath
		mainClass = "com.pinterest.ktlint.Main"
		jvmArgs(quiet)
		args = flags + listOf("--relative", "**/*.kt", "**/*.kts", "!**/build/**")
	}
}
