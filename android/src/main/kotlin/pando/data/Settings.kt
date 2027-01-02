package pando.data

import android.content.SharedPreferences
import androidx.core.content.edit

/** What the phone remembers, in [saved]. */
class Settings(private val saved: SharedPreferences) {
	/** The machine the user named, empty before the first. */
	var host: String
		get() = saved.getString("host", "").orEmpty()
		set(name) = saved.edit { putString("host", name) }

	/** The machines that let the phone in before. */
	var machines: Set<String>
		get() = saved.getStringSet("machines", null).orEmpty()
		set(names) = saved.edit { putStringSet("machines", names) }

	/** The rows folded the other way than at the daemon, whose folds are those of its TUIs. */
	var toggled: Set<String>
		get() = saved.getStringSet("toggled", null).orEmpty()
		set(rows) = saved.edit { putStringSet("toggled", rows) }
}
