// Shapes returned by the Go API (internal/server/handler_auth.go).

export interface RegisterResponse {
  user_id: string
  username: string
  created_at: string
}

export interface LoginResponse {
  token: string
  user_id: string
  refresh_token: string
}

export interface RefreshResponse {
  jwt: string
}

export interface ErrorResponse {
  error: string
}

// What the browser keeps between visits.
export interface Session {
  token: string
  refreshToken: string
  userId: string
  username: string
}
