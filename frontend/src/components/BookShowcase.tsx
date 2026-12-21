import { useRef, useState } from "react";
import type { Book } from "../lib/api";
import { useCover } from "../hooks/useCover";
import "../showcase.css";

// Six CSS faces adapted from the reviewed prototype. No WebGL, idle animation,
// remote assets, inferred back-cover page, or dependency on experimental files.
export default function BookShowcase({book}:{book:Book}){
 const root=useRef<HTMLDivElement>(null);const cover=useCover(book.id,book.modified,book.size,true);
 const [angle,setAngle]=useState({x:-8,y:-28});const [zoom,setZoom]=useState(1);const [error,setError]=useState("");
 const drag=useRef<{x:number;y:number;rx:number;ry:number}|null>(null);
 const depth=Math.max(10,Math.min(58,(book.pageCount||120)/16));
 return <div className="native-showcase" ref={root}><div className="showcase-stage" ref={cover.containerRef} tabIndex={0} role="group" aria-label="Interactive book model. Arrow keys rotate; plus and minus zoom." onPointerDown={e=>{e.currentTarget.setPointerCapture(e.pointerId);drag.current={x:e.clientX,y:e.clientY,rx:angle.x,ry:angle.y};}} onPointerMove={e=>{if(drag.current)setAngle({x:Math.max(-55,Math.min(55,drag.current.rx-(e.clientY-drag.current.y)*.4)),y:drag.current.ry+(e.clientX-drag.current.x)*.6});}} onPointerUp={()=>{drag.current=null;}} onPointerCancel={()=>{drag.current=null;}} onKeyDown={e=>{if(!["ArrowLeft","ArrowRight","ArrowUp","ArrowDown","+","-"].includes(e.key))return;e.preventDefault();if(e.key==="+"||e.key==="-")setZoom(z=>Math.max(.6,Math.min(1.6,z+(e.key==="+"?.1:-.1))));else setAngle(a=>({x:Math.max(-55,Math.min(55,a.x+(e.key==="ArrowUp"?-10:e.key==="ArrowDown"?10:0))),y:a.y+(e.key==="ArrowLeft"?-15:e.key==="ArrowRight"?15:0)}));}}>
   <div className="showcase-shadow" aria-hidden="true"/><div className="showcase-book" style={{"--depth":`${depth}px`,transform:`scale(${zoom}) rotateX(${angle.x}deg) rotateY(${angle.y}deg)`} as React.CSSProperties}>
    <div className="showcase-face showcase-front">{cover.state==="image"?<img src={cover.url} alt={`${book.title} library cover`} draggable={false} onError={cover.onImageError}/>:<span>{book.title}<small>Cover unavailable</small></span>}</div>
    <div className="showcase-face showcase-back"><small>HERMES</small><strong translate="no">{book.title}</strong><span>Generated presentation back · original back artwork not verified</span></div>
    <div className="showcase-spine"><span translate="no">{book.title}</span></div><div className="showcase-edge"/><div className="showcase-top"/><div className="showcase-bottom"/>
   </div>
  </div><div className="showcase-controls"><button onClick={()=>setAngle(a=>({...a,y:a.y-30}))}>Rotate left</button><button onClick={()=>setAngle(a=>({...a,y:a.y+30}))}>Rotate right</button><button aria-label="Zoom out" onClick={()=>setZoom(z=>Math.max(.6,z-.1))}>−</button><button aria-label="Zoom in" onClick={()=>setZoom(z=>Math.min(1.6,z+.1))}>+</button><button onClick={()=>{setAngle({x:-8,y:-28});setZoom(1);}}>Reset</button><button onClick={()=>{if(document.fullscreenElement===root.current)void document.exitFullscreen();else void root.current?.requestFullscreen().catch(()=>setError("Fullscreen unavailable"));}}>Fullscreen</button></div><p>Library cover artwork · generated spine, edges and back · estimated thickness. Drag or use arrow keys. No automatic rotation.</p>{error&&<p role="alert">{error}</p>}</div>;
}
