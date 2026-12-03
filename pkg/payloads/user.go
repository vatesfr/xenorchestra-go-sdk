package payloads

// UserPermission is the global permission level of a user.
type UserPermission string

const (
	// UserPermissionNone is a regular user, with only the rights granted by ACLs.
	UserPermissionNone UserPermission = "none"
	// UserPermissionAdmin is an administrator.
	UserPermissionAdmin UserPermission = "admin"
)

// User is the REST user object (schema Unbrand_XoUser_). It is distinct from
// the v1 JSON-RPC client.User, which has a different shape.
//
// User IDs are strings. A user id may be a real user UUID or the "me" alias,
// which the API resolves to the currently authenticated user.
type User struct {
	ID            string            `json:"id"`
	Username      string            `json:"username,omitempty"`
	Email         string            `json:"email"`
	Firstname     string            `json:"firstname,omitempty"`
	Lastname      string            `json:"lastname,omitempty"`
	Permission    UserPermission    `json:"permission"`
	Groups        []string          `json:"groups"`
	AuthProviders map[string]string `json:"authProviders,omitempty"`
	Preferences   UserPreferences   `json:"preferences"`
}

// UserPreferences are the preferences of a user, as returned by the API.
type UserPreferences struct {
	UserPreferencesUpdate
	// OTP is the TOTP secret, obfuscated by the API; empty when OTP is
	// disabled. It cannot be changed through UpdateUserRequest.
	OTP string `json:"otp,omitempty"`
}

// UserPreferencesUpdate are the user preferences that can be set through
// UpdateUserRequest.
type UserPreferencesUpdate struct {
	// DefaultHomeFilters maps an object type to the name of its default
	// filter on the home page.
	DefaultHomeFilters map[string]string `json:"defaultHomeFilters,omitempty"`
	// Filters maps an object type to the user's saved filters (name to filter).
	Filters       map[string]map[string]string `json:"filters,omitempty"`
	SSHKeys       []SSHKey                     `json:"sshKeys,omitempty"`
	XSCredentials *XSCredentials               `json:"xsCredentials,omitempty"`
}

// SSHKey is an SSH key stored in the user's preferences.
type SSHKey struct {
	Title string `json:"title"`
	Key   string `json:"key"`
}

// XSCredentials are the XenServer credentials stored in the user's preferences.
type XSCredentials struct {
	Username string `json:"username"`
	// APIKey is obfuscated by the API. Sending the obfuscated value back
	// keeps the stored key unchanged.
	APIKey string `json:"apikey"`
}

// AuthClient identifies the client a token is bound to, if any.
type AuthClient struct {
	ID string `json:"id"`
}

// UserAuthenticationToken is one authentication token
// (schema Unbrand_XoAuthenticationToken_).
//
// ID is the token secret value. The REST API does not expose a route to
// delete a token; to expire one early, create a token again with the same
// Client.ID and a short ExpiresIn (see User.CreateAuthenticationToken).
type UserAuthenticationToken struct {
	ID          string             `json:"id"`
	UserID      string             `json:"user_id"`
	Description string             `json:"description,omitempty"`
	Client      *AuthClient        `json:"client,omitempty"`
	CreatedAt   APITime            `json:"created_at"`
	Expiration  APITime            `json:"expiration"`
	LastUses    map[string]LastUse `json:"last_uses,omitempty"`
}

// LastUse records the last time a token was used from a given source address.
type LastUse struct {
	Timestamp APITime `json:"timestamp"`
}

// CreateAuthTokenRequest is the body for POST /users/{id}/authentication_tokens.
type CreateAuthTokenRequest struct {
	Description string      `json:"description,omitempty"`
	Client      *AuthClient `json:"client,omitempty"`
	// ExpiresIn is a duration such as "1 hour" or "30 minutes", at least
	// 1 minute. When empty the server default is used.
	ExpiresIn string `json:"expiresIn,omitempty"`
}

// CreateAuthTokenResponse is the 201 body returned by
// POST /users/{id}/authentication_tokens: the created token.
type CreateAuthTokenResponse struct {
	Token UserAuthenticationToken `json:"token"`
}

// CreateUserRequest is the body for POST /users. Name and Password are
// required.
type CreateUserRequest struct {
	Name       string         `json:"name"`
	Password   string         `json:"password"`
	Username   string         `json:"username,omitempty"`
	Firstname  string         `json:"firstname,omitempty"`
	Lastname   string         `json:"lastname,omitempty"`
	Permission UserPermission `json:"permission,omitempty"`
}

// CreateUserResponse is the 201 body returned by POST /users.
type CreateUserResponse struct {
	ID string `json:"id"`
}

// UpdateUserRequest is the body for PATCH /users/{id}. All fields are
// optional; only the provided ones are updated. Firstname, Lastname and
// Username are pointers so that they can be cleared by pointing to "".
type UpdateUserRequest struct {
	Firstname  *string        `json:"firstname,omitempty"`
	Lastname   *string        `json:"lastname,omitempty"`
	Name       string         `json:"name,omitempty"`
	Username   *string        `json:"username,omitempty"`
	Password   string         `json:"password,omitempty"`
	Permission UserPermission `json:"permission,omitempty"`
	// Preferences, when set, replaces all the user's preferences except OTP:
	// a preference left out is removed. To change one preference, start from
	// User.Preferences.UserPreferencesUpdate.
	Preferences *UserPreferencesUpdate `json:"preferences,omitempty"`
}
