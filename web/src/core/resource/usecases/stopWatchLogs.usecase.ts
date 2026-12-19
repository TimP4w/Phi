import { inject, injectable } from 'inversify'
import { TYPES } from '../../shared/types'
import UseCase from '../../shared/usecase'
import type { WebSocketService } from '../../realtime/services/webSocket.service'
import { REALTIME_CONST } from '../../realtime/constants/realtime.const'

@injectable()
export class StopWatchLogsUseCase extends UseCase<void, void> {
  constructor(@inject(TYPES.WebSocket) private readonly realtimeService: WebSocketService) {
    super()
  }

  public execute(): void {
    this.realtimeService.sendMessage({ type: REALTIME_CONST.STOP_WATCH_LOGS, message: '' })
  }
}
