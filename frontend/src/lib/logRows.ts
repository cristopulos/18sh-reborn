// logRows.ts - pure row-building for the log panel.
//
// Everything here is a pure function of (log entries, view context): no
// stores, no DOM. The component owns rendering and the scroll rail; this
// module owns the interpretation of log entries (round separators, actor
// dots, labels). Kept separate so the transformation can be reasoned about
// and tested without mounting a component.

import { getCompanyColor } from './companyColors';
import { roundTypeLabel } from './roundLabel';
import type { LogEntry } from './types';

/** Everything the row builders need from the current game state. */
export interface LogRowContext {
	/** Active game variant — drives the company color palette. */
	variant: string;
	/** State round token, used when an entry carries none. */
	round: string;
	/** State OR number, used when an entry carries none. */
	orNumber?: number;
	/** Currency symbol; older entries were always written with $. */
	currency: string;
	/** Player name → palette color. */
	playerColors: Record<string, string>;
	/** Known company names — decides company-vs-system fallback for dots. */
	companyNames: Set<string>;
}

/** One thing that happened, with its consequences. */
export interface LogLine {
	text: string;
	effects: string;
}

/** A round divider, or everything one player or company did in a row. */
export interface LogRow {
	/** Sequence number of the oldest entry, so the row keeps its identity while it grows. */
	key: number;
	separator: boolean;
	label: string;
	actor: string;
	/** Oldest first, so a turn reads from top to bottom. */
	lines: LogLine[];
	/** Share price before and after the row's entries. */
	price: { from: string; to: string; up: boolean } | null;
	/** The company finished its turn. */
	done: boolean;
	/** The entries as they were recorded. */
	full: string;
	dotColor: string;
	kind: 'player' | 'company' | 'system';
	// The newest rows render unconditionally (their measured heights keep the
	// sticky-top anchor exact); older rows opt into content-visibility.
	tail: boolean;
}

export function isRoundBoundary(entry: LogEntry): boolean {
	const cmd = (entry.command ?? '').trim().toLowerCase();
	return /^next[ _]/.test(cmd) || (!entry.actor && !entry.summary);
}

function roundLabel(entry: LogEntry, ctx: LogRowContext): string {
	const roundType = (entry.round || ctx.round).toUpperCase();
	// MA is the 18USA merger/acquisition round — displayed as "M&A", matching the
	// dashboard badge (see lib/roundLabel.ts).
	if (roundType === 'MA') {
		return `${roundTypeLabel('MA')} ${entry.roundNumber}`;
	}
	if (roundType === 'OR') {
		const orNumber = entry.orNumber ?? ctx.orNumber ?? 1;
		return `OR ${entry.roundNumber}.${orNumber}`;
	}
	return `${roundTypeLabel(roundType)} ${entry.roundNumber}`;
}

function shortTime(raw: string | undefined): string {
	if (!raw) return '';
	// Backend timestamps may be full timestamps; show the last chunk ("15:04" from "2006-01-02 15:04").
	const parts = raw.trim().split(/[\sT]+/);
	return parts[parts.length - 1] ?? raw;
}

function dotFor(entry: LogEntry, ctx: LogRowContext): { color: string; kind: 'player' | 'company' | 'system' } {
	const actor = entry.actor;
	if (!actor) return { color: 'transparent', kind: 'system' };

	// Player colors come from the state palette.
	const playerColor = ctx.playerColors[actor];
	if (playerColor) return { color: playerColor, kind: 'player' };

	// Company variant colors come from the shared color map.
	const companyColor = getCompanyColor(ctx.variant, actor);
	if (companyColor) return { color: companyColor.background, kind: 'company' };

	return { color: '#888888', kind: ctx.companyNames.has(actor) ? 'company' : 'system' };
}

const DONE = 'company_done';

/** Consequences the dashboard already shows elsewhere, or that repeat the action. */
const NOISE = [
	/^loan pool: /,
	/ presidency (secure|no longer secure)/,
	/ capitalized \$/,
	/ opens at market position /,
	/ issued \d+ shares? to its treasury$/,
	/ absorbed into .* and liquidated$/,
	/ converts \d+→\d+ shares/,
];

/** Rewrites a recorded text in the short form used on the dashboard. */
function short(text: string, actor: string, currency: string): string {
	let out = actor && text.startsWith(`${actor} `) ? text.slice(actor.length + 1) : text;
	out = out
		.replace(/^generates \$0 revenue \(kept\)$/, 'no revenue')
		.replace(/^generates (\$\d+) revenue \((.*)\)$/, '$1 revenue, $2')
		.replace(/^((?:takes|repays) \d+ loans?) \([+-]\$\d+\)$/, '$1')
		.replace(/ from the \S+ treasury( @|$)/, ' from treasury$1')
		.replace(/ floats \(\d+% held\) — .*?treasury (\$\d+).*$/, ' floats with $1')
		.replace(/^Player \S+ created with /, 'joins with ')
		.replace(/^Company \S+ closed$/, 'closed')
		.replace(/^\+\$/, 'treasury +$$')
		.replace(/^Game over \(end_game\) — winner (.*) with /, 'Game over: $1 wins with ')
		.replace(/\$-(\d)/g, '-$$$1')
		.replace(/\$(\d{4,})/g, (_, n: string) => `$${Number(n).toLocaleString('en-US')}`);
	return currency && currency !== '$' ? out.replaceAll('$', currency) : out;
}

function sameTurn(a: LogEntry, b: LogEntry): boolean {
	return !!a.actor && a.actor === b.actor && a.round === b.round &&
		a.roundNumber === b.roundNumber && a.orNumber === b.orNumber;
}

function buildRow(entries: LogEntry[], ctx: LogRowContext): Omit<LogRow, 'tail'> {
	const [first] = entries;
	const actor = first.actor ?? '';
	const separator = isRoundBoundary(first);
	const dot = separator ? { color: 'transparent', kind: 'system' as const } : dotFor(first, ctx);

	const lines: LogLine[] = [];
	let from = '';
	let to = '';
	// Match on $ whatever the currency; short() puts the symbol back.
	const dollars = (text: string) => ctx.currency && ctx.currency !== '$' ? text.replaceAll(ctx.currency, '$') : text;
	for (const entry of separator ? [] : entries) {
		const recorded = (entry.effects ?? []).map(dollars);
		const effects: string[] = [];
		for (const effect of recorded) {
			const move = /^(.+) price (\$\d+) → (\$\d+)$/.exec(effect);
			if (move && move[1] === actor) {
				from ||= move[2];
				to = move[3];
			} else if (!NOISE.some((pattern) => pattern.test(effect))) {
				effects.push(short(effect, actor, ctx.currency));
			}
		}
		if (entry.command === DONE && entries.length > 1) continue;
		const converted = recorded.map((e) => / converts \d+→\d+ shares/.exec(e)?.[0]).find(Boolean);
		const text = converted?.trim() ?? short(dollars(entry.summary), actor, ctx.currency);
		const previous = lines.at(-1);
		// Short actions share a line.
		if (previous && !previous.effects && !effects.length) previous.text += `, ${text}`;
		else lines.push({ text, effects: effects.join(' · ') });
	}

	return {
		key: first.seq,
		separator,
		label: separator ? `— ${roundLabel(first, ctx)} —` : '',
		actor,
		lines,
		price: from && from !== to
			? { from: short(from, '', ctx.currency), to: short(to, '', ctx.currency), up: Number(to.slice(1)) > Number(from.slice(1)) }
			: null,
		done: entries.at(-1)?.command === DONE,
		full: entries
			.map((e) => [shortTime(e.time), e.summary, ...(e.effects ?? [])].filter(Boolean).join(' · '))
			.join('\n'),
		dotColor: dot.color,
		kind: dot.kind,
	};
}

/**
 * Build the display rows for the log panel: newest first (the backend sends
 * the log oldest-first, and reading downward walks back through the game).
 * Consecutive entries of one player or company in a round become one row; a
 * company's `done` closes its row. The newest `tailCount` rows are flagged so
 * the component can render them unconditionally.
 */
export function buildLogRows(log: LogEntry[], ctx: LogRowContext, tailCount: number): LogRow[] {
	const groups: LogEntry[][] = [];
	for (const entry of log) {
		const last = groups.at(-1)?.at(-1);
		if (last && !isRoundBoundary(last) && !isRoundBoundary(entry) && last.command !== DONE && sameTurn(last, entry)) {
			groups.at(-1)!.push(entry);
		} else {
			groups.push([entry]);
		}
	}
	return groups.reverse().map((entries, i) => ({ ...buildRow(entries, ctx), tail: i < tailCount }));
}
