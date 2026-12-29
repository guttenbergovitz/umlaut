package admin

// shownTime writes a moment for people; shownSecond does so where the order within a minute matters.
const (
	shownTime   = "2 Jan 2006, 15:04 UTC"
	shownSecond = "2 Jan 2006, 15:04:05 UTC"
)

// loginView is what the sign-in page shows: the login the viewer typed, and an error if any.
// The password is never echoed back.
type loginView struct {
	Login string
	Error string
	// SSO shows the single sign-on button.
	SSO bool
	// Reset shows the way to the password reset.
	Reset bool
}
