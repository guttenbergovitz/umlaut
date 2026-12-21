package admin

// loginView is what the sign-in page shows: the login the viewer typed, and an error if any.
// The password is never echoed back.
type loginView struct {
	Login string
	Error string
}
