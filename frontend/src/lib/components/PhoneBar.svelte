<script lang="ts">
  import { connectionStatus, gameState } from '../stores';
  import { companyDotStyle, resolveCompanyColors } from '../companyColors';
  import { currentRoundLabel } from '../roundLabel';
  import { stageLabel } from '../rulesProfile';

  /**
   * Phones only: sticky bar with the round, who is acting and jump links.
   * Desktop keeps the pinned header and hides this (see the media query in the
   * styles). The 44px rows are the tap targets.
   */

  interface Props {
    /** This phone's player, or ''. */
    me: string;
    /** The state says this player acts now. */
    myTurn: boolean;
    /** The question was put away: offer it again. */
    canAsk: boolean;
    onAsk: () => void;
  }

  let { me, myTurn, canAsk, onAsk }: Props = $props();

  let gameOver = $derived($gameState?.gameOver === true);
  let round = $derived(currentRoundLabel($gameState));
  let stage = $derived(stageLabel($gameState));
  let hasMarket = $derived(($gameState?.marketLayout?.rows?.length ?? 0) > 0);
  let nextSRPlayer = $derived($gameState?.nextSRPlayer ?? '');

  let actingCompany = $derived($gameState?.activeCompany ?? '');
  let actingDot = $derived(
    companyDotStyle(
      resolveCompanyColors($gameState?.gameVariant ?? '', actingCompany, $gameState?.companies?.[actingCompany])
    )
  );
  let actingPresident = $derived(
    actingCompany ? ($gameState?.companies?.[actingCompany]?.president ?? '') : ''
  );
</script>

<nav class="phone-bar" aria-label="Round and section navigation">
  <div class="phone-bar-row" class:is-mine={myTurn}>
    <span class="phone-round" class:is-final={gameOver}>{gameOver ? 'Final' : round}</span>
    {#if stage && !gameOver}<span class="stage-badge">{stage}</span>{/if}
    {#if !gameOver}
      {#if myTurn}
        <span class="phone-actor">
          <span class="my-turn">Your turn</span>
          {#if $gameState?.round === 'OR'}
            <span class="actor-dot" style={actingDot}></span>
            <span class="actor-name">{actingCompany}</span>
          {/if}
        </span>
      {:else if actingCompany}
        <span class="phone-actor">
          <span class="actor-dot" style={actingDot}></span>
          <span class="actor-name">{actingCompany}</span>
          {#if actingPresident}<span class="actor-pres">{actingPresident}</span>{/if}
        </span>
      {:else if nextSRPlayer}
        <span class="phone-actor">
          <span class="actor-label">{$gameState?.round === 'SR' ? 'Turn:' : 'Next SR'}</span>
          <span class="actor-name">{nextSRPlayer}</span>
        </span>
      {/if}
    {/if}
    {#if me}
      <a class="phone-me" href="#zone-you">You</a>
    {:else if canAsk}
      <button class="phone-me" id="ask-me" onclick={onAsk}>Who are you?</button>
    {/if}
  </div>
  {#if $connectionStatus !== 'connected'}
    <p class="phone-offline" role="status">
      Offline, reconnecting… These figures may be old.
    </p>
  {/if}
  <div class="phone-jumps">
    <a href="#zone-players">Players</a>
    <a href="#zone-companies">Companies</a>
    {#if hasMarket}<a href="#zone-market">Market</a>{/if}
    <a href="#zone-history">History</a>
  </div>
</nav>

<style>
  /* --- phone sticky bar (hidden on desktop, the header carries everything) */
  .phone-bar {
    display: none;
  }

  @media (max-width: 900px) {
    /* Round + actor above, jump links below; both rows are 44px-high tap
       targets. */
    .phone-bar {
      display: flex;
      flex-direction: column;
      position: sticky;
      top: 0;
      z-index: 30;
      background: var(--page);
      box-shadow: 0 2px 0 var(--line);
      flex-shrink: 0;
    }

    .phone-bar-row {
      display: flex;
      align-items: center;
      gap: 9px;
      min-height: 44px;
      padding: 4px 12px;
      min-width: 0;
      font-size: 19px;
      font-weight: 600;
    }

    .phone-round,
    .stage-badge {
      flex-shrink: 0;
      padding: 0 8px;
      border-radius: 3px;
      font-size: 18px;
      font-weight: 700;
      white-space: nowrap;
    }

    .phone-round {
      background: var(--ink);
      color: var(--page);
    }

    .phone-round.is-final {
      background: var(--lamp);
      color: var(--lamp-ink);
    }

    /* 1849 phase, or the LNER in 1862. */
    .stage-badge {
      box-shadow: inset 0 0 0 1.5px currentColor;
    }

    .phone-actor {
      display: flex;
      align-items: center;
      gap: 7px;
      min-width: 0;
    }

    .actor-label {
      flex-shrink: 0;
    }

    .actor-dot {
      width: 12px;
      height: 12px;
      border-radius: 2px;
      flex-shrink: 0;
      box-shadow: 0 0 0 1px var(--edge);
    }

    .actor-name {
      font-weight: 700;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      min-width: 0;
    }

    /* A long president name gives way, never the ticker. */
    .actor-dot + .actor-name {
      flex-shrink: 0;
    }

    .actor-pres {
      font-size: 16px;
      color: var(--muted);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      min-width: 0;
    }

    /* The lamp, like the row of the active company. */
    .phone-bar-row.is-mine {
      background: var(--lamp);
      color: var(--lamp-ink);
    }

    .is-mine .phone-round {
      background: var(--lamp-ink);
      color: #fff;
    }

    .is-mine .actor-dot {
      box-shadow: 0 0 0 1.5px var(--lamp-ink);
    }

    .my-turn {
      flex-shrink: 0;
      font-weight: 700;
    }

    .phone-me {
      display: flex;
      align-items: center;
      flex-shrink: 0;
      min-height: 44px;
      margin: -4px -12px -4px auto;
      padding: 0 14px;
      border: 0;
      background: none;
      color: inherit;
      font: inherit;
      font-size: 17px;
      text-decoration: underline;
      text-underline-offset: 3px;
      cursor: pointer;
    }

    .phone-offline {
      margin: 0;
      padding: 6px 12px;
      background: var(--bad);
      color: #fff;
      font-size: 16px;
      font-weight: 700;
    }

    .phone-jumps {
      display: flex;
      border-top: 1px solid var(--line);
    }

    .phone-jumps a {
      flex: 1;
      display: flex;
      align-items: center;
      justify-content: center;
      min-height: 44px;
      color: inherit;
      text-decoration: none;
      font-size: 17px;
      font-weight: 600;
    }

    .phone-jumps a + a {
      border-left: 1px solid var(--line);
    }

    .phone-jumps a:active {
      background: var(--stripe);
    }

    .phone-bar :focus-visible {
      outline-offset: -3px;
    }

    .is-mine :focus-visible {
      outline-color: var(--lamp-ink);
    }
  }
</style>
