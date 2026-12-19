import { describe, it, expect, vi } from 'vitest'
import { StopWatchLogsUseCase } from './stopWatchLogs.usecase'
import type { WebSocketService } from '../../realtime/services/webSocket.service'
import { REALTIME_CONST } from '../../realtime/constants/realtime.const'

describe('StopWatchLogsUseCase', () => {
  it('tells the backend to end the log stream', () => {
    const sendMessage = vi.fn()
    new StopWatchLogsUseCase({ sendMessage } as unknown as WebSocketService).execute()
    expect(sendMessage).toHaveBeenCalledWith({ type: REALTIME_CONST.STOP_WATCH_LOGS, message: '' })
  })
})
