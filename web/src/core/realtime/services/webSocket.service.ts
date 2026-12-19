import { Listener } from "../models/listener";
import { Message } from "../models/message";

export interface WebSocketService {
  connect(): void;
  sendMessage(message: Message): void;
  disconnect(): void;
  addListener(listener: Listener): void;
  removeListener(id: string): void;
}
