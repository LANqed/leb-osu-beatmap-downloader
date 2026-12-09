import { useEffect, useMemo, useState } from 'react'
import { Box, Chip, GlobalStyles, LinearProgress, Paper, Stack, Typography } from '@mui/material'
import MusicNoteIcon from '@mui/icons-material/MusicNote'
import PersonIcon from '@mui/icons-material/Person'
import type { AppStateDTO, BeatmapRequestRecord, WsEnvelope } from './types'

function formatBeatmapLabel(req: BeatmapRequestRecord): string {
  if (req.artist && req.title) {
    return `${req.artist} - ${req.title}`
  }
  if (req.title) {
    return req.title
  }
  if (req.beatmapsetId) {
    return `Beatmapset #${req.beatmapsetId}`
  }
  return req.raw
}

function formatLiveBadge(req: BeatmapRequestRecord): { label: string; color: string } | null {
  switch (req.status) {
    case 'queued':
      return { label: '排队下载', color: '#ff9800' }
    case 'resolving':
      return { label: '解析中', color: '#29b6f6' }
    case 'downloading':
      return { label: '下载中', color: '#e91e63' }
    default:
      return null
  }
}

export default function Overlay() {
  const [state, setState] = useState<AppStateDTO | null>(null)

  const params = useMemo(() => {
    const sp = new URLSearchParams(window.location.search)
    const limitNum = Number.parseInt(sp.get('limit') || '8', 10)
    const limit = Number.isFinite(limitNum) && limitNum > 0 ? Math.min(limitNum, 30) : 8
    const title = sp.get('title')?.trim() || '点歌排队队列'
    const hideEmpty = sp.get('hideEmpty') === '1' || sp.get('hideEmpty') === 'true'
    return { limit, title, hideEmpty }
  }, [])

  useEffect(() => {
    let closed = false
    let ws: WebSocket | null = null
    let timer: number | undefined

    const fetchInitial = async () => {
      try {
        const res = await fetch('/api/state')
        if (res.ok) {
          const data = (await res.json()) as AppStateDTO
          if (!closed) setState(data)
        }
      } catch {
        // ignore transient errors; WS reconnect will hydrate
      }
    }

    void fetchInitial()

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const connect = () => {
      if (closed) return
      ws = new WebSocket(`${proto}//${window.location.host}/api/ws`)
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data) as WsEnvelope
          if (msg.type === 'state' && msg.state) {
            setState(msg.state)
          } else if (msg.type === 'tosu_status' && msg.tosuStatus) {
            setState((prev) =>
              prev
                ? {
                    ...prev,
                    tosuStatus: msg.tosuStatus!,
                    playingRequestId: msg.playingRequestId ?? '',
                  }
                : prev,
            )
          } else if (msg.type === 'request_upsert' && msg.request) {
            setState((prev) => {
              if (!prev) return prev
              const idx = prev.requests.findIndex((r) => r.id === msg.request!.id)
              const next = [...prev.requests]
              if (idx >= 0) {
                next[idx] = msg.request!
              } else {
                next.unshift(msg.request!)
              }
              return { ...prev, requests: next.slice(0, 500) }
            })
          }
        } catch {
          // ignore malformed messages
        }
      }
      ws.onclose = () => {
        if (!closed) {
          timer = window.setTimeout(connect, 2000)
        }
      }
    }

    connect()
    return () => {
      closed = true
      if (timer) window.clearTimeout(timer)
      ws?.close()
    }
  }, [])

  // Active queue ordered FIFO (oldest unplayed request first), with currently playing map pinned to top
  const playingId = state?.playingRequestId || ''
  const queue = useMemo(() => {
    const list = state?.requests ?? []
    const active = list
      .filter((r) => !r.played && r.status !== 'failed' && r.status !== 'cooldown')
      .slice()
      .reverse()
    if (!playingId) return active
    const idx = active.findIndex((r) => r.id === playingId)
    if (idx <= 0) return active
    const [playing] = active.splice(idx, 1)
    return [playing, ...active]
  }, [state, playingId])

  const hasDownloading = queue.some(
    (r) => r.status === 'queued' || r.status === 'resolving' || r.status === 'downloading',
  )

  const visible = queue.slice(0, params.limit)
  const overflowCount = Math.max(0, queue.length - visible.length)

  if (params.hideEmpty && queue.length === 0) {
    return (
      <GlobalStyles
        styles={{
          'html, body, #root': {
            backgroundColor: 'transparent !important',
            margin: 0,
            padding: 0,
            overflow: 'hidden',
          },
        }}
      />
    )
  }

  return (
    <>
      <GlobalStyles
        styles={{
          'html, body, #root': {
            backgroundColor: 'transparent !important',
            margin: 0,
            padding: 0,
            overflow: 'hidden',
          },
        }}
      />
      <Box sx={{ p: 1.5, width: '100%', maxWidth: 460, boxSizing: 'border-box' }}>
        <Paper
          elevation={4}
          sx={{
            overflow: 'hidden',
            borderRadius: '2px',
            bgcolor: 'rgba(57, 197, 187, 0.7)',
            backgroundImage: 'none',
            color: '#ffffff',
            border: '1px solid rgba(255, 255, 255, 0.25)',
          }}
        >
          {/* Flat header */}
          <Box
            sx={{
              px: 2,
              py: 1.25,
              bgcolor: 'rgba(0, 0, 0, 0.18)',
              backgroundImage: 'none',
              color: '#ffffff',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
            }}
          >
            <Stack direction="row" spacing={1} alignItems="center">
              <MusicNoteIcon fontSize="small" />
              <Typography variant="subtitle1" fontWeight={600} sx={{ letterSpacing: '0.02em' }}>
                {params.title}
              </Typography>
            </Stack>
            <Chip
              size="small"
              label={`${queue.length} 首`}
              sx={{
                bgcolor: 'rgba(0, 0, 0, 0.28)',
                color: '#ffffff',
                fontWeight: 600,
                height: 22,
                borderRadius: '2px',
              }}
            />
          </Box>

          {hasDownloading && (
            <LinearProgress
              sx={{
                height: 3,
                bgcolor: 'rgba(255, 255, 255, 0.25)',
                '& .MuiLinearProgress-bar': { bgcolor: '#ffffff' },
              }}
            />
          )}

          <Box sx={{ p: 1.25 }}>
            {visible.length === 0 ? (
              <Typography
                variant="body2"
                sx={{
                  py: 2,
                  textAlign: 'center',
                  color: 'rgba(255, 255, 255, 0.9)',
                }}
              >
                暂无排队铺面 — 发送 osu + 铺面ID 点图
              </Typography>
            ) : (
              <Stack spacing={1}>
                {visible.map((req, index) => {
                  const isPlaying = playingId !== '' && req.id === playingId
                  const isHighlight = isPlaying || (playingId === '' && index === 0)
                  const badge = isPlaying ? { label: '正在游玩', color: '' } : formatLiveBadge(req)
                  return (
                    <Box
                      key={req.id}
                      sx={{
                        px: 1.5,
                        py: 1,
                        display: 'flex',
                        alignItems: 'center',
                        gap: 1.5,
                        borderRadius: '2px',
                        bgcolor: isHighlight ? 'rgba(0, 0, 0, 0.24)' : 'rgba(0, 0, 0, 0.12)',
                        borderLeft: `3px solid ${isHighlight ? '#ffffff' : 'rgba(255, 255, 255, 0.55)'}`,
                      }}
                    >
                      <Typography
                        variant="subtitle2"
                        fontWeight={700}
                        sx={{
                          minWidth: 28,
                          color: '#ffffff',
                          fontVariantNumeric: 'tabular-nums',
                        }}
                      >
                        {isPlaying ? '▶' : `#${index + 1}`}
                      </Typography>

                      <Box sx={{ flex: 1, minWidth: 0 }}>
                        <Typography
                          variant="body2"
                          fontWeight={600}
                          noWrap
                          sx={{
                            color: '#ffffff',
                            lineHeight: 1.35,
                          }}
                        >
                          {formatBeatmapLabel(req)}
                        </Typography>
                        <Stack direction="row" spacing={0.5} alignItems="center" sx={{ mt: 0.25 }}>
                          <PersonIcon
                            sx={{
                              fontSize: 14,
                              color: 'rgba(255, 255, 255, 0.85)',
                            }}
                          />
                          <Typography
                            variant="caption"
                            noWrap
                            sx={{
                              color: 'rgba(255, 255, 255, 0.9)',
                              fontWeight: 500,
                            }}
                          >
                            {req.username}
                          </Typography>
                        </Stack>
                      </Box>

                      {badge && (
                        <Chip
                          size="small"
                          label={badge.label}
                          sx={{
                            bgcolor: 'rgba(0, 0, 0, 0.3)',
                            color: '#ffffff',
                            fontSize: '0.7rem',
                            height: 20,
                            borderRadius: '2px',
                          }}
                        />
                      )}
                    </Box>
                  )
                })}
                {overflowCount > 0 && (
                  <Typography
                    variant="caption"
                    sx={{
                      textAlign: 'right',
                      pr: 0.5,
                      color: 'rgba(255, 255, 255, 0.9)',
                    }}
                  >
                    还有 {overflowCount} 首在队列中…
                  </Typography>
                )}
              </Stack>
            )}
          </Box>
        </Paper>
      </Box>
    </>
  )
}
