package pando.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext

/** Material's look in the colors of the phone's wallpaper. */
@Composable
fun PandoTheme(content: @Composable () -> Unit) {
	val context = LocalContext.current
	val colors = if (isSystemInDarkTheme()) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)

	MaterialTheme(colorScheme = colors, content = content)
}
