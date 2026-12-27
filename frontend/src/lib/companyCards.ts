// companyCards.ts - what each company card shows, derived from the broadcast state.

import { resolveCompanyColors, type CompanyColorEntry } from './companyColors';
import { lastCertHolder } from './rulesProfile';
import type { Company, GameState } from './types';

export interface CompanyCardData {
  name: string;
  company: Company;
  treasuryShares: number;
  colors: CompanyColorEntry;
  presidentColor: string;
  status: '' | 'RED' | 'LIQUIDATED';
  interestAmount: number | null;
  loanDue: number | null;
  loanDueIsNext: boolean;
  distressed: boolean;
  /** 1-based position in the operating queue; null outside it. */
  queuePosition: number | null;
}

/**
 * The engine keeps the last OR's queue
 * in the payload through the following stock round, so the queue is only
 * real while the round is OR. Outside OR nothing is badged or re-ordered.
 */
export function operatingQueue(state: GameState | null): string[] {
  return state?.round === 'OR' ? [...new Set((state.orQueue ?? []).filter(Boolean))] : [];
}

/** The cards in display order: the operating queue first, then the payload's order. */
export function buildCompanyCards(state: GameState | null): CompanyCardData[] {
  if (!state) return [];

  const variant = state.gameVariant || '1846';

  const queuePosition = new Map<string, number>();
  operatingQueue(state).forEach((name, index) => {
    if (!queuePosition.has(name)) queuePosition.set(name, index + 1);
  });

  const cards: CompanyCardData[] = Object.entries(state.companies)
    .filter(([, company]) => company.status !== 'LIQUIDATED')
    .map(([name, company]) => {
      // Calculate treasury shares: sum of all shares owned by this company
      const treasuryShares = state.shares
        .filter(share => share.company === name && (share.owner === name || share.owner === 'REDEEMED'))
        .reduce((sum, share) => sum + share.count, 0);

      // Colors: the backend assigns them from the variant rules profile and
      // broadcasts them on the company; the local palette is the fallback for
      // old payloads that omit `color`/`textColor`.
      const colors = resolveCompanyColors(variant, name, company);

      // President name → player palette color (fallback: no dot).
      const presidentColor = company.president
        ? state.players?.[company.president]?.color ?? ''
        : '';

      // Phase E status: only the two known markers get styling; anything else is ignored.
      const status =
        company.status === 'RED' || company.status === 'LIQUIDATED' ? company.status : '';

      // Interest: prefer the backend's computed amount, else loans × current rate.
      let interestAmount: number | null = null;
      if (typeof company.interestDue === 'number') {
        interestAmount = company.interestDue;
      } else if (
        typeof company.loans === 'number' &&
        company.loans > 0 &&
        typeof state.interestRate === 'number'
      ) {
        interestAmount = company.loans * state.interestRate;
      }

      // Debt row (loanState era): what is due now, or — between operating
      // rounds (interestDue 0/absent) — the standing loans × the current rate,
      // which is what the next OR will charge.
      const loans = typeof company.loans === 'number' && company.loans > 0 ? company.loans : 0;
      const dueNow = typeof company.interestDue === 'number' ? company.interestDue : 0;
      const loanRate = state.loanState?.rate ?? 0;
      const loanDue = dueNow > 0 ? dueNow : loans > 0 && loanRate > 0 ? loans * loanRate : null;
      const loanDueIsNext = dueNow <= 0 && loanDue !== null;
      const distressed = dueNow > 0 && company.cash < dueNow;

      return {
        name,
        company,
        treasuryShares,
        colors,
        presidentColor,
        status,
        interestAmount,
        loanDue,
        loanDueIsNext,
        distressed,
        queuePosition: queuePosition.get(name) ?? null
      };
    });

  if (queuePosition.size === 0) return cards;

  // Operating order first, in queue order; everything else (unfloated,
  // RED) keeps the payload's alphabetical order after it. Closed
  // (LIQUIDATED) shells are filtered out above.
  const queued = cards.filter((card) => card.queuePosition !== null);
  const others = cards.filter((card) => card.queuePosition === null);
  queued.sort((a, b) => (a.queuePosition as number) - (b.queuePosition as number));
  return [...queued, ...others];
}

export interface CompanyFlag {
  key: string;
  label: string;
  /** For slim and dense cards; the line above the cards explains the signs. */
  short: string;
  title: string;
}

/** What is special about a 1849, 1860 or 1862 company. */
export function companyFlags(state: GameState | null, company: Company): CompanyFlag[] {
  const variant = state?.gameVariant ?? '';
  const out: CompanyFlag[] = [];
  const add = (key: string, label: string, short: string, title: string) =>
    out.push({ key, label, short, title });

  if (variant === '1849') {
    const holder = lastCertHolder(company);
    if (holder) {
      add('last', `Last 20%: ${holder}`, `20%: ${holder}`, `The last 20% certificate is with ${holder}`);
    }
    if (company.eToken) add('etoken', 'E-token', 'E', 'Bought an E-token');
  }
  if (variant === '1860') {
    if (company.status === 'BANKRUPT') {
      add('restart', 'Bankrupt', 'Bankrupt', 'Bankrupt: all shares are back in the offering; it can start again at a new par');
    }
    if (company.status === 'NATIONALISED') {
      add('receivership', 'Closed', 'Closed', 'Ceased to operate after nationalisation; its price stays');
      return out;
    }
    if (company.receivership) {
      add('receivership', 'Receivership', 'Receivership', 'No director: nobody holds two shares. It operates, but pays no dividends');
    }
    if (company.trains?.length) {
      const trains = company.trains.join(' ');
      add('trains', trains, trains, `Trains: ${trains}`);
    } else if (company.insolvent) {
      add('trainless', 'Insolvent: half value', '½ insolvent', 'No train: it leases one and keeps the revenue; its shares count at half price');
    } else if (company.par) {
      add('trainless', 'No trains: half value', '½', 'No trains: its shares sell and count at half price');
    }
  }
  if (variant === '1862') {
    if (!company.par) {
      if (!state?.lnerFormed) {
        add('restart', 'Can start again', 'Can start again', 'Closed or merged; it can be started again');
      }
      return out;
    }
    if (company.receivership) {
      add('receivership', 'Receivership', 'Receivership', 'No president: nobody holds 30%. It operates, but pays no dividends');
    }
    if (company.chartered) {
      add('charter', 'Chartered', 'C', 'Chartered: unsold shares cost par and pay the bank');
    } else {
      add('charter', 'Unchartered', 'U', 'Unchartered: unsold shares cost the market price and pay the company');
    }
    if (company.trainless) {
      add('trainless', 'No trains: half value', '½', 'No trains: its shares count at half price in the final score');
    }
    if (company.tokens) {
      const count = `${company.tokens} station token${company.tokens === 1 ? '' : 's'}`;
      add('tokens', count, `●${company.tokens}`, `Bought ${count}`);
    }
  }
  return out;
}

/**
 * Floated = the engine finished the IPO float. The authoritative `floated`
 * flag matters here: `par` already places the token on the market cell while
 * the company is still unfloated (shares are still sold at par), so
 * `marketPos >= 0` alone would hide the chip too early. `operated` and the
 * position are only fallbacks for payloads that omit the flag.
 */
function isFloated(company: Company): boolean {
  const floated = company.floated;
  if (typeof floated === 'boolean') return floated;
  if (company.operated === true) return true;
  const cell = company.marketCell;
  if (cell && Number.isInteger(cell.row) && Number.isInteger(cell.col) && cell.row >= 0 && cell.col >= 0) {
    return true;
  }
  return typeof company.marketPos === 'number' && company.marketPos >= 0;
}

/**
 * Incremental-cap games (18USA, 1846) only use par at IPO: shares are bought
 * from the company at par until it floats, and from then on the market price
 * is the only price. Full-cap variants keep par as a standing market property,
 * and old payloads without a rules profile keep the chip whenever par is set.
 */
export function isIncrementalCap(state: GameState | null): boolean {
  return (state?.rulesProfile?.floatMode ?? '').toLowerCase() === 'incremental';
}

export function showsPar(state: GameState | null, company: Company): boolean {
  if (typeof company.par !== 'number' || company.par <= 0) return false;
  const parEndsAtFloat =
    isIncrementalCap(state) || (state?.gameVariant === '1862' && !company.chartered);
  return !(parEndsAtFloat && isFloated(company));
}
