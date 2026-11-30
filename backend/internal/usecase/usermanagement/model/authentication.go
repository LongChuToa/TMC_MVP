package model

type Login struct { Username, Password string }
type SessionResult struct { AccessToken, RefreshToken string; ExpiresIn int }
