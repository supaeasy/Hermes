import { authFetch } from "./authSession";
import { getBook, type Book } from "./api";

export type IssueEdition = {
 bookId: string; title: string; segment: number; pageStart: number | null; pageEnd: number | null;
 coverPage: number | null; identityEvidence: string; startEvidence: string; endEvidence: string;
 coverEvidence: string; modified: number; size: number; pageCount: number; status: string; sharedPages: boolean;
};
export type JourneyStep = {
 id: string; issueId: string; position: number;
 comic: { series: string; number: string; numberKind: string; publisher: string; startYear: number | null };
 completed: boolean; skipped: boolean; preferredBook: string; status: string; editions: IssueEdition[];
 resume: {bookId:string;page:number;modified:number;size:number} | null;
};
export type Journey = { id: string; name: string; source: string; version: string; current: string; total: number; completed: number; steps: JourneyStep[]; offset: number };
export type JourneyContext = { id: string; stepId: string; issueId: string; name: string; position: number; total: number; start: number; end: number | null };
async function request<T>(url: string, init?: RequestInit): Promise<T> {
 const response = await authFetch(url, init);
 if (!response.ok) throw new Error(`Journey request failed (${response.status}).`);
 return response.json() as Promise<T>;
}
export const startJourney = (order: number, signal?: AbortSignal) => request<{id: string}>(`/api/catalog/orders/${order}/journey`, {method: "POST", signal});
export const getJourney = (id: string, offset = 0, signal?: AbortSignal) => request<Journey>(`/api/journeys/${encodeURIComponent(id)}?offset=${offset}&limit=48`, {signal});
export const journeyState = (id: string, stepId: string, action: string, signal?: AbortSignal) => request(`/api/journeys/${encodeURIComponent(id)}/state`, {method: "PUT", headers: {"Content-Type": "application/json"}, body: JSON.stringify({stepId, action}), signal});
export const journeyPosition = (id: string, direction: string, step = "", signal?: AbortSignal) => request<{position: number | null}>(`/api/journeys/${encodeURIComponent(id)}/position?direction=${direction}&step=${encodeURIComponent(step)}`, {signal});
export const saveIssueSegment = (id: string, edition: IssueEdition) => request(`/api/issues/${encodeURIComponent(id)}/segments`, {method: "PUT", headers: {"Content-Type": "application/json"}, body: JSON.stringify(edition)});
export const saveJourneyResume = (id:string,step:string,bookId:string,page:number,modified:number,size:number,signal?:AbortSignal) => request(`/api/journeys/${encodeURIComponent(id)}/resume/${encodeURIComponent(step)}`,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({bookId,page,modified,size}),signal});

export function playableEdition(step: JourneyStep): IssueEdition | undefined {
 const editions = step.editions.filter(e => e.status === "verified" && e.pageStart !== null);
 return editions.find(e => e.bookId === step.preferredBook) ?? editions[0];
}
export async function journeyBook(journey: Journey, step: JourneyStep, chosen?: IssueEdition, signal?: AbortSignal, resume = false): Promise<Book> {
 const edition = chosen ?? playableEdition(step);
 if (!edition || edition.status !== "verified" || edition.pageStart === null) throw new Error("This issue has no verified start. Locate it before starting this step.");
 const book = await getBook(edition.bookId, signal);
 if (book.modified !== edition.modified || book.size !== edition.size || edition.pageStart < 1 || edition.pageStart > book.pageCount) throw new Error("The archive changed. Refresh its issue mapping.");
 await journeyState(journey.id, step.id, "select", signal);
 const saved=step.resume;
 const page=resume && saved && saved.bookId===book.id && saved.modified===book.modified && saved.size===book.size && saved.page>=edition.pageStart && saved.page<=(edition.pageEnd??book.pageCount) ? saved.page : edition.pageStart;
 await saveJourneyResume(journey.id,step.id,book.id,page,book.modified,book.size,signal);
 return {...book, readerEntry: {page, sourceModified: book.modified, sourceSize: book.size,
  journey: {id: journey.id, stepId: step.id, issueId: step.issueId, name: journey.name, position: step.position, total: journey.total, start:edition.pageStart, end: edition.pageEnd ?? (edition.endEvidence === "standalone_archive" ? book.pageCount : null)}}};
}
