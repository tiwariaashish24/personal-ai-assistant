"use client";

import dynamic from "next/dynamic";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import * as THREE from "three";

const ForceGraph3D = dynamic(() => import("react-force-graph-3d"), {
  ssr: false,
  loading: () => (
    <div className="mg3d-fallback" role="status">
      Initializing 3D neural graph…
    </div>
  ),
});

export const MEMORY_CATEGORY_COLORS: Record<string, string> = {
  profile: "#38e1ff",
  skill: "#22d3ee",
  project: "#52d8ff",
  technology: "#a88cff",
  preference: "#ffc76c",
  goal: "#4ade80",
  person: "#ff75b5",
  decision: "#fb923c",
  experience: "#818cf8",
  health: "#f87171",
  financial: "#facc15",
  user_fact: "#7dd3fc",
};

export function categoryColor(category: string): string {
  return MEMORY_CATEGORY_COLORS[category.toLowerCase()] || "#72d8ff";
}

type GraphNode3D = MemoryNodeRecord & {
  x?: number;
  y?: number;
  z?: number;
};

type GraphLink3D = {
  id: string;
  source: string | GraphNode3D;
  target: string | GraphNode3D;
  relationship: string;
  bidirectional: boolean;
  confidence: number;
  evidenceRef?: string;
};

type Props = {
  graph: MemoryGraphData;
  selectedNodeId: string | null;
  selectedEdgeId: string | null;
  onSelectNode: (node: MemoryNodeRecord) => void;
  onSelectEdge: (edge: MemoryEdgeRecord) => void;
  onClearSelection: () => void;
};

function makeLabelSprite(text: string, color: string, selected: boolean): THREE.Sprite {
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  const label = text.length > 26 ? `${text.slice(0, 25)}…` : text;
  const fontSize = selected ? 34 : 28;
  canvas.width = 512;
  canvas.height = 96;
  if (ctx) {
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.font = `${selected ? "700" : "600"} ${fontSize}px "Segoe UI", system-ui, sans-serif`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    const metrics = ctx.measureText(label);
    const pillW = Math.min(canvas.width - 20, Math.max(90, metrics.width + 36));
    const pillH = selected ? 52 : 44;
    const x = (canvas.width - pillW) / 2;
    const y = (canvas.height - pillH) / 2;
    ctx.fillStyle = selected ? "rgba(8, 22, 42, 0.92)" : "rgba(6, 12, 24, 0.72)";
    ctx.strokeStyle = selected ? color : "rgba(148, 163, 184, 0.35)";
    ctx.lineWidth = selected ? 3 : 1.5;
    ctx.beginPath();
    ctx.roundRect(x, y, pillW, pillH, pillH / 2);
    ctx.fill();
    ctx.stroke();
    ctx.fillStyle = selected ? "#f8fafc" : "#dce7f7";
    ctx.fillText(label, canvas.width / 2, canvas.height / 2 + 1);
  }
  const texture = new THREE.CanvasTexture(canvas);
  texture.needsUpdate = true;
  const material = new THREE.SpriteMaterial({ map: texture, transparent: true, depthWrite: false });
  const sprite = new THREE.Sprite(material);
  sprite.scale.set(34, 6.4, 1);
  return sprite;
}

export default function MemoryGraph3D({
  graph,
  selectedNodeId,
  selectedEdgeId,
  onSelectNode,
  onSelectEdge,
  onClearSelection,
}: Props) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fgRef = useRef<any>(null);
  const [size, setSize] = useState({ width: 720, height: 420 });
  const [webglError, setWebglError] = useState("");
  const [hoverText, setHoverText] = useState("");

  useEffect(() => {
    try {
      const testCanvas = document.createElement("canvas");
      const gl = testCanvas.getContext("webgl2") || testCanvas.getContext("webgl");
      if (!gl) {
        setWebglError("WebGL is unavailable in this window. Use the memory list and detail panel below.");
      }
    } catch {
      setWebglError("WebGL initialization failed.");
    }
  }, []);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const measure = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 100 && rect.height > 100) {
        setSize({ width: Math.floor(rect.width), height: Math.floor(rect.height) });
      }
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const graphData = useMemo(() => {
    const nodeIds = new Set(graph.nodes.map((n) => n.id));
    return {
      nodes: graph.nodes.map((n) => ({ ...n })),
      links: graph.edges
        .filter((e) => nodeIds.has(e.source) && nodeIds.has(e.target))
        .map((e) => ({
          id: e.id,
          source: e.source,
          target: e.target,
          relationship: e.relationship,
          bidirectional: e.bidirectional,
          confidence: e.confidence,
          evidenceRef: e.evidenceRef,
        })),
    };
  }, [graph]);

  const focusNode = useCallback((node: GraphNode3D) => {
    const fg = fgRef.current;
    if (!fg || node.x === undefined || node.y === undefined || node.z === undefined) return;
    const distance = 95;
    const distRatio = 1 + distance / Math.hypot(node.x || 1, node.y || 1, node.z || 1);
    fg.cameraPosition(
      { x: (node.x || 0) * distRatio, y: (node.y || 0) * distRatio, z: (node.z || 0) * distRatio },
      { x: node.x || 0, y: node.y || 0, z: node.z || 0 },
      750,
    );
  }, []);

  useEffect(() => {
    if (!selectedNodeId || !fgRef.current) return;
    const target = graphData.nodes.find((n) => n.id === selectedNodeId) as GraphNode3D | undefined;
    if (target && target.x !== undefined) {
      focusNode(target);
    }
  }, [selectedNodeId, graphData.nodes, focusNode]);

  const resetCamera = () => {
    fgRef.current?.zoomToFit?.(650, 48);
  };

  const nodeThreeObject = useCallback(
    (rawNode: object) => {
      const node = rawNode as GraphNode3D;
      const isSelected = node.id === selectedNodeId;
      const baseColor = categoryColor(node.category);
      const radius = 3.2 + (node.importance || 0.5) * 4.2 + (isSelected ? 1.8 : 0);

      const group = new THREE.Group();
      const sphereGeo = new THREE.SphereGeometry(radius, 24, 24);
      const sphereMat = new THREE.MeshStandardMaterial({
        color: new THREE.Color(baseColor),
        emissive: new THREE.Color(baseColor),
        emissiveIntensity: node.outdated ? 0.25 : isSelected ? 0.95 : 0.6,
        roughness: 0.22,
        metalness: 0.15,
        transparent: true,
        opacity: node.outdated ? 0.58 : 0.96,
      });
      group.add(new THREE.Mesh(sphereGeo, sphereMat));

      const haloGeo = new THREE.SphereGeometry(radius * 1.48, 18, 18);
      const haloMat = new THREE.MeshBasicMaterial({
        color: new THREE.Color(baseColor),
        transparent: true,
        opacity: isSelected ? 0.28 : 0.12,
        depthWrite: false,
      });
      group.add(new THREE.Mesh(haloGeo, haloMat));

      if (isSelected || node.sensitive) {
        const ringGeo = new THREE.RingGeometry(radius * 1.55, radius * 1.82, 32);
        const ringMat = new THREE.MeshBasicMaterial({
          color: node.sensitive && !isSelected ? "#f87171" : "#e0f2fe",
          side: THREE.DoubleSide,
          transparent: true,
          opacity: isSelected ? 0.85 : 0.65,
        });
        const ring = new THREE.Mesh(ringGeo, ringMat);
        ring.rotation.x = Math.PI / 2;
        group.add(ring);
      }

      const sprite = makeLabelSprite(node.name, baseColor, isSelected);
      sprite.position.set(0, radius + 5.2, 0);
      group.add(sprite);
      return group;
    },
    [selectedNodeId],
  );

  if (webglError) {
    return (
      <div className="mg3d-container">
        <div className="mg3d-fallback" role="status">{webglError}</div>
      </div>
    );
  }

  return (
    <div ref={containerRef} className="mg3d-container" aria-label="Interactive 3D neural memory graph">
      <div className="mg3d-toolbar">
        <button type="button" className="mg-chip-btn" onClick={resetCamera}>Reset camera</button>
        <span className="mg3d-hint">Drag to rotate · Scroll to zoom · Right-drag to pan</span>
      </div>
      {hoverText ? <div className="mg3d-hover-tooltip">{hoverText}</div> : null}
      {graph.nodes.length === 0 ? (
        <div className="mg3d-fallback">
          No stored memories match the current filter. Save a memory or say “Remember that…” to populate your 3D graph.
        </div>
      ) : (
        <ForceGraph3D
          ref={fgRef}
          width={size.width}
          height={size.height}
          graphData={graphData}
          backgroundColor="#040711"
          showNavInfo={false}
          nodeId="id"
          nodeLabel={() => ""}
          nodeThreeObject={nodeThreeObject}
          nodeThreeObjectExtend={false}
          linkColor={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            if (l.id === selectedEdgeId) return "#ffffff";
            return "rgba(82, 216, 255, 0.42)";
          }}
          linkWidth={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            return l.id === selectedEdgeId ? 2.4 : 0.7 + (l.confidence || 0.5) * 1.1;
          }}
          linkOpacity={0.78}
          linkCurvature={0.14}
          linkDirectionalArrowLength={3.4}
          linkDirectionalArrowRelPos={0.86}
          linkDirectionalParticles={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            return l.id === selectedEdgeId ? 4 : 2;
          }}
          linkDirectionalParticleWidth={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            return l.id === selectedEdgeId ? 2.2 : 1.3;
          }}
          linkDirectionalParticleSpeed={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            return 0.003 + (l.confidence || 0.5) * 0.004;
          }}
          linkDirectionalParticleColor={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            return l.id === selectedEdgeId ? "#fef08a" : "#52d8ff";
          }}
          onNodeHover={(rawNode: object | null) => {
            if (!rawNode) {
              setHoverText("");
              return;
            }
            const n = rawNode as GraphNode3D;
            setHoverText(`${n.name} (${n.category}) · conf ${Math.round((n.confidence || 0) * 100)}%${n.outdated ? " · outdated" : ""}`);
          }}
          onLinkHover={(rawLink: object | null) => {
            if (!rawLink) {
              setHoverText("");
              return;
            }
            const l = rawLink as GraphLink3D;
            const s = typeof l.source === "object" ? l.source.name : l.source;
            const t = typeof l.target === "object" ? l.target.name : l.target;
            setHoverText(`${s} —${l.relationship}${l.bidirectional ? "↔" : "→"} ${t} (${Math.round((l.confidence || 0) * 100)}%)`);
          }}
          onNodeClick={(rawNode: object) => {
            const n = rawNode as GraphNode3D;
            onSelectNode(n);
            focusNode(n);
          }}
          onLinkClick={(rawLink: object) => {
            const l = rawLink as GraphLink3D;
            const srcId = typeof l.source === "object" ? l.source.id : l.source;
            const tgtId = typeof l.target === "object" ? l.target.id : l.target;
            onSelectEdge({
              id: l.id,
              source: srcId,
              target: tgtId,
              relationship: l.relationship,
              bidirectional: l.bidirectional,
              confidence: l.confidence,
              evidenceRef: l.evidenceRef,
            });
          }}
          onBackgroundClick={onClearSelection}
          warmupTicks={40}
          cooldownTicks={90}
        />
      )}
    </div>
  );
}
