import { createContext, useContext } from "react";
import { createStore, useStore, type StoreApi } from "zustand";
import { moveItem } from "./layout";
import type { Assertion, Expectation, Timeline, Turn } from "./types";

/** What the editor changes before a save. The metadata (name, ACs, languages, route) lives in the form. */
export interface DraftBody {
  turns: Turn[];
  expectations: Expectation[];
  agentAssertions: Assertion[];
}

export interface DraftState extends DraftBody {
  /** Features the author ticked beyond what the languages imply (route picker, route request). */
  features: string[];
  /** The body as last saved or loaded: dirty is a comparison with it. */
  baseline: string;
  addTurn: (turn: Turn) => void;
  updateTurn: (index: number, patch: Partial<Turn>) => void;
  removeTurn: (index: number) => void;
  moveTurn: (from: number, to: number) => void;
  addExpectation: (expectation: Expectation) => void;
  updateExpectation: (index: number, patch: Partial<Expectation>) => void;
  removeExpectation: (index: number) => void;
  addAssertion: (assertion: Assertion) => void;
  updateAssertion: (index: number, patch: Partial<Assertion>) => void;
  removeAssertion: (index: number) => void;
  toggleFeature: (feature: string) => void;
  markSaved: () => void;
}

export const bodyOf = (state: DraftBody): DraftBody => ({
  turns: state.turns,
  expectations: state.expectations,
  agentAssertions: state.agentAssertions,
});

const fingerprint = (body: DraftBody): string => JSON.stringify(bodyOf(body));

function replaceAt<T>(items: readonly T[], index: number, patch: Partial<T>): T[] {
  return items.map((item, at) => (at === index ? { ...item, ...patch } : item));
}

function removeAt<T>(items: readonly T[], index: number): T[] {
  return items.filter((_, at) => at !== index);
}

export function initialBody(timeline: Pick<Timeline, "turns" | "expectations" | "agentAssertions">): DraftBody {
  return { turns: timeline.turns, expectations: timeline.expectations, agentAssertions: timeline.agentAssertions };
}

/**
 * A store per mounted editor, never a module singleton: two editors, or one editor after another, never
 * share a draft. Server data and the URL are not copied in.
 */
export function createDraftStore(initial: DraftBody): StoreApi<DraftState> {
  return createStore<DraftState>()((set) => ({
    ...initial,
    features: [],
    baseline: fingerprint(initial),
    addTurn: (turn) => set((s) => ({ turns: [...s.turns, turn] })),
    updateTurn: (index, patch) => set((s) => ({ turns: replaceAt(s.turns, index, patch) })),
    removeTurn: (index) => set((s) => ({ turns: removeAt(s.turns, index) })),
    moveTurn: (from, to) => set((s) => ({ turns: moveItem(s.turns, from, to) })),
    addExpectation: (expectation) => set((s) => ({ expectations: [...s.expectations, expectation] })),
    updateExpectation: (index, patch) => set((s) => ({ expectations: replaceAt(s.expectations, index, patch) })),
    removeExpectation: (index) => set((s) => ({ expectations: removeAt(s.expectations, index) })),
    addAssertion: (assertion) => set((s) => ({ agentAssertions: [...s.agentAssertions, assertion] })),
    updateAssertion: (index, patch) => set((s) => ({ agentAssertions: replaceAt(s.agentAssertions, index, patch) })),
    removeAssertion: (index) => set((s) => ({ agentAssertions: removeAt(s.agentAssertions, index) })),
    toggleFeature: (feature) =>
      set((s) => ({ features: s.features.includes(feature) ? s.features.filter((f) => f !== feature) : [...s.features, feature] })),
    markSaved: () => set((s) => ({ baseline: fingerprint(s) })),
  }));
}

export const DraftStoreContext = createContext<StoreApi<DraftState> | null>(null);

export function useDraft<T>(selector: (state: DraftState) => T): T {
  const store = useContext(DraftStoreContext);
  if (store === null) throw new Error("useDraft needs a DraftStoreContext provider");
  return useStore(store, selector);
}

export function useDraftStore(): StoreApi<DraftState> {
  const store = useContext(DraftStoreContext);
  if (store === null) throw new Error("useDraftStore needs a DraftStoreContext provider");
  return store;
}

export const isBodyDirty = (state: DraftState): boolean => fingerprint(state) !== state.baseline;
