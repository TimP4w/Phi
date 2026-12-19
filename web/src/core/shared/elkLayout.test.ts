import { describe, it, expect } from "vitest";
import ELK from "elkjs/lib/elk.bundled.js";
import { layoutWithElk } from "./elkLayout";

const elk = new ELK();
const nodes = [
  { id: "a", data: { label: "a" }, position: { x: 0, y: 0 } },
  { id: "b", data: { label: "b" }, position: { x: 0, y: 0 } },
];
const edges = [{ id: "a-b", source: "a", target: "b" }];

describe("layoutWithElk", () => {
  it("positions nodes, keeps their data and edges, and sets horizontal handles for RIGHT", async () => {
    const out = await layoutWithElk(elk, { "elk.algorithm": "layered", "elk.direction": "RIGHT" }, nodes, edges);
    expect(out.nodes.map((n) => n.id)).toEqual(["a", "b"]);
    expect(out.nodes[0].data).toEqual({ label: "a" });
    expect(out.nodes[1].position.x).toBeGreaterThan(out.nodes[0].position.x);
    expect(out.nodes[0]).toMatchObject({ targetPosition: "left", sourcePosition: "right" });
    expect(out.edges.map((e) => e.id)).toEqual(["a-b"]);
  });

  it("uses vertical handles for a non-RIGHT direction", async () => {
    const out = await layoutWithElk(elk, { "elk.algorithm": "layered", "elk.direction": "DOWN" }, nodes, edges);
    expect(out.nodes[0]).toMatchObject({ targetPosition: "top", sourcePosition: "bottom" });
    expect(out.nodes[1].position.y).toBeGreaterThan(out.nodes[0].position.y);
  });

  it("returns an empty graph for no nodes", async () => {
    const out = await layoutWithElk(elk, { "elk.algorithm": "layered" }, [], []);
    expect(out).toEqual({ nodes: [], edges: [] });
  });
});
