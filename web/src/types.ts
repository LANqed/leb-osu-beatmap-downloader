export type BridgeStatus = 'connecting' | 'connected' | 'reconnecting' | 'disconnected'

export type OsuVersion = 'stable' | 'lazer' | 'unknown' | 'none'

export interface OsuStatusDTO {
  running: boolean
  version: OsuVersion
  exePath?: string
  stableSongsDir?: string
}

export type RequestStatus =
  | 'queued'
  | 'resolving'
  | 'downloading'
  | 'downloaded'
  | 'already_exists'
  | 'cooldown'
  | 'failed'

export interface BeatmapRequestRecord {
  id: string
  timestamp: string
  username: string
  origin: number
  raw: string
  beatmapId?: number
  beatmapsetId?: number
  artist?: string
  title?: string
  mirror?: string
  filePath?: string
  status: RequestStatus
  error?: string
}

export interface AppConfigDTO {
  bridgeUrl: string
  bridgeToken: string
  roomId: number
  downloadDir: string
  osuSongsDir: string
  historyFile: string
  autoOpen: boolean
  noVideo: boolean
  cooldownMs: number
  listenSuperchat: boolean
  webPort: number
  openWebUi: boolean
}

export interface AppStateDTO {
  bridgeStatus: BridgeStatus
  clientId?: string
  osuStatus: OsuStatusDTO
  config: AppConfigDTO
  requests: BeatmapRequestRecord[]
}

export interface WsEnvelope {
  type: 'state' | 'bridge_status' | 'osu_status' | 'request_upsert'
  state?: AppStateDTO
  bridgeStatus?: BridgeStatus
  clientId?: string
  osuStatus?: OsuStatusDTO
  request?: BeatmapRequestRecord
}
