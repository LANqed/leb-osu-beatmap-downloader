export type BridgeStatus = 'connecting' | 'connected' | 'reconnecting' | 'disconnected'

export type OsuVersion = 'stable' | 'lazer' | 'unknown' | 'none'

export interface OsuStatusDTO {
  running: boolean
  version: OsuVersion
  exePath?: string
  stableSongsDir?: string
}

export interface TosuStatusDTO {
  connected: boolean
  menuState: number
  isPlaying: boolean
  beatmapId?: number
  beatmapsetId?: number
  artist?: string
  title?: string
  difficulty?: string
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
  played?: boolean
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
  tosuUrl: string
  webPort: number
  openWebUi: boolean
}

export interface AppStateDTO {
  bridgeStatus: BridgeStatus
  clientId?: string
  osuStatus: OsuStatusDTO
  tosuStatus: TosuStatusDTO
  playingRequestId?: string
  config: AppConfigDTO
  requests: BeatmapRequestRecord[]
}

export interface WsEnvelope {
  type: 'state' | 'bridge_status' | 'osu_status' | 'tosu_status' | 'request_upsert'
  state?: AppStateDTO
  bridgeStatus?: BridgeStatus
  clientId?: string
  osuStatus?: OsuStatusDTO
  tosuStatus?: TosuStatusDTO
  playingRequestId?: string
  request?: BeatmapRequestRecord
}
