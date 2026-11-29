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
	/** Player name → palette color. */
	playerColors: Record<string, string>;
	/** Known company names — decides company-vs-system fallback for dots. */
	companyNames: Set<string>;
}

export interface LogRow {
	entry: LogEntry;
	separator: boolean;
	label: string;
	time: string;
	effects: string;
	dotColor: string;
	kind: 'player' | 'company' | 'system';
	// The newest rows render unconditionally (their measured heights keep the
	// sticky-top anchor exact); older rows opt into content-visibility.
	tail: boolean;
}

export function isRoundBoundary(entry: LogEntry): boolean {
	const cmd = (entry.command ?? '').trim().toLowerCase();
	// Undo entries carry no actor but are messages ("Undone: …"), not round separators.
	if (cmd === 'undo') return false;
	if (!entry.actor) return true;
	return cmd === 'next sr' || cmd === 'next or' || cmd === 'next ma' || cmd === 'next ar';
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

export function buildLogRow(entry: LogEntry, ctx: LogRowContext): Omit<LogRow, 'tail'> {
	const separator = isRoundBoundary(entry);
	const dot = separator ? { color: 'transparent', kind: 'system' as const } : dotFor(entry, ctx);
	return {
		entry,
		separator,
		label: separator ? `— ${roundLabel(entry, ctx)} —` : '',
		time: shortTime(entry.time),
		effects: (entry.effects ?? []).join(' · '),
		dotColor: dot.color,
		kind: dot.kind,
	};
}

/**
 * Build the display rows for the log panel: newest-first (the backend sends
 * the log oldest-first, and reading downward walks back through the game).
 * Every entry is rendered — the full game history must stay inspectable.
 * The newest `tailCount` rows are flagged so the component can render them
 * unconditionally (their measured heights keep the sticky-top anchor exact).
 */
export function buildLogRows(log: LogEntry[], ctx: LogRowContext, tailCount: number): LogRow[] {
	const tailFrom = log.length - tailCount;
	const out: LogRow[] = [];
	for (let i = log.length - 1; i >= 0; i--) {
		out.push({ ...buildLogRow(log[i], ctx), tail: i >= tailFrom });
	}
	return out;
}
