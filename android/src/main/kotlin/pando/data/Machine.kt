package pando.data

/** What a machine has: its sessions, the checkouts of its projects in the user's order, and how pando is set up there. */
data class Machine(
	val sessions: List<Session>,
	val workspaces: List<Workspace>,
	val setup: Setup,
)
