import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

import { WebSocketServiceImpl } from "./webSocket.service.impl";
import { REALTIME_CONST } from "../../../../../core/realtime/constants/realtime.const";
import { connectionStatus } from "../../../../../core/realtime/connectionStatus";

class MockWebSocket {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSING = 2;
  static CLOSED = 3;
  static instances: MockWebSocket[] = [];
  readyState = MockWebSocket.OPEN;
  onopen: (() => void) | null = null;
  onmessage: ((e: MessageEvent) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: ((e: unknown) => void) | null = null;
  sent: string[] = [];
  closed = false;

  constructor(public url: string) {
    MockWebSocket.instances.push(this);
  }
  send(data: string) { this.sent.push(data); }
  close() { this.closed = true; this.onclose?.(); }
}

describe("WebSocketServiceImpl", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    connectionStatus.markConnected();
    MockWebSocket.instances = [];
    vi.stubGlobal("WebSocket", MockWebSocket);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  const connected = () => {
    const svc = new WebSocketServiceImpl();
    svc.connect();
    const ws = MockWebSocket.instances.at(-1)!;
    ws.onopen?.();
    return { svc, ws };
  };

  it("opens a socket and marks the connection live", () => {
    const { ws } = connected();
    expect(ws).toBeDefined();
    expect(connectionStatus.phase).toBe("connected");
  });

  it("dispatches non-control messages to listeners", () => {
    const { svc, ws } = connected();
    const handle = vi.fn();
    svc.addListener({ id: "l1", handle });
    ws.onmessage?.({ data: JSON.stringify({ type: "RESOURCE", message: "x" }) } as MessageEvent);
    expect(handle).toHaveBeenCalledWith(expect.objectContaining({ type: "RESOURCE" }));
  });

  it("captures the clientId from a CONNECTED frame and ignores PONG", () => {
    const { svc, ws } = connected();
    const handle = vi.fn();
    svc.addListener({ id: "l1", handle });
    ws.onmessage?.({ data: JSON.stringify({ type: REALTIME_CONST.CONNECTED, clientId: "abc" }) } as MessageEvent);
    ws.onmessage?.({ data: JSON.stringify({ type: REALTIME_CONST.PONG }) } as MessageEvent);
    expect(handle).not.toHaveBeenCalled();

    // The captured clientId is stamped onto outgoing messages.
    svc.sendMessage({ type: "X", clientId: "", message: "" });
    expect(JSON.parse(ws.sent[0]).clientId).toBe("abc");
  });

  it("ignores malformed frames without throwing", () => {
    const { ws } = connected();
    expect(() => ws.onmessage?.({ data: "not json" } as MessageEvent)).not.toThrow();
  });

  it("removes a listener by id", () => {
    const { svc, ws } = connected();
    const handle = vi.fn();
    svc.addListener({ id: "l1", handle });
    svc.removeListener("l1");
    ws.onmessage?.({ data: JSON.stringify({ type: "RESOURCE" }) } as MessageEvent);
    expect(handle).not.toHaveBeenCalled();
  });

  it("sends periodic ping frames while open", () => {
    const { ws } = connected();
    vi.advanceTimersByTime(5000);
    expect(JSON.parse(ws.sent.at(-1)!).type).toBe(REALTIME_CONST.PING);
  });

  it("does not send when the socket is not open", () => {
    const { svc, ws } = connected();
    ws.readyState = MockWebSocket.CLOSED;
    svc.sendMessage({ type: "X", clientId: "", message: "" });
    expect(ws.sent).toHaveLength(0);
  });

  const sentTypes = (ws: MockWebSocket) => ws.sent.map((s) => JSON.parse(s).type);

  // Drops the current socket and lets the backoff timer open a fresh one.
  const reconnected = (ws: MockWebSocket) => {
    ws.readyState = MockWebSocket.CLOSED;
    ws.onclose?.();
    vi.advanceTimersByTime(30000);
    const next = MockWebSocket.instances.at(-1)!;
    next.onopen?.();
    return next;
  };

  it("queues a send while connecting and flushes it on open", () => {
    const svc = new WebSocketServiceImpl();
    svc.connect();
    const ws = MockWebSocket.instances.at(-1)!;
    ws.readyState = MockWebSocket.CONNECTING;
    svc.sendMessage({ type: "X", clientId: "", message: "" });
    expect(ws.sent).toHaveLength(0);
    ws.readyState = MockWebSocket.OPEN;
    ws.onopen?.();
    expect(sentTypes(ws)).toEqual(["X"]);
  });

  it("replays metrics and log subscriptions after a reconnect", () => {
    const { svc, ws } = connected();
    svc.sendMessage({ type: REALTIME_CONST.START_WATCH_METRICS, message: { channel: "tree", uids: ["a"] } });
    svc.sendMessage({ type: REALTIME_CONST.START_WATCH_METRICS, message: { channel: "tree", uids: ["b"] } });
    svc.sendMessage({ type: REALTIME_CONST.START_WATCH_LOGS, message: "pod-1" });
    svc.sendMessage({ type: "X", clientId: "", message: "" });

    const next = reconnected(ws);
    const replayed = next.sent.map((s) => JSON.parse(s));
    expect(replayed).toEqual([
      expect.objectContaining({ type: REALTIME_CONST.START_WATCH_METRICS, message: { channel: "tree", uids: ["b"] } }),
      expect.objectContaining({ type: REALTIME_CONST.START_WATCH_LOGS, message: "pod-1" }),
    ]);
  });

  it("does not replay a metrics channel that was stopped", () => {
    const { svc, ws } = connected();
    svc.sendMessage({ type: REALTIME_CONST.START_WATCH_METRICS, message: { channel: "tree" } });
    svc.sendMessage({ type: REALTIME_CONST.START_WATCH_METRICS, message: { channel: "detail", uid: "u" } });
    svc.sendMessage({ type: REALTIME_CONST.STOP_WATCH_METRICS, message: { channel: "tree" } });

    const next = reconnected(ws);
    expect(next.sent.map((s) => JSON.parse(s).message)).toEqual([{ channel: "detail", uid: "u" }]);
  });

  it("does not replay a log watch that was stopped", () => {
    const { svc, ws } = connected();
    svc.sendMessage({ type: REALTIME_CONST.START_WATCH_LOGS, message: "pod-1" });
    svc.sendMessage({ type: REALTIME_CONST.STOP_WATCH_LOGS, message: "" });

    expect(reconnected(ws).sent).toEqual([]);
  });

  it("disconnect during backoff cancels the pending reconnect", () => {
    const { svc, ws } = connected();
    ws.readyState = MockWebSocket.CLOSED;
    ws.onclose?.();
    const before = MockWebSocket.instances.length;
    svc.disconnect();
    vi.advanceTimersByTime(60000);
    expect(MockWebSocket.instances.length).toBe(before);
    expect(ws.closed).toBe(false);
  });

  it("reconnects with backoff on an unexpected close", () => {
    const { ws } = connected();
    ws.onclose?.();
    expect(connectionStatus.phase).toBe("reconnecting");
    vi.advanceTimersByTime(30000);
    // A second socket was created by the reconnect attempt.
    expect(MockWebSocket.instances.length).toBeGreaterThan(1);
  });

  it("does not reconnect after an intentional disconnect", () => {
    const { svc } = connected();
    const before = MockWebSocket.instances.length;
    svc.disconnect();
    vi.advanceTimersByTime(30000);
    expect(MockWebSocket.instances.length).toBe(before);
  });

  it("gives up after the maximum number of retries", () => {
    const { ws } = connected();
    // Force past the retry ceiling: every reconnect attempt closes again without
    // ever reopening, so the count climbs to maxRetries.
    for (let i = 0; i < 12; i++) {
      const last = MockWebSocket.instances.at(-1)!;
      last.onclose?.();
      vi.advanceTimersByTime(30000);
    }
    expect(connectionStatus.phase).toBe("failed");
    expect(ws).toBeDefined();
  });
});
