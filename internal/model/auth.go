package model

// ClientType mirrors ClientType in hihuu-backend/src/types/auth.ts.
type ClientType string

const (
	ClientTypeAndroid ClientType = "android"
	ClientTypeIOS     ClientType = "ios"
	ClientTypeCLI     ClientType = "cli"
	ClientTypeWeb     ClientType = "web"
)

// UserProfile mirrors UserRecord exposed by hihuu-backend.
type UserProfile struct {
	ID          string  `json:"id"`
	Email       string  `json:"email"`
	DisplayName *string `json:"displayName"`
	Nickname    *string `json:"nickname"`
	PhotoURL    *string `json:"photoUrl"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
}

// SessionInfo mirrors PublicSession returned by GET /v1/auth/sessions.
type SessionInfo struct {
	ID         string     `json:"id"`
	ClientType ClientType `json:"clientType"`
	DeviceName *string    `json:"deviceName"`
	CreatedAt  int64      `json:"createdAt"`
	LastUsedAt int64      `json:"lastUsedAt"`
	ExpiresAt  int64      `json:"expiresAt"`
	IsCurrent  bool       `json:"isCurrent"`
}

// GoogleAuthRequest mirrors POST /v1/auth/google body.
type GoogleAuthRequest struct {
	ServerAuthCode string     `json:"serverAuthCode"`
	IDToken        string     `json:"idToken,omitempty"`
	RedirectURI    string     `json:"redirectUri,omitempty"`
	ClientType     ClientType `json:"clientType"`
	DeviceName     string     `json:"deviceName,omitempty"`
}

// GoogleAccessTokenResponse mirrors POST /v1/auth/google/token response.
type GoogleAccessTokenResponse struct {
	AccessToken   string   `json:"accessToken"`
	ExpiresAt     int64    `json:"expiresAt"`
	GrantedScopes []string `json:"grantedScopes"`
	Cached        bool     `json:"cached"`
}

// UpdateProfileRequest mirrors PATCH /v1/auth/me body.
type UpdateProfileRequest struct {
	Nickname *string `json:"nickname"`
}

// LogoutRequest mirrors POST /v1/auth/logout body.
type LogoutRequest struct {
	AllDevices   bool `json:"allDevices,omitempty"`
	RevokeGoogle bool `json:"revokeGoogle,omitempty"`
}

// GoogleAccessTokenSummary is the nested token summary returned on login/scope upgrade.
type GoogleAccessTokenSummary struct {
	AccessToken string `json:"accessToken"`
	ExpiresAt   int64  `json:"expiresAt"`
}

// GoogleAuthResponse mirrors POST /v1/auth/google response.
type GoogleAuthResponse struct {
	SessionToken      string                   `json:"sessionToken"`
	Session           SessionInfo              `json:"session"`
	User              UserProfile              `json:"user"`
	GrantedScopes     []string                 `json:"grantedScopes"`
	GoogleAccessToken GoogleAccessTokenSummary `json:"googleAccessToken"`
}

// MeResponse mirrors GET /v1/auth/me response.
type MeResponse struct {
	User                UserProfile `json:"user"`
	Session             SessionInfo `json:"session"`
	GrantedScopes       []string    `json:"grantedScopes"`
	HasGoogleConnection bool        `json:"hasGoogleConnection"`
}

// SessionsResponse mirrors GET /v1/auth/sessions response.
type SessionsResponse struct {
	Sessions []SessionInfo `json:"sessions"`
}

// LogoutResponse mirrors POST /v1/auth/logout response.
type LogoutResponse struct {
	OK              bool `json:"ok"`
	RevokedSessions int  `json:"revokedSessions,omitempty"`
	RevokedGoogle   bool `json:"revokedGoogle,omitempty"`
}

// GoogleTokenRequest mirrors POST /v1/auth/google/token body.
type GoogleTokenRequest struct {
	Scopes       []string `json:"scopes,omitempty"`
	ForceRefresh bool     `json:"forceRefresh,omitempty"`
}

// CLIAuthExchangeResponse mirrors POST /v1/auth/cli/exchange response.
type CLIAuthExchangeResponse struct {
	SessionToken  string      `json:"sessionToken"`
	Session       SessionInfo `json:"session"`
	User          UserProfile `json:"user"`
	GrantedScopes []string    `json:"grantedScopes"`
}

// CLIDeviceAuthResponse mirrors POST /v1/auth/cli/device response.
type CLIDeviceAuthResponse struct {
	DeviceCode              string `json:"deviceCode"`
	UserCode                string `json:"userCode"`
	VerificationURL         string `json:"verificationUrl"`
	VerificationURLComplete string `json:"verificationUrlComplete"`
	ExpiresIn               int    `json:"expiresIn"`
	Interval                int    `json:"interval"`
}

// CLIDevicePollResponse mirrors POST /v1/auth/cli/device/poll response.
type CLIDevicePollResponse struct {
	Status        string      `json:"status"` // pending | approved | expired
	SessionToken  string      `json:"sessionToken,omitempty"`
	Session       SessionInfo `json:"session,omitempty"`
	User          UserProfile `json:"user,omitempty"`
	GrantedScopes []string    `json:"grantedScopes,omitempty"`
}
