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

// internal/server/handler_campaign.go
export interface PartyMember {
  character_id: string
  user_id: string
}

export interface Campaign {
  campaign_id: string
  name: string
  status: string
  party: PartyMember[]
  theme: string
  character_creation_complete: boolean
  active_combat_id: string | null
}

export interface NewCampaignRequest {
  name: string
  theme: string
  character_name: string
}

export interface NewCampaignResponse {
  campaign_id: string
  character_id: string
  character_creation_complete: boolean
}

// internal/server/handler_messages.go
export interface HistoryMessage {
  role: 'user' | 'assistant'
  content: string
  sequence: number
  combat?: boolean
}

// internal/server/handler_ai.go (actionRequest / actionResponse)
export interface ActionRequest {
  campaign_id: string
  character_id: string
  message: string
  character_creation?: boolean
}

export interface ActionResponse {
  message: string
  combat_id?: string
  combat_ended?: boolean
}
