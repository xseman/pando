package pando.components

import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

/** That machine [host] is out of reach, and [why], while the phone tries again. */
@Composable
fun ConnectionLost(host: String, why: String) {
	ListItem(
		headlineContent = { Text("No connection to $host") },
		supportingContent = { Text(why) },
		trailingContent = { CircularProgressIndicator(Modifier.size(24.dp)) },
		colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.errorContainer),
	)
}
