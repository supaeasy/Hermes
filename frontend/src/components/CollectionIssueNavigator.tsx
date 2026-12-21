import { useCover } from "../hooks/useCover";
import { lazy, Suspense, useEffect, useState } from "react";
import { authFetch, currentAccount } from "../lib/authSession";
import { getBook, type Book } from "../lib/api";
import type { JourneyStep, IssueEdition } from "../lib/journeyApi";
import IssueCover from "./IssueCover";
import IssueMappingEditor from "./IssueMappingEditor";
import "../journey.css";
import OmnibusAnalysisPanel from "./OmnibusAnalysisPanel";
const BookShowcase = lazy(() => import("./BookShowcase"));

export default function CollectionIssueNavigator({book,onOpen,onClose}: {book:Book;onOpen:(book:Book)=>void;onClose:()=>void}) {
 const cover = useCover(book.id, book.modified, book.size, true);
 const [showcase,setShowcase]=useState(false);const [analysis,setAnalysis]=useState(false);
 const [issues,setIssues]=useState<JourneyStep[]>([]);const [offset,setOffset]=useState(0);const [revision,setRevision]=useState(0);const [error,setError]=useState("");const [loading,setLoading]=useState(true);
 useEffect(()=>{const controller=new AbortController();setLoading(true);void authFetch(`/api/books/${encodeURIComponent(book.id)}/issues/prepare?offset=${offset}`,{method:"POST",signal:controller.signal}).then(async r=>{if(!r.ok)throw new Error("Unable to load contained issues");const data=await r.json();if(!controller.signal.aborted)setIssues(data);}).catch(e=>{if(!controller.signal.aborted)setError(e.message);}).finally(()=>{if(!controller.signal.aborted)setLoading(false);});return()=>controller.abort();},[book.id,offset,revision]);
 async function open(e:IssueEdition){try{const current=await getBook(e.bookId);if(e.status!=="verified"||e.pageStart===null||current.modified!==e.modified||current.size!==e.size)throw new Error("Location changed. Revalidate the mapping.");onOpen({...current,readerEntry:{page:e.pageStart,sourceModified:e.modified,sourceSize:e.size}});}catch(e){setError(e instanceof Error?e.message:"Unable to open issue");}}
 return <section className="collection-issue-navigator"><div className="collection-edition-breadcrumb">
    <button type="button" onClick={onClose}>
      <span aria-hidden="true">&larr;</span> Collection
    </button>
  </div>
  <header className="collection-edition-header">
    <div className="collection-edition-art" ref={cover.containerRef}>
      {cover.state === "image" ? (
        <img src={cover.url} alt={book.title}
          onError={cover.onImageError} decoding="async"/>
      ) : (
        <span>Cover unavailable</span>
      )}
    </div>
    <div className="collection-edition-information">
      <span className="collection-edition-kicker">PHYSICAL EDITION</span>
      <h2 translate="no">{book.title}</h2>
      <div className="collection-edition-metadata">
        <span>{book.pageCount || "Unknown"} pages</span>
        <span>Original archive preserved</span>
      </div>
      <div className="collection-edition-actions">
        <button type="button" className="collection-read-primary"
          onClick={() => onOpen(book)}>Read omnibus</button>
        <button type="button"
          aria-expanded={showcase}
          onClick={() => setShowcase(v => !v)}>
          View in 3D
        </button>
        {currentAccount()?.role === "admin" && (
          <button type="button"
            aria-expanded={analysis}
            onClick={() => setAnalysis(v => !v)}>
            Recognition
          </button>
        )}
      </div>
    </div>
  </header>
  {showcase&&<Suspense fallback={<p>Loading showcase…</p>}><BookShowcase book={book}/></Suspense>}
  {currentAccount()?.role==="admin"&&analysis&&<OmnibusAnalysisPanel bookId={book.id}/>}
  <div className="collection-edition-section-heading">
    <h3>Contained issues</h3>
    <span>Original publications</span>
  </div>
  {error&&<p role="alert">{error}</p>}{loading?<p role="status">Loading sourced contents…</p>:issues.length===0?<p>No documented contained issues on this page. No page ranges have been inferred.</p>:<div className="collection-issue-grid">{issues.map(issue=><article key={`${issue.id}:${issue.position}`}><IssueCover issueId={issue.issueId} bookId={book.id}/><h3>{issue.comic.series} #{issue.comic.number}</h3><p>{issue.completed?"Completed":"Not marked completed"}</p>{issue.editions.filter(e=>e.bookId===book.id).map(e=><div key={e.segment}><p>Pages {e.pageStart??"unknown"}–{e.pageEnd??"unknown"} · {e.status}</p><small>Start: {e.startEvidence||"unknown"} · End: {e.endEvidence||"unknown"} · Cover: {e.coverEvidence||"unknown"}</small><button disabled={e.status!=="verified"||e.pageStart===null} onClick={()=>void open(e)}>Read issue</button></div>)}{currentAccount()?.role==="admin"&&<IssueMappingEditor issueId={issue.issueId} editions={issue.editions.filter(e=>e.bookId===book.id)} onSaved={()=>setRevision(r=>r+1)}/>}</article>)}</div>}
  <div className="pagination"><button disabled={offset===0||loading} onClick={()=>setOffset(Math.max(0,offset-48))}>Previous issues</button><button disabled={issues.length<48||loading} onClick={()=>setOffset(offset+48)}>Next issues</button></div>
 </section>;
}
