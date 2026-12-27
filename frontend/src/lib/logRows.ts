// logRows.ts - pure row-building for the log panel.
//
// Everything here is a pure function of (log entries, view context): no
// stores, no DOM. The component owns rendering and the scroll rail; this
// module owns the interpretation of log entries (round separators, actor
// dots, labels). Kept separate so the transformation can be reasoned about
// and tested without mounting a component.

import { companyDotStyle, getCompanyColor, resolveCompanyColors } from './companyColors';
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
	/** Inline style of the colored dot. */
	dotStyle: string;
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

function dotFor(entry: LogEntry, ctx: LogRowContext): { style: string; kind: 'player' | 'company' | 'system' } {
	const actor = entry.actor;
	if (!actor) return { style: '', kind: 'system' };

	// Player colors come from the state palette.
	const playerColor = ctx.playerColors[actor];
	if (playerColor) return { style: `background-color: ${playerColor};`, kind: 'player' };

	// Company variant colors come from the shared color map.
	if (getCompanyColor(ctx.variant, actor)) {
		return { style: companyDotStyle(resolveCompanyColors(ctx.variant, actor)), kind: 'company' };
	}

	return { style: 'background-color: #888888;', kind: ctx.companyNames.has(actor) ? 'company' : 'system' };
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
	/^on the map: /, // 1860: a reminder for whoever types the commands
];

/** Games whose commands have their own wording below. */
const REWORDED = new Set(['1849', '1862']);

/** 1849 and 1862: consequences that repeat the action or are the exchange's inner steps. */
const NOISE_1849_1862 = [
	/ for the Hudson manoeuvre$/,
	/ returns a \d+% share of /,
	/ swaps a \S+ share for a /,
	/ retains the presidency of /,
	/^New share price: /,
	/^Certificate limit is now /,
	/^The game ends after OR 3/,
	/ is reorganized and receives /,
	/ keeps a \d+% option certificate of .* \(sell \d+ /,
];

/** 1849 and 1862: shorter wording, without the hints meant for whoever types the commands. */
const REWORDS: [RegExp, string][] = [
	[/^((?:issues a|repays its) \$\d+ bond) \([+-]\$\d+\)$/, '$1'],
	[/^does not run — withholds \$0.*$/, 'does not run'],
	[/^(issues|redeems) (\d+) \S+ (to|from) the bank pool.*$/, '$1 $2 shares $3 the bank pool'],
	[/^par set to (\$\d+)$/, 'starts at par $1'],
	[/^par set to (\$\d+) \((.*)\)$/, 'starts at par $1, $2'],
	[/^(.* )?floats \(20% held\) — .*treasury (\$\d+)$/, '$1floats with $2'],
	[/ floats at 50% — the bank pays (\$\d+)$/, ' floats, the bank pays $1'],
	[/ floats at 50% — choose .*$/, ' floats'],
	[/ wins the obligation with a \$0 bid and buys the 3-share director certificate/, ' buys the 30% certificate'],
	[/ wins the obligation with a (\$\d+) bid and buys the 3-share director certificate/, ' bids $1 and buys the 30% certificate'],
	[/ the 3-share director certificate for (\$\d+) into the company treasury$/, ' the 30% certificate for $1'],
	[/ the 3-share director certificate for (\$\d+) \(paid to the bank\)$/, ' the 30% certificate for $1'],
	[/^(\S+) has no holder with 30% — receivership.*$/, '$1 is in receivership: nobody holds 30%'],
	[/^Hudson manoeuvre: revenue (\$\d+) \+ (\$\d+) from the treasury = (\$\d+).*$/, 'Hudson: $1 revenue + $2 from treasury = $3'],
	[/^is trainless — .*$/, 'has no trains, shares count half'],
	[/^has no train yet: .*$/, 'has no trains, shares count half'],
	[/^is marked as having no train — .*$/, 'has no trains'],
	[/^has a train now — .*$/, 'has a train, shares count in full'],
	[/^is running trains again — .*$/, 'has trains, shares count in full'],
	[/^refinances: reorganized and receives /, 'refinances and receives '],
	[/^Moved (\d+) shares from (\S+) IPO to the market.*$/, '$1 $2 to the bank pool'],
	[/^All 10 (\S+) shares are in the market; \S+ restarts$/, '$1 can start again'],
	[/^LNER formed — certificate limit is now (\d+) per player.*$/, 'LNER formed: certificate limit $1, the game ends after OR 3 of this set'],
	[/^bankrupt at (\$\d+) per share — .*$/, 'bankrupt, holders get $1 per share'],
	[/^bankrupt: (\S+)'s cash goes to the company and \S+ closes$/, "bankrupt: takes $1's cash and closes"],
	[/ is out of the game — use .*$/, ' is out of the game'],
	[/^rescues: \+(\$\d+) from the bank, (\$\d+) off the final score$/, 'rescued with $1 from the bank, $2 off the final score'],
	[/'s last certificate goes to (.*) for the president's certificate$/, "'s last 20% certificate goes to $1"],
	[/^last certificate: (\S+) → (\S+)$/, 'last 20% certificate: $1 → $2'],
	[/ \(use end_game\)$/, ''],
	[/ \(`[^`]*`\)/g, ''],
	[/^\d+H: /, ''],
];

function reword(text: string): string {
	return REWORDS.reduce((out, [pattern, to]) => out.replace(pattern, to), text).trim();
}

/** Rewrites a recorded text in the short form used on the dashboard. */
function short(text: string, actor: string, currency: string, variant = ''): string {
	let out = actor && text.startsWith(`${actor} `) ? text.slice(actor.length + 1) : text;
	if (REWORDED.has(variant)) out = reword(out);
	out = out
		.replace(/^generates \$0 revenue \(kept\)$/, 'no revenue')
		.replace(/^generates (\$\d+) revenue \((.*)\)$/, '$1 revenue, $2')
		.replace(/^((?:takes|repays) \d+ loans?) \([+-]\$\d+\)$/, '$1')
		.replace(/ from the \S+ treasury( @|$)/, ' from treasury$1')
		.replace(/ floats \(\d+% held\) — .*?treasury (\$\d+).*$/, ' floats with $1')
		.replace(/^Player \S+ created with /, 'joins with ')
		.replace(/^Company \S+ closed$/, 'closed')
		.replace(/ \(without a route: undo .*\)$/, '') // 1860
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
	// An option arrives with its own name as the actor.
	const actor = REWORDED.has(ctx.variant) && /^Option \S+ (on|off)$/.test(first.summary) ? '' : (first.actor ?? '');
	const separator = isRoundBoundary(first);
	const dot = separator ? { style: '', kind: 'system' as const } : dotFor({ ...first, actor }, ctx);

	const lines: LogLine[] = [];
	let from = '';
	let to = '';
	// Match on $ whatever the currency; short() puts the symbol back.
	const reworded = REWORDED.has(ctx.variant);
	const noise = reworded ? [...NOISE, ...NOISE_1849_1862] : NOISE;
	const dollars = (text: string) => ctx.currency && ctx.currency !== '$' ? text.replaceAll(ctx.currency, '$') : text;
	for (const entry of separator ? [] : entries) {
		const recorded = (entry.effects ?? []).map(dollars);
		const effects: string[] = [];
		for (const effect of recorded) {
			const move = (reworded
				? /^(\S+)(?: does not run — withholds \$0,)? price (\$\d+) → (\$\d+)(?: \(treasury sale\))?$/
				: /^(.+) price (\$\d+) → (\$\d+)$/).exec(effect);
			if (move && move[1] === actor) {
				from ||= move[2];
				to = move[3];
				if (/ does not run /.test(effect)) effects.push('does not run');
			} else if (!noise.some((pattern) => pattern.test(effect))) {
				effects.push(short(effect, actor, ctx.currency, ctx.variant));
			}
		}
		if (entry.command === DONE && entries.length > 1) {
			// Ending the turn can cost bond interest or a withheld dividend.
			const line = lines.at(-1);
			if (reworded && line && effects.length) {
				line.effects = [line.effects, ...effects].filter(Boolean).join(' · ');
			}
			continue;
		}
		const converted = recorded.map((e) => / converts \d+→\d+ shares/.exec(e)?.[0]).find(Boolean);
		const text = converted?.trim() ?? short(dollars(entry.summary), actor, ctx.currency, ctx.variant);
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
		dotStyle: dot.style,
		kind: dot.kind,
	};
}

/** The label of the round the log starts in; no entry was recorded for it. */
function startOfLog(first: LogEntry, ctx: LogRowContext): Omit<LogRow, 'tail'> {
	return { ...buildRow([{ ...first, command: 'next', actor: '', summary: '', effects: [] }], ctx), key: first.seq - 0.5 };
}

/**
 * Build the display rows for the log panel: newest first (the backend sends
 * the log oldest-first, and reading downward walks back through the game).
 * Consecutive entries of one player or company in a round become one row; a
 * company's `done` closes its row. Each round's label stands above the events
 * of that round. The newest `tailCount` rows are flagged so the component can
 * render them unconditionally.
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
	const rounds: Omit<LogRow, 'tail'>[][] = [];
	for (const entries of groups) {
		const row = buildRow(entries, ctx);
		if (row.separator) rounds.push([row]);
		else {
			// The log starts with the first round, or is cut off in the middle of one.
			if (!rounds.length) rounds.push([startOfLog(entries[0], ctx)]);
			rounds.at(-1)!.splice(1, 0, row);
		}
	}
	return rounds.reverse().flat().map((row, i) => ({ ...row, tail: i < tailCount }));
}
