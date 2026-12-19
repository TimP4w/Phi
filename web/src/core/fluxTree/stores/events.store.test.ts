import { describe, it, expect } from "vitest";
import { EventsStore } from "./events.store";
import { KubeEvent } from "../models/kubeEvent";

const event = (over: Partial<KubeEvent> = {}): KubeEvent =>
  Object.assign(Object.create(KubeEvent.prototype), {
    uid: "e1",
    type: "Normal",
    resourceUID: "res-1",
    ...over,
  }) as KubeEvent;

describe("EventsStore", () => {
  it("adds a new event", () => {
    const s = new EventsStore();
    s.addEvent(event({ uid: "e1" }));
    expect(s.events).toHaveLength(1);
  });

  it("replaces an existing event with the same uid rather than duplicating", () => {
    const s = new EventsStore();
    s.addEvent(event({ uid: "e1", message: "first" } as Partial<KubeEvent>));
    s.addEvent(event({ uid: "e1", message: "second" } as Partial<KubeEvent>));
    expect(s.events).toHaveLength(1);
    expect((s.events[0] as KubeEvent & { message: string }).message).toBe("second");
  });

  it("filters events by resource uid", () => {
    const s = new EventsStore();
    s.setEvents([event({ uid: "a", resourceUID: "r1" }), event({ uid: "b", resourceUID: "r2" })]);
    expect(s.eventsForResource("r1").map((e) => e.uid)).toEqual(["a"]);
  });
});
