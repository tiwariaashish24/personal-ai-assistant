"use client";

import { useEffect, useMemo, useState } from "react";

type Node = { id:string; name:string; description:string; category:string; confidence:number; importance:number; sourceRef?:string; createdAt:string; updatedAt:string };
type Edge = { id:string; source:string; target:string; relationship:string; bidirectional:boolean; confidence:number };
type Graph = { nodes:Node[]; edges:Edge[] };
const palette:Record<string,string>={project:"#52d8ff",technology:"#a88cff",preference:"#ffc76c",person:"#ff75b5",goal:"#83e0a1"};

export default function MemoryGraphDashboard(){
 const [graph,setGraph]=useState<Graph>({nodes:[],edges:[]});const [query,setQuery]=useState("");const [selected,setSelected]=useState<Node|null>(null);const [error,setError]=useState("");const [name,setName]=useState("");const [category,setCategory]=useState("project");const [description,setDescription]=useState("");
 async function refresh(q=query){try{const r=await window.lisa.getMemoryGraph(q);if(r.error)throw new Error(r.error);setGraph((r.data as Graph)||{nodes:[],edges:[]});setError("")}catch(e){setError(e instanceof Error?e.message:"Memory graph unavailable")}}
 useEffect(()=>{void refresh("")},[]);
 const filtered=useMemo(()=>graph.nodes,[graph]);
 async function add(){if(!name.trim())return;const r=await window.lisa.saveMemoryNode({name,category,description,confidence:.9,importance:.6,properties:{}});if(r.error){setError(r.error);return}setName("");setDescription("");await refresh()}
 async function remove(){if(!selected)return;const r=await window.lisa.deleteMemoryNode(selected.id);if(r.error){setError(r.error);return}setSelected(null);await refresh()}
 return <section className="memory-graph-panel inner-panel"><header><h2>Personal knowledge graph</h2><span>{graph.nodes.length} nodes · {graph.edges.length} relationships</span></header>
 <div className="memory-graph-controls"><input aria-label="Search memory graph" value={query} onChange={e=>setQuery(e.target.value)} placeholder="Search memories"/><button onClick={()=>void refresh()}>Search</button></div>
 {error&&<p role="alert">{error}</p>}
 <div className="memory-graph-view" aria-label="Stored memory graph">{filtered.length===0?<p>No saved memories yet.</p>:filtered.map((n,i)=><button key={n.id} className="memory-node" style={{borderColor:palette[n.category]||"#72d8ff",left:`${12+(i*31)%76}%`,top:`${20+(i*47)%65}%`}} onClick={()=>setSelected(n)}>{n.name}<small>{n.category}</small></button>)}</div>
 <div className="memory-graph-edges">{graph.edges.map(e=><button key={e.id} onClick={()=>setSelected(graph.nodes.find(n=>n.id===e.source)||null)}>{graph.nodes.find(n=>n.id===e.source)?.name} —{e.relationship}→ {graph.nodes.find(n=>n.id===e.target)?.name}</button>)}</div>
 {selected&&<aside className="memory-detail"><h3>{selected.name}</h3><p>{selected.description||"No description"}</p><p>{selected.category} · confidence {selected.confidence} · importance {selected.importance}</p><button onClick={()=>void remove()}>Delete memory</button><button onClick={()=>setSelected(null)}>Close</button></aside>}
 <form onSubmit={e=>{e.preventDefault();void add()}} className="memory-add"><input value={name} onChange={e=>setName(e.target.value)} placeholder="Memory name"/><select value={category} onChange={e=>setCategory(e.target.value)}><option>project</option><option>technology</option><option>preference</option><option>person</option><option>goal</option></select><input value={description} onChange={e=>setDescription(e.target.value)} placeholder="Description"/><button>Add memory</button></form>
 </section>
}
