package payloads

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserAuthenticationTokenUnmarshal(t *testing.T) {
	// Shape of a real XOA response; the token id is a dummy value.
	//nolint:gosec // dummy token
	tokenJSON := `{
		"id": "dummy-token-id",
		"user_id": "3697f922-5c92-47df-94a9-5f7e2a10e2de",
		"description": "xoctx",
		"created_at": 1791538369597,
		"expiration": 1807221599016,
		"last_uses": {
			"::ffff:10.200.200.165": { "timestamp": 1791552191854 }
		}
	}`

	var token UserAuthenticationToken
	require.NoError(t, json.Unmarshal([]byte(tokenJSON), &token))

	assert.Equal(t, "dummy-token-id", token.ID)
	assert.Equal(t, "3697f922-5c92-47df-94a9-5f7e2a10e2de", token.UserID)
	assert.Equal(t, "xoctx", token.Description)
	assert.Nil(t, token.Client)

	// created_at / expiration are ms timestamps; APITime must parse them.
	assert.Equal(t, int64(1791538369597), token.CreatedAt.Time().UnixMilli())
	assert.Equal(t, int64(1807221599016), token.Expiration.Time().UnixMilli())

	require.Len(t, token.LastUses, 1)
	assert.Equal(t, int64(1791552191854), token.LastUses["::ffff:10.200.200.165"].Timestamp.Time().UnixMilli())
}

func TestUserAuthenticationTokenClient(t *testing.T) {
	var token UserAuthenticationToken
	require.NoError(t, json.Unmarshal([]byte(`{
		"id": "WrEaG80poxXW8TqtRjqd7REdclCMVCYAnzUZQDlQoys",
		"user_id": "3697f922-5c92-47df-94a9-5f7e2a10e2de",
		"description": "Mozilla/5.0 Firefox/159.0",
		"client": { "id": "467kggatw7t" },
		"created_at": 1793875480133,
		"expiration": 1796467480133
	}`), &token))

	require.NotNil(t, token.Client)
	assert.Equal(t, "467kggatw7t", token.Client.ID)
	assert.Empty(t, token.LastUses)
}

func TestUpdateUserRequestMarshal(t *testing.T) {
	firstname, empty := "Jean", ""

	data, err := json.Marshal(UpdateUserRequest{Firstname: &firstname}) //nolint:gosec // no secret
	require.NoError(t, err)
	assert.Equal(t, `{"firstname":"Jean"}`, string(data), "unset fields are omitted")

	data, err = json.Marshal(UpdateUserRequest{Lastname: &empty}) //nolint:gosec // no secret
	require.NoError(t, err)
	assert.Equal(t, `{"lastname":""}`, string(data), "a pointer to \"\" clears the field")
}

func TestUserRoundTrip(t *testing.T) {
	original := User{
		ID:         "722d17b9-699b-49d2-8193-be1ac573d3de",
		Email:      "admin@admin.net",
		Permission: UserPermissionAdmin,
		Groups:     []string{"admin"},
		Preferences: UserPreferences{
			UserPreferencesUpdate: UserPreferencesUpdate{
				SSHKeys: []SSHKey{{Title: "work", Key: "ssh-ed25519 AAAA work"}},
			},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded User
	require.NoError(t, json.Unmarshal(data, &decoded))
	assert.Equal(t, original, decoded)
}

func TestUserPreferencesUnmarshal(t *testing.T) {
	// Shape from vatesfr/xen-orchestra#10848; secrets come back obfuscated.
	var user User
	require.NoError(t, json.Unmarshal([]byte(`{
		"id": "3697f922-5c92-47df-94a9-5f7e2a10e2de",
		"email": "admin",
		"permission": "admin",
		"groups": [],
		"preferences": {
			"defaultHomeFilters": { "VM": "running" },
			"filters": { "VM": { "running": "power_state:running" } },
			"sshKeys": [{ "title": "laptop", "key": "ssh-ed25519 AAAA laptop" }],
			"xsCredentials": { "username": "root", "apikey": "obfuscated-q3oi6d9X8uenGvdLnHk2" },
			"otp": "obfuscated-q3oi6d9X8uenGvdLnHk2"
		}
	}`), &user))

	p := user.Preferences
	assert.Equal(t, map[string]string{"VM": "running"}, p.DefaultHomeFilters)
	assert.Equal(t, "power_state:running", p.Filters["VM"]["running"])
	assert.Equal(t, []SSHKey{{Title: "laptop", Key: "ssh-ed25519 AAAA laptop"}}, p.SSHKeys)
	require.NotNil(t, p.XSCredentials)
	assert.Equal(t, "root", p.XSCredentials.Username)
	assert.Equal(t, "obfuscated-q3oi6d9X8uenGvdLnHk2", p.XSCredentials.APIKey)
	assert.Equal(t, "obfuscated-q3oi6d9X8uenGvdLnHk2", p.OTP)
}

func TestUpdateUserRequestPreferencesExcludeOTP(t *testing.T) {
	// Read-modify-write: OTP must not be sent back, the API does not accept it.
	user := User{Preferences: UserPreferences{
		UserPreferencesUpdate: UserPreferencesUpdate{SSHKeys: []SSHKey{{Title: "a", Key: "k"}}},
		OTP:                   "obfuscated",
	}}
	prefs := user.Preferences.UserPreferencesUpdate
	prefs.SSHKeys = nil

	data, err := json.Marshal(UpdateUserRequest{Preferences: &prefs}) //nolint:gosec // test value, no real secret
	require.NoError(t, err)
	assert.Equal(t, `{"preferences":{}}`, string(data))
}
