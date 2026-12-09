import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  AppBar,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControlLabel,
  Grid,
  IconButton,
  LinearProgress,
  Paper,
  Snackbar,
  Stack,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Toolbar,
  Tooltip,
  Typography,
} from '@mui/material'
import CheckCircleIcon from '@mui/icons-material/CheckCircle'
import CheckCircleOutlineIcon from '@mui/icons-material/CheckCircleOutline'
import CloudDownloadIcon from '@mui/icons-material/CloudDownload'
import ContentCopyIcon from '@mui/icons-material/ContentCopy'
import DeleteSweepIcon from '@mui/icons-material/DeleteSweep'
import DoneAllIcon from '@mui/icons-material/DoneAll'
import FolderOpenIcon from '@mui/icons-material/FolderOpen'
import LaunchIcon from '@mui/icons-material/Launch'
import LiveTvIcon from '@mui/icons-material/LiveTv'
import MusicNoteIcon from '@mui/icons-material/MusicNote'
import RefreshIcon from '@mui/icons-material/Refresh'
import SendIcon from '@mui/icons-material/Send'
import SettingsIcon from '@mui/icons-material/Settings'
import type {
  AppConfigDTO,
  AppStateDTO,
  BeatmapRequestRecord,
  BridgeStatus,
  OsuStatusDTO,
  RequestStatus,
  WsEnvelope,
} from './types'

function formatOsuChip(osu?: OsuStatusDTO): {
  label: string
  color: 'success' | 'info' | 'default'
  tooltip: string
} {
  if (!osu || !osu.running) {
    const songsInfo = osu?.stableSongsDir ? `Songs 目录: ${osu.stableSongsDir}` : '未检测到 Stable Songs 目录'
    return {
      label: 'osu! 未运行',
      color: 'default',
      tooltip: `未检测到运行中的 osu!；${songsInfo}`,
    }
  }
  switch (osu.version) {
    case 'stable':
      return {
        label: 'osu! Stable 运行中',
        color: 'success',
        tooltip: osu.exePath || 'osu! Stable',
      }
    case 'lazer':
      return {
        label: 'osu! lazer 运行中',
        color: 'info',
        tooltip: osu.exePath || 'osu! lazer',
      }
    default:
      return {
        label: 'osu! 运行中 (未知版本)',
        color: 'info',
        tooltip: osu.exePath || 'osu!.exe',
      }
  }
}

const BRIDGE_STATUS_META: Record<
  BridgeStatus,
  { label: string; color: 'success' | 'warning' | 'error' | 'default' }
> = {
  connected: { label: 'Bridge 已连接', color: 'success' },
  connecting: { label: 'Bridge 连接中', color: 'warning' },
  reconnecting: { label: 'Bridge 重连中', color: 'warning' },
  disconnected: { label: 'Bridge 未连接', color: 'error' },
}

const REQUEST_STATUS_META: Record<
  RequestStatus,
  { label: string; color: 'default' | 'primary' | 'secondary' | 'success' | 'warning' | 'error' }
> = {
  queued: { label: '排队中', color: 'default' },
  resolving: { label: '解析铺面中', color: 'primary' },
  downloading: { label: '下载中', color: 'secondary' },
  downloaded: { label: '已下载', color: 'success' },
  already_exists: { label: '本地已存在', color: 'success' },
  cooldown: { label: '冷却跳过', color: 'warning' },
  failed: { label: '失败', color: 'error' },
}

export default function App() {
  const [state, setState] = useState<AppStateDTO | null>(null)
  const [testInput, setTestInput] = useState('')
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [draftConfig, setDraftConfig] = useState<AppConfigDTO | null>(null)
  const [saving, setSaving] = useState(false)
  const [snack, setSnack] = useState<{ open: boolean; message: string; severity: 'success' | 'info' | 'error' }>({
    open: false,
    message: '',
    severity: 'info',
  })

  const showSnack = useCallback((message: string, severity: 'success' | 'info' | 'error' = 'info') => {
    setSnack({ open: true, message, severity })
  }, [])

  const fetchState = useCallback(async () => {
    try {
      const res = await fetch('/api/state')
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      const data = (await res.json()) as AppStateDTO
      setState(data)
    } catch (err) {
      showSnack(`获取状态失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }, [showSnack])

  useEffect(() => {
    void fetchState()

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    let ws: WebSocket | null = null
    let timer: number | undefined
    let closed = false

    const connect = () => {
      if (closed) return
      ws = new WebSocket(`${proto}//${window.location.host}/api/ws`)
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data) as WsEnvelope
          if (msg.type === 'state' && msg.state) {
            setState(msg.state)
          } else if (msg.type === 'bridge_status' && msg.bridgeStatus) {
            setState((prev) =>
              prev
                ? {
                    ...prev,
                    bridgeStatus: msg.bridgeStatus!,
                    clientId: msg.clientId ?? prev.clientId,
                  }
                : prev,
            )
          } else if (msg.type === 'osu_status' && msg.osuStatus) {
            setState((prev) =>
              prev
                ? {
                    ...prev,
                    osuStatus: msg.osuStatus!,
                  }
                : prev,
            )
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
  }, [fetchState])

  const stats = useMemo(() => {
    const list = state?.requests ?? []
    return {
      total: list.length,
      completed: list.filter((r) => r.status === 'downloaded' || r.status === 'already_exists').length,
      active: list.filter((r) => r.status === 'queued' || r.status === 'resolving' || r.status === 'downloading').length,
      failed: list.filter((r) => r.status === 'failed').length,
    }
  }, [state])

  const handleManualSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    const trimmed = testInput.trim()
    if (!trimmed) return
    try {
      const res = await fetch('/api/test-request', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ message: trimmed }),
      })
      if (!res.ok) {
        const text = await res.text()
        throw new Error(text || `HTTP ${res.status}`)
      }
      setTestInput('')
      showSnack('已加入点图队列', 'success')
    } catch (err) {
      showSnack(`提交失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }

  const handleOpenPath = async (filePath?: string) => {
    try {
      const res = await fetch('/api/open', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ filePath: filePath ?? '' }),
      })
      if (!res.ok) {
        const text = (await res.text()).trim()
        throw new Error(text || `HTTP ${res.status}`)
      }
      showSnack(filePath ? '正在导入到当前运行的 osu!' : '正在打开下载目录', 'info')
    } catch (err) {
      showSnack(`${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }

  const handleReconnect = async () => {
    try {
      const res = await fetch('/api/reconnect', { method: 'POST' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      showSnack('正在重连 Event Bridge...', 'info')
    } catch (err) {
      showSnack(`重连失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }

  const handleClearHistory = async () => {
    try {
      const res = await fetch('/api/history/clear', { method: 'POST' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      showSnack('已清空点图历史记录', 'info')
    } catch (err) {
      showSnack(`清空失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }

  const handleTogglePlayed = async (req: BeatmapRequestRecord) => {
    try {
      const nextPlayed = !req.played
      const res = await fetch('/api/requests/played', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: req.id, played: nextPlayed }),
      })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      showSnack(nextPlayed ? '已标记游玩并移出 OBS 排队' : '已重新加入 OBS 排队', 'info')
    } catch (err) {
      showSnack(`更新失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }

  const handleClearQueue = async () => {
    try {
      const res = await fetch('/api/queue/clear', { method: 'POST' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      showSnack('已清空当前 OBS 排队列表', 'info')
    } catch (err) {
      showSnack(`操作失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    }
  }

  const overlayUrl = `${window.location.origin}/overlay`

  const handleCopyOverlayUrl = async () => {
    try {
      await navigator.clipboard.writeText(overlayUrl)
      showSnack(`已复制 OBS 悬浮窗地址: ${overlayUrl}`, 'success')
    } catch {
      showSnack(`OBS 悬浮窗地址: ${overlayUrl}`, 'info')
    }
  }

  const handleOpenSettings = () => {
    if (!state) return
    setDraftConfig({ ...state.config })
    setSettingsOpen(true)
  }

  const handleSaveSettings = async () => {
    if (!draftConfig) return
    setSaving(true)
    try {
      const res = await fetch('/api/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(draftConfig),
      })
      if (!res.ok) {
        const text = await res.text()
        throw new Error(text || `HTTP ${res.status}`)
      }
      const updated = (await res.json()) as AppStateDTO
      setState(updated)
      setSettingsOpen(false)
      showSnack('配置已保存并应用', 'success')
    } catch (err) {
      showSnack(`保存失败: ${err instanceof Error ? err.message : String(err)}`, 'error')
    } finally {
      setSaving(false)
    }
  }

  const bridgeMeta = state ? BRIDGE_STATUS_META[state.bridgeStatus] : BRIDGE_STATUS_META.disconnected
  const osuChip = formatOsuChip(state?.osuStatus)
  const queuedCount = useMemo(() => {
    const list = state?.requests ?? []
    return list.filter((r) => !r.played && r.status !== 'failed' && r.status !== 'cooldown').length
  }, [state])

  return (
    <Box sx={{ minHeight: '100vh', bgcolor: 'background.default', pb: 6 }}>
      <AppBar position="sticky">
        <Toolbar>
          <MusicNoteIcon sx={{ mr: 1.5 }} />
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            LAPLACE Chat osu! 点图助手
          </Typography>

          <Stack direction="row" spacing={1} alignItems="center">
            <Tooltip title={osuChip.tooltip}>
              <Chip
                size="small"
                color={osuChip.color}
                label={osuChip.label}
                sx={
                  osuChip.color === 'default'
                    ? { color: 'white', borderColor: 'rgba(255,255,255,0.6)' }
                    : undefined
                }
                variant={osuChip.color === 'default' ? 'outlined' : 'filled'}
              />
            </Tooltip>
            <Tooltip
              title={
                state?.tosuStatus?.connected
                  ? state.tosuStatus.title
                    ? `${state.tosuStatus.isPlaying ? '正在游玩: ' : '当前选曲: '}${state.tosuStatus.artist || ''} - ${state.tosuStatus.title}${state.tosuStatus.difficulty ? ` [${state.tosuStatus.difficulty}]` : ''}`
                    : 'tosu 已连接'
                  : `未连接到 tosu (${state?.config.tosuUrl || '未配置'})`
              }
            >
              <Chip
                size="small"
                color={state?.tosuStatus?.connected ? (state.tosuStatus.isPlaying ? 'secondary' : 'success') : 'default'}
                variant={state?.tosuStatus?.connected ? 'filled' : 'outlined'}
                label={
                  state?.tosuStatus?.connected
                    ? state.tosuStatus.isPlaying
                      ? 'tosu 游玩中'
                      : 'tosu 已连接'
                    : 'tosu 未连接'
                }
                sx={
                  !state?.tosuStatus?.connected
                    ? { color: 'white', borderColor: 'rgba(255,255,255,0.6)' }
                    : undefined
                }
              />
            </Tooltip>
            <Chip
              size="small"
              color={bridgeMeta.color}
              label={bridgeMeta.label}
              sx={{ fontWeight: 500 }}
            />
            <Tooltip title={`复制 OBS 悬浮窗地址 (${overlayUrl})`}>
              <IconButton color="inherit" onClick={handleCopyOverlayUrl}>
                <ContentCopyIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title="打开 OBS 悬浮窗预览">
              <IconButton color="inherit" onClick={() => window.open('/overlay', '_blank', 'noopener')}>
                <LiveTvIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title="重连 Event Bridge">
              <IconButton color="inherit" onClick={handleReconnect}>
                <RefreshIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title="打开下载目录">
              <IconButton color="inherit" onClick={() => handleOpenPath()}>
                <FolderOpenIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title="设置">
              <IconButton color="inherit" onClick={handleOpenSettings}>
                <SettingsIcon />
              </IconButton>
            </Tooltip>
          </Stack>
        </Toolbar>
        {stats.active > 0 && <LinearProgress color="secondary" />}
      </AppBar>

      <Container maxWidth="lg" sx={{ mt: 3 }}>
        <Grid container spacing={2} sx={{ mb: 3 }}>
          <Grid item xs={6} sm={3}>
            <Card>
              <CardContent>
                <Typography variant="body2" color="text.secondary">
                  收到点图请求
                </Typography>
                <Typography variant="h4" sx={{ mt: 0.5 }}>
                  {stats.total}
                </Typography>
              </CardContent>
            </Card>
          </Grid>
          <Grid item xs={6} sm={3}>
            <Card>
              <CardContent>
                <Typography variant="body2" color="text.secondary">
                  已完成 / 已存在
                </Typography>
                <Typography variant="h4" color="success.main" sx={{ mt: 0.5 }}>
                  {stats.completed}
                </Typography>
              </CardContent>
            </Card>
          </Grid>
          <Grid item xs={6} sm={3}>
            <Card>
              <CardContent>
                <Typography variant="body2" color="text.secondary">
                  队列处理中
                </Typography>
                <Typography variant="h4" color="primary.main" sx={{ mt: 0.5 }}>
                  {stats.active}
                </Typography>
              </CardContent>
            </Card>
          </Grid>
          <Grid item xs={6} sm={3}>
            <Card>
              <CardContent>
                <Typography variant="body2" color="text.secondary">
                  下载失败
                </Typography>
                <Typography variant="h4" color="error.main" sx={{ mt: 0.5 }}>
                  {stats.failed}
                </Typography>
              </CardContent>
            </Card>
          </Grid>
        </Grid>

        <Card sx={{ mb: 3 }}>
          <CardContent>
            <Typography variant="subtitle1" fontWeight={500} gutterBottom>
              手动点图 / 测试解析
            </Typography>
            <Box component="form" onSubmit={handleManualSubmit} sx={{ display: 'flex', gap: 1.5 }}>
              <TextField
                fullWidth
                placeholder="输入弹幕格式测试，例如：osu 4274117 或 osu.ppy.sh/beatmapsets/2041750#osu/4274117"
                value={testInput}
                onChange={(e) => setTestInput(e.target.value)}
              />
              <Button
                type="submit"
                variant="contained"
                startIcon={<SendIcon />}
                sx={{ whiteSpace: 'nowrap', px: 3 }}
              >
                立即下载
              </Button>
            </Box>
          </CardContent>
        </Card>

        <Paper elevation={2}>
          <Box sx={{ px: 2.5, py: 2, display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <CloudDownloadIcon color="primary" />
              <Typography variant="h6">实时弹幕点图记录</Typography>
              <Chip
                size="small"
                color={queuedCount > 0 ? 'secondary' : 'default'}
                label={`OBS 排队中: ${queuedCount}`}
              />
            </Box>
            <Stack direction="row" spacing={1.5} alignItems="center">
              {state && (
                <Typography variant="body2" color="text.secondary">
                  保存目录: {state.config.downloadDir}
                </Typography>
              )}
              {queuedCount > 0 && (
                <Button
                  size="small"
                  color="secondary"
                  startIcon={<DoneAllIcon />}
                  onClick={handleClearQueue}
                >
                  清空排队
                </Button>
              )}
              {state && state.requests.length > 0 && (
                <Button
                  size="small"
                  color="inherit"
                  startIcon={<DeleteSweepIcon />}
                  onClick={handleClearHistory}
                >
                  清空记录
                </Button>
              )}
            </Stack>
          </Box>
          <Divider />
          <TableContainer>
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>时间</TableCell>
                  <TableCell>发送者</TableCell>
                  <TableCell>原始弹幕</TableCell>
                  <TableCell>铺面信息</TableCell>
                  <TableCell>镜像源</TableCell>
                  <TableCell>状态</TableCell>
                  <TableCell align="right">操作</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {(!state || state.requests.length === 0) && (
                  <TableRow>
                    <TableCell colSpan={7} align="center" sx={{ py: 5 }}>
                      <Typography color="text.secondary">
                        暂无点图记录，等待直播间弹幕或使用上方输入框测试…
                      </Typography>
                    </TableCell>
                  </TableRow>
                )}
                {state?.requests.map((req: BeatmapRequestRecord) => {
                  const statusMeta = REQUEST_STATUS_META[req.status]
                  const canQueue = req.status !== 'failed' && req.status !== 'cooldown'
                  return (
                    <TableRow key={req.id} hover sx={req.played ? { opacity: 0.55 } : undefined}>
                      <TableCell sx={{ whiteSpace: 'nowrap' }}>
                        {new Date(req.timestamp).toLocaleTimeString()}
                      </TableCell>
                      <TableCell>
                        <Typography variant="body2" fontWeight={500}>
                          {req.username}
                        </Typography>
                        {req.origin > 0 && (
                          <Typography variant="caption" color="text.secondary">
                            房间 {req.origin}
                          </Typography>
                        )}
                      </TableCell>
                      <TableCell sx={{ maxWidth: 220, wordBreak: 'break-all' }}>{req.raw}</TableCell>
                      <TableCell>
                        {req.beatmapsetId ? (
                          <Box>
                            <Typography variant="body2" fontWeight={500}>
                              {req.artist && req.title ? `${req.artist} - ${req.title}` : `Set #${req.beatmapsetId}`}
                            </Typography>
                            <Typography variant="caption" color="text.secondary">
                              sid: {req.beatmapsetId}
                              {req.beatmapId ? ` / bid: ${req.beatmapId}` : ''}
                            </Typography>
                          </Box>
                        ) : (
                          <Typography variant="body2" color="text.secondary">
                            {req.beatmapId ? `bid: ${req.beatmapId}` : '-'}
                          </Typography>
                        )}
                      </TableCell>
                      <TableCell>{req.mirror || '-'}</TableCell>
                      <TableCell>
                        <Stack direction="row" spacing={0.75} alignItems="center">
                          <Tooltip title={req.error || ''}>
                            <Chip size="small" color={statusMeta.color} label={statusMeta.label} />
                          </Tooltip>
                          {state?.playingRequestId === req.id && (
                            <Chip size="small" color="secondary" label="正在游玩" />
                          )}
                        </Stack>
                      </TableCell>
                      <TableCell align="right" sx={{ whiteSpace: 'nowrap' }}>
                        {canQueue && (
                          <Tooltip title={req.played ? '重新加入 OBS 排队列表' : '标记已玩（移出 OBS 排队列表）'}>
                            <IconButton
                              size="small"
                              color={req.played ? 'success' : 'default'}
                              onClick={() => handleTogglePlayed(req)}
                            >
                              {req.played ? (
                                <CheckCircleIcon fontSize="small" />
                              ) : (
                                <CheckCircleOutlineIcon fontSize="small" />
                              )}
                            </IconButton>
                          </Tooltip>
                        )}
                        {req.filePath && (
                          <Tooltip title="直接导入到当前运行的 osu!（不使用系统默认打开）">
                            <IconButton
                              size="small"
                              color="primary"
                              onClick={() => handleOpenPath(req.filePath)}
                            >
                              <LaunchIcon fontSize="small" />
                            </IconButton>
                          </Tooltip>
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </TableContainer>
        </Paper>
      </Container>

      <Dialog open={settingsOpen} onClose={() => setSettingsOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>运行配置（保存到 .env）</DialogTitle>
        <DialogContent dividers>
          {draftConfig && (
            <Stack spacing={2} sx={{ mt: 0.5 }}>
              <TextField
                label="Event Bridge WebSocket URL"
                value={draftConfig.bridgeUrl}
                onChange={(e) => setDraftConfig({ ...draftConfig, bridgeUrl: e.target.value })}
                fullWidth
              />
              <TextField
                label="Auth Token（可选）"
                value={draftConfig.bridgeToken}
                onChange={(e) => setDraftConfig({ ...draftConfig, bridgeToken: e.target.value })}
                fullWidth
              />
              <Grid container spacing={2}>
                <Grid item xs={6}>
                  <TextField
                    label="过滤房间号 ROOM_ID（0 为全部）"
                    type="number"
                    value={draftConfig.roomId}
                    onChange={(e) =>
                      setDraftConfig({ ...draftConfig, roomId: Number(e.target.value) || 0 })
                    }
                    fullWidth
                  />
                </Grid>
                <Grid item xs={6}>
                  <TextField
                    label="冷却时间 (ms)"
                    type="number"
                    value={draftConfig.cooldownMs}
                    onChange={(e) =>
                      setDraftConfig({ ...draftConfig, cooldownMs: Number(e.target.value) || 10000 })
                    }
                    fullWidth
                  />
                </Grid>
              </Grid>
              <TextField
                label="铺面保存目录 (DOWNLOAD_DIR)"
                value={draftConfig.downloadDir}
                onChange={(e) => setDraftConfig({ ...draftConfig, downloadDir: e.target.value })}
                fullWidth
              />
              <TextField
                label="osu! Stable 谱面目录 (OSU_SONGS_DIR，留空自动检测)"
                placeholder={state?.osuStatus?.stableSongsDir || '例如：D:\\osu!\\Songs'}
                value={draftConfig.osuSongsDir}
                onChange={(e) => setDraftConfig({ ...draftConfig, osuSongsDir: e.target.value })}
                helperText="当检测到 osu! 未运行且存在 Stable Songs 目录时，自动将 .osz 放入该目录"
                fullWidth
              />
              <TextField
                label="tosu JSON 接口地址 (TOSU_URL，留空关闭自动判定)"
                placeholder="http://127.0.0.1:24050/json"
                value={draftConfig.tosuUrl}
                onChange={(e) => setDraftConfig({ ...draftConfig, tosuUrl: e.target.value })}
                helperText="自动读取当前游玩铺面，游玩完成后自动移出 OBS 排队"
                fullWidth
              />
              <Divider />
              <FormControlLabel
                control={
                  <Switch
                    checked={draftConfig.autoOpen}
                    onChange={(e) => setDraftConfig({ ...draftConfig, autoOpen: e.target.checked })}
                  />
                }
                label="osu! 运行中时自动导入到当前打开的 osu! 版本"
              />
              <FormControlLabel
                control={
                  <Switch
                    checked={draftConfig.noVideo}
                    onChange={(e) => setDraftConfig({ ...draftConfig, noVideo: e.target.checked })}
                  />
                }
                label="优先下载无视频版本 (No-Video)"
              />
              <FormControlLabel
                control={
                  <Switch
                    checked={draftConfig.listenSuperchat}
                    onChange={(e) =>
                      setDraftConfig({ ...draftConfig, listenSuperchat: e.target.checked })
                    }
                  />
                }
                label="同时监听醒目留言 (Super Chat)"
              />
            </Stack>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setSettingsOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSaveSettings} disabled={saving}>
            {saving ? '保存中...' : '保存并应用'}
          </Button>
        </DialogActions>
      </Dialog>

      <Snackbar
        open={snack.open}
        autoHideDuration={3500}
        onClose={() => setSnack((s) => ({ ...s, open: false }))}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      >
        <Alert
          onClose={() => setSnack((s) => ({ ...s, open: false }))}
          severity={snack.severity}
          variant="filled"
          elevation={6}
        >
          {snack.message}
        </Alert>
      </Snackbar>
    </Box>
  )
}
