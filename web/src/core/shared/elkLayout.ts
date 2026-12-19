import { Edge, Node } from "@xyflow/react";
import type { ELK, ElkExtendedEdge, ElkNode, LayoutOptions } from "elkjs/lib/elk.bundled.js";

export const ELK_NODE_WIDTH = 240;
export const ELK_NODE_HEIGHT = 96;

// layoutWithElk positions React Flow nodes with ELK, keeping node data/edges intact.
export async function layoutWithElk<T extends Record<string, unknown>>(
  elk: ELK,
  options: LayoutOptions,
  nodes: Node<T>[],
  edges: Edge[],
): Promise<{ nodes: Node<T>[]; edges: Edge[] }> {
  const isHorizontal = options["elk.direction"] === "RIGHT";
  const graph: ElkNode = {
    id: "root",
    layoutOptions: options,
    children: nodes.map((node) => ({
      ...node,
      targetPosition: isHorizontal ? "left" : "top",
      sourcePosition: isHorizontal ? "right" : "bottom",
      width: ELK_NODE_WIDTH,
      height: ELK_NODE_HEIGHT,
    })),
    edges: edges as unknown[] as ElkExtendedEdge[],
  };
  const layouted = await elk.layout(graph);
  if (!layouted.children) return { nodes: [], edges: [] };
  return {
    nodes: layouted.children.map((node) => ({
      ...node,
      position: { x: node.x!, y: node.y! },
    })) as unknown[] as Node<T>[],
    edges: (layouted.edges as unknown[] as Edge[]) || [],
  };
}
