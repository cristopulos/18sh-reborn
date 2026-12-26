// loanTrack.ts - the shared loan pool as the header and the loan panel show it.
//
// The engine broadcasts the pool, the rate and the bracket ends (`loanState`);
// everything here is derived from that broadcast and nothing is made up
// without it.

import type { GameState, LoanState } from './types';

/** Every game carries a loan block, but only variants with loans show it. */
export function shownLoanState(state: GameState | null): LoanState | null {
  const profile = state?.rulesProfile;
  if (profile && !profile.features?.includes('loans')) return null;
  return state?.loanState ?? null;
}

/**
 * Loans in the pool. The state counter is authoritative when present; the
 * rate track is only used if an older payload omits it.
 */
function loansTaken(state: GameState | null, ls: LoanState): number {
  if (typeof state?.loansTaken === 'number') return state.loansTaken;

  const brackets = (ls.brackets ?? []).filter((n) => typeof n === 'number' && n > 0);
  const step = ls.nextRate > ls.rate ? ls.nextRate - ls.rate : 0;
  if (step <= 0 || brackets.length === 0) {
    return ls.loansToNextRate === 0 ? ls.poolSize : 0;
  }
  const index = Math.round(ls.rate / step) - 1;
  const end = brackets[Math.max(0, Math.min(index, brackets.length - 1))];
  return Math.max(0, Math.min(ls.poolSize, end - ls.loansToNextRate));
}

export interface LoanSegment {
  rate: number;
  state: 'exhausted' | 'active' | 'future';
  /** Loans still free in this bracket. */
  remaining: number;
}

/** One segment per rate step; the states drive the colour. */
export function loanSegments(state: GameState | null, ls: LoanState): LoanSegment[] {
  const brackets = (ls.brackets ?? [])
    .filter((n) => typeof n === 'number' && n > 0)
    .sort((a, b) => a - b);
  if (brackets.length === 0) return [];

  // Uniform step ladder: nextRate − rate, or rate / segments at the cap.
  const step =
    ls.nextRate > ls.rate ? ls.nextRate - ls.rate : Math.max(1, Math.round(ls.rate / brackets.length));
  const taken = loansTaken(state, ls);
  const activeIndex = brackets.findIndex((end) => taken < end);

  return brackets.map((end, index) => {
    const prev = index === 0 ? 0 : brackets[index - 1];
    const takenInBracket = Math.max(0, Math.min(taken - prev, end - prev));
    return {
      rate: step * (index + 1),
      state: taken >= end ? 'exhausted' : index === activeIndex ? 'active' : 'future',
      remaining: Math.max(0, end - prev - takenInBracket),
    };
  });
}

/** Interest all companies together still owe in this operating round. */
export function loanInterestDue(state: GameState | null): number {
  let total = 0;
  for (const company of Object.values(state?.companies ?? {})) {
    if (typeof company.interestDue === 'number' && company.interestDue > 0) {
      total += company.interestDue;
    }
  }
  return total;
}

export interface LoanDebtor {
  name: string;
  loans: number;
  amount: number;
  isNext: boolean;
  distressed: boolean;
  color: string;
}

/**
 * Per-company debt ledger: only corps with loans, biggest amount first.
 * Amounts mirror the card rows (due now or loans × current rate between ORs).
 */
export function loanDebtors(state: GameState | null, ls: LoanState): LoanDebtor[] {
  const out: LoanDebtor[] = [];
  for (const [name, company] of Object.entries(state?.companies ?? {})) {
    const loans = typeof company.loans === 'number' && company.loans > 0 ? company.loans : 0;
    if (loans === 0) continue;
    const dueNow = typeof company.interestDue === 'number' ? company.interestDue : 0;
    out.push({
      name,
      loans,
      amount: dueNow > 0 ? dueNow : loans * ls.rate,
      isNext: dueNow <= 0,
      distressed: dueNow > 0 && company.cash < dueNow,
      color: company.color || '#888888',
    });
  }
  return out.sort((a, b) => b.amount - a.amount || a.name.localeCompare(b.name));
}
