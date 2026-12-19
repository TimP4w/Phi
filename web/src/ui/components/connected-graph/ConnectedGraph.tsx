import {
  Controls,
  Edge,
  MiniMap,
  Node,
  ReactFlow,
  useEdgesState,
  useNodesState,
  useReactFlow,
} from "@xyflow/react";
import { useState, useMemo, useEffect, useLayoutEffect, useRef } from "react";
import { observer } from "mobx-react-lite";
import { useNavigationType } from "react-router-dom";
import {
  KubeResource,
  VisualizationNodeData,
} from "../../../core/fluxTree/models/tree";
import { FluxTreeStore } from "../../../core/fluxTree/stores/fluxTree.store";
import { LayoutTreeUseCase } from "../../../core/fluxTree/usecases/LayoutTree.usecase";
import { useInjection } from "inversify-react";
import { TYPES } from "../../../core/shared/types";
import Deployment from "../object/Deployment";
import Pod from "../object/Pod";
import Resource from "../object/Resource";
import {
  ResourceFilter,
  hasActiveResourceFilter,
  nodeMatchesFilter,
} from "../../shared/resourceFilter";

type ConnectedGraphProps = {
  rootResource?: KubeResource;
  onResourceClick: (resource: KubeResource) => void;
  filter?: ResourceFilter;
  treeSize?: number;
};

const ConnectedGraph: React.FC<ConnectedGraphProps> = observer(
  ({ rootResource, onResourceClick, filter, treeSize }: ConnectedGraphProps) => {
  const layoutTreeUseCase = useInjection<LayoutTreeUseCase>(
    TYPES.LayoutTreeUseCase,
  );
  const fluxTreeStore = useInjection(FluxTreeStore);
  const tree = fluxTreeStore.tree;
  const [rawNodes, setRawNodes] = useState<Node<VisualizationNodeData>[]>([]);
  const [rawEdges, setRawEdges] = useState<Edge[]>([]);
  const [nodes, setNodes, onNodesChange] = useNodesState<
    Node<VisualizationNodeData>
  >([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);

  const { fitView } = useReactFlow();
  const navigationType = useNavigationType();
  const [shouldLayout, setShouldLayout] = useState(false);

  const nodeTypes = useMemo(
    () => ({ resource: Resource, deployment: Deployment, pod: Pod }),
    [],
  );

  const rootUid = rootResource?.uid;

  // Signature of the visible subtree's *shape*, read from the store's current tree
  // so a status-only patch neither changes it nor triggers a re-layout.
  const topologyKey = useMemo(() => {
    const root = rootUid ? fluxTreeStore.findResourceByUid(rootUid) : undefined;
    if (!root) return "";
    const parts: string[] = [];
    const seen = new Set<string>();
    const walk = (n: KubeResource, parentUid: string) => {
      if (seen.has(n.uid)) return;
      seen.add(n.uid);
      parts.push(`${n.uid}<${parentUid}`);
      for (const child of n.children) walk(child, n.uid);
    };
    walk(root, "");
    return parts.sort().join("|");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rootUid, tree, treeSize]);

  const previousRootUid = useRef<string | null>(null);
  const prevFilterRef = useRef<ResourceFilter | undefined>(undefined);
  const fitAfterLayoutRef = useRef(false);
  const isLayingOut = useRef(false);
  const layoutPending = useRef(false);
  const layoutDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const layoutThrottleStart = useRef<number | null>(null);
  const LAYOUT_MAX_WAIT = 300;

  // A request made while a layout is in flight is replayed once it settles.
  const requestLayout = () => {
    if (isLayingOut.current) layoutPending.current = true;
    else setShouldLayout(true);
  };

  // Reset tree when navigating to new node
  useLayoutEffect(() => {
    if (previousRootUid.current !== (rootUid ?? null)) {
      previousRootUid.current = rootUid ?? null;
      setRawNodes([]);
      setRawEdges([]);
      setNodes([]);
      setEdges([]);
      fitView();
      requestLayout();
      fitAfterLayoutRef.current = true; // fit once the first layout resolves
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rootUid, setNodes, setEdges, fitView]);

  useEffect(() => {
    if (navigationType !== "POP" || !rootUid) return;
    fitAfterLayoutRef.current = true;
    const t = setTimeout(() => fitView({ duration: 300 }), 80);
    return () => clearTimeout(t);
  }, [navigationType, rootUid, fitView]);

  useEffect(() => {
    if (!rootUid || !shouldLayout || isLayingOut.current) return;
    const run = (uid: string) => {
      isLayingOut.current = true;
      layoutTreeUseCase
        .execute({ nodeId: uid })
        .then(({ nodes: layoutedNodes, edges: layoutedEdges }) => {
          if (previousRootUid.current !== uid) return;
          setRawNodes(layoutedNodes);
          setRawEdges(layoutedEdges);
        })
        .catch(() => {})
        .finally(() => {
          isLayingOut.current = false;
          if (layoutPending.current && previousRootUid.current) {
            layoutPending.current = false;
            run(previousRootUid.current);
          } else {
            setShouldLayout(false);
          }
        });
    };
    run(rootUid);
  }, [shouldLayout, rootUid, layoutTreeUseCase]);

  // A rebuilt tree with the same shape (status-only patches) swaps each card's
  // resource for the store's current object without re-running ELK.
  useEffect(() => {
    setRawNodes((prev) => {
      let changed = false;
      const next = prev.map((n) => {
        const live = fluxTreeStore.findResourceByUid(n.id);
        if (!live || live === n.data.treeNode) return n;
        changed = true;
        return { ...n, data: { ...n.data, treeNode: live } };
      });
      return changed ? next : prev;
    });
  }, [tree, fluxTreeStore]);

  // Re-layout when the visible subtree's shape changes (add/remove/reparent).
  // Throttled: fires at most once per LAYOUT_MAX_WAIT ms so a sustained burst of
  // patches doesn't delay layout indefinitely the way a pure debounce would.
  useEffect(() => {
    if (!rootUid || previousRootUid.current !== rootUid) return;

    const now = Date.now();
    if (layoutThrottleStart.current === null) layoutThrottleStart.current = now;
    const elapsed = now - layoutThrottleStart.current;
    const delay = Math.max(0, LAYOUT_MAX_WAIT - elapsed);

    if (layoutDebounceRef.current) clearTimeout(layoutDebounceRef.current);
    layoutDebounceRef.current = setTimeout(() => {
      layoutThrottleStart.current = null;
      requestLayout();
    }, delay);

    return () => {
      if (layoutDebounceRef.current) clearTimeout(layoutDebounceRef.current);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [topologyKey, rootUid]);

  // Apply filter: re-run ELK on visible subset so layout is tight (no gaps).
  // Bridge edges reconnect visible nodes through removed intermediates.
  useEffect(() => {
    if (rawNodes.length === 0) return;

    const filterChanged = filter !== prevFilterRef.current;
    prevFilterRef.current = filter;
    const shouldFitView = filterChanged || fitAfterLayoutRef.current;
    fitAfterLayoutRef.current = false;

    let fitTimeout: ReturnType<typeof setTimeout> | undefined;

    if (!hasActiveResourceFilter(filter)) {
      setNodes(rawNodes);
      setEdges(rawEdges);
      if (shouldFitView)
        fitTimeout = setTimeout(() => fitView({ duration: 300 }), 50);
      return () => {
        if (fitTimeout) clearTimeout(fitTimeout);
      };
    }

    // Build visible set
    const visibleIds = new Set<string>();
    for (const n of rawNodes) {
      if (nodeMatchesFilter(n.data.treeNode, filter)) visibleIds.add(n.id);
    }
    if (rootUid) visibleIds.add(rootUid);

    const filteredNodes = rawNodes.filter((n) => visibleIds.has(n.id));

    // target → source mapping from original edges
    const parentOf = new Map<string, string>();
    for (const e of rawEdges) parentOf.set(e.target, e.source);

    // Walk up through invisible intermediates to find the nearest visible ancestor
    const nearestVisibleAncestor = (nodeId: string): string | null => {
      let cur = parentOf.get(nodeId);
      while (cur !== undefined) {
        if (visibleIds.has(cur)) return cur;
        cur = parentOf.get(cur);
      }
      return null;
    };

    // Build bridged edge set (one edge per visible node, to its nearest visible ancestor)
    const bridgedEdges: Edge[] = [];
    const connected = new Set<string>();
    for (const n of filteredNodes) {
      if (!parentOf.has(n.id)) continue; // root
      const directParent = parentOf.get(n.id)!;
      const ancestor = visibleIds.has(directParent)
        ? directParent
        : nearestVisibleAncestor(directParent);
      if (ancestor && !connected.has(n.id)) {
        bridgedEdges.push({
          id: `${ancestor}-${n.id}`,
          source: ancestor,
          target: n.id,
          type: "smoothstep",
          animated: true,
        });
        connected.add(n.id);
      }
    }

    let cancelled = false;
    layoutTreeUseCase
      .relayout(filteredNodes, bridgedEdges)
      .then(({ nodes: ln, edges: le }) => {
        if (cancelled) return;
        setNodes(ln);
        setEdges(le);
        if (shouldFitView)
          fitTimeout = setTimeout(() => fitView({ duration: 300 }), 50);
      });

    return () => {
      cancelled = true;
      if (fitTimeout) clearTimeout(fitTimeout);
    };
  }, [
    rawNodes,
    rawEdges,
    filter,
    rootUid,
    setNodes,
    setEdges,
    fitView,
    layoutTreeUseCase,
  ]);

  return (
    <ReactFlow
      nodes={nodes}
      edges={edges}
      onNodesChange={onNodesChange}
      onEdgesChange={onEdgesChange}
      fitView
      nodeTypes={nodeTypes}
      minZoom={0.2}
      maxZoom={4}
      nodesDraggable={false}
      colorMode={"dark"}
      onNodeClick={(_, node) => {
        onResourceClick(node?.data.treeNode);
      }}
    >
      <MiniMap />
      <Controls />
    </ReactFlow>
  );
  },
);

export default ConnectedGraph;
