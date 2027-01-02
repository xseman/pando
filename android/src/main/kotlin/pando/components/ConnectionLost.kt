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
import pando.data.Remote

/** That the machine is out of reach, and why, while the phone tries again. */
@Composable
fun ConnectionLost(remote: Remote) {
	ListItem(
		headlineContent = { Text("No connection to ${remote.host}") },
		supportingContent = { Text(remote.lost.orEmpty()) },
		trailingContent = { CircularProgressIndicator(Modifier.size(24.dp)) },
		colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.errorContainer),
	)
}
