import { injectable } from "inversify";
import { Message } from "../../../../../core/realtime/models/message";
import { Listener } from "../../../../../core/realtime/models/listener";
import { REALTIME_CONST } from "../../../../../core/realtime/constants/realtime.const";
import { env } from "../../../../../core/shared/env";
import logger from "../../../../../core/shared/logger";
import { WebSocketService } from "../../../../../core/realtime/services/webSocket.service";
import { connectionStatus } from "../../../../../core/realtime/connectionStatus";

const SUBSCRIPTION_TYPES = new Set<string>([
  REALTIME_CONST.START_WATCH_METRICS,
  REALTIME_CONST.STOP_WATCH_METRICS,
  REALTIME_CONST.START_WATCH_LOGS,
  REALTIME_CONST.STOP_WATCH_LOGS,
]);

const metricsChannel = (message: Message): string =>
  String((message.message as { channel?: string } | undefined)?.channel ?? "");

@injectable()
class WebSocketServiceImpl implements WebSocketService {
  url: string;
  socket: WebSocket | null = null;
  listeners: Set<Listener>;
  retryCount = 0;
  maxRetries = 10;
  pingInterval: ReturnType<typeof setInterval> | null = null;
  clientId: string = "";
  private intentionalClose = false;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  // Frames sent while the socket is not open, flushed on the next open.
  private pending: Message[] = [];
  // The backend drops per-client watchers on close, so the last subscription per
  // metrics channel and the last log watch are replayed on every open.
  private metricsSubscriptions = new Map<string, Message>();
  private logsSubscription: Message | null = null;

  constructor() {
    logger.debug("Loading WebSocketService");
    this.url = env.WS_URL;
    this.listeners = new Set();
  }

  addListener(listener: Listener): void {
    this.listeners.add(listener);
  }

  removeListener(id: string) {
    for (const listener of this.listeners) {
      if (listener.id === id) {
        this.listeners.delete(listener);
        break;
      }
    }
  }

  connect(): void {
    logger.debug(`Connecting websocket to ${this.url}`);
    if (this.socket) {
      this.socket.onopen = null;
      this.socket.onmessage = null;
      this.socket.onclose = null;
      this.socket.onerror = null;
    }
    this.socket = new WebSocket(this.url);

    this.socket.onopen = () => {
      logger.debug("Websocket connection opened");
      connectionStatus.markConnected();
      this.retryCount = 0;
      this.startPing();
      const queued = this.pending.filter((m) => !SUBSCRIPTION_TYPES.has(m.type));
      this.pending = [];
      for (const message of [...this.subscriptions(), ...queued]) this.send(message);
    };

    this.socket.onmessage = (event: MessageEvent) => {
      let message: Message;
      try {
        message = JSON.parse(event.data);
      } catch (e) {
        logger.error("WebSocket received malformed frame:", e);
        return;
      }
      switch (message.type) {
        case REALTIME_CONST.PONG:
          break;
        case REALTIME_CONST.CONNECTED:
          this.clientId = message.clientId ?? "";
          logger.debug(`Connected with clientId: ${this.clientId}`);
          break;
        default:
          this.handleMessage(message);
      }
    };

    this.socket.onclose = () => {
      this.clientId = "";
      this.stopPing();

      if (this.intentionalClose) {
        this.intentionalClose = false;
        return;
      }

      connectionStatus.markReconnecting(this.retryCount, this.maxRetries);
      this.reconnect();
    };

    this.socket.onerror = (error) => {
      logger.error("WebSocket error:", error);
    };
  }

  startPing(): void {
    this.stopPing();
    this.pingInterval = setInterval(() => {
      if (!this.socket) {
        logger.error("Socket is not open");
        return;
      }
      if (this.socket.readyState === WebSocket.OPEN) {
        this.sendMessage({
          type: REALTIME_CONST.PING,
          clientId: "",
          message: "ping",
        });
      }
    }, 5000);
  }

  reconnect() {
    if (this.retryCount < this.maxRetries) {
      this.retryCount++;
      const retryTimeout = Math.min(1000 * Math.pow(2, this.retryCount), 30000);
      connectionStatus.markReconnecting(this.retryCount, this.maxRetries);
      this.reconnectTimer = setTimeout(() => {
        this.reconnectTimer = null;
        logger.debug(`Reconnection attempt #${this.retryCount}`);
        this.connect();
      }, retryTimeout);
    } else {
      connectionStatus.markFailed();
      logger.debug("Max reconnection attempts reached.");
    }
  }

  stopPing(): void {
    if (this.pingInterval) {
      clearInterval(this.pingInterval);
      this.pingInterval = null;
    }
  }

  handleMessage(data: Message): void {
    for (const listener of this.listeners) {
      listener.handle(data);
    }
  }

  sendMessage(message: Message): void {
    this.remember(message);
    if (this.socket?.readyState === WebSocket.OPEN) {
      this.send(message);
    } else {
      this.pending.push(message);
    }
  }

  disconnect(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    const state = this.socket?.readyState;
    if (state === WebSocket.CONNECTING || state === WebSocket.OPEN) {
      this.intentionalClose = true;
      this.socket!.close();
    }
  }

  private send(message: Message): void {
    message.clientId = this.clientId;
    this.socket!.send(JSON.stringify(message));
  }

  private remember(message: Message): void {
    switch (message.type) {
      case REALTIME_CONST.START_WATCH_METRICS:
        this.metricsSubscriptions.set(metricsChannel(message), message);
        break;
      case REALTIME_CONST.STOP_WATCH_METRICS:
        this.metricsSubscriptions.delete(metricsChannel(message));
        break;
      case REALTIME_CONST.START_WATCH_LOGS:
        this.logsSubscription = message;
        break;
      case REALTIME_CONST.STOP_WATCH_LOGS:
        this.logsSubscription = null;
        break;
    }
  }

  private subscriptions(): Message[] {
    const all = [...this.metricsSubscriptions.values()];
    if (this.logsSubscription) all.push(this.logsSubscription);
    return all;
  }
}

export { WebSocketServiceImpl };
