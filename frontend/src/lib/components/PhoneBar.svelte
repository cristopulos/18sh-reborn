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
    /* Sticky bar: round + actor above, jump links below; both rows are
       44px-high tap targets. */
    .phone-bar {
      display: flex;
      flex-direction: column;
      position: sticky;
      top: 0;
      z-index: 30;
      background: #2c3e50;
      color: #ecf0f1;
      box-shadow: 0 2px 8px rgba(0, 0, 0, 0.28);
      flex-shrink: 0;
    }

    .phone-bar-row {
      display: flex;
      align-items: center;
      gap: 0.55rem;
      min-height: 44px;
      padding: 0.25rem 0.7rem;
      min-width: 0;
    }

    .phone-round {
      flex-shrink: 0;
      background: #3498db;
      color: #fff;
      padding: 0.2rem 0.6rem;
      border-radius: 4px;
      font-weight: 800;
      font-size: 0.95rem;
      letter-spacing: 0.3px;
      white-space: nowrap;
    }

    .phone-round.is-final {
      background: #e6c96a;
      color: #4a3a10;
    }

    /* 1849 phase, or the LNER in 1862. */
    .stage-badge {
      flex-shrink: 0;
      background: #ecf0f1;
      color: #2c3e50;
      padding: 0.2rem 0.4rem;
      border-radius: 4px;
      font-weight: 800;
      font-size: 0.85rem;
      white-space: nowrap;
    }

    .phone-actor {
      display: flex;
      align-items: center;
      gap: 0.4rem;
      min-width: 0;
      font-size: 0.95rem;
    }

    .actor-label {
      flex-shrink: 0;
      font-size: 0.95rem;
      font-weight: 600;
      color: #dce4ea;
    }

    .actor-dot {
      width: 10px;
      height: 10px;
      border-radius: 50%;
      flex-shrink: 0;
      box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.35);
    }

    .actor-name {
      font-family: 'SF Mono', Monaco, monospace;
      font-weight: 800;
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
      font-size: 0.78rem;
      font-weight: 600;
      color: #b9c7d1;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      min-width: 0;
    }

    /* Gold like the "Next" chip and the active company's ring. */
    .phone-bar-row.is-mine {
      background: #ffd54a;
      color: #241c00;
    }

    .phone-bar-row.is-mine .phone-round {
      background: #2c3e50;
    }

    .my-turn {
      flex-shrink: 0;
      font-weight: 800;
    }

    .phone-me {
      display: flex;
      align-items: center;
      flex-shrink: 0;
      min-height: 44px;
      margin: -0.25rem -0.7rem -0.25rem auto;
      padding: 0 0.9rem;
      border: 0;
      background: none;
      color: inherit;
      font: inherit;
      font-size: 0.9rem;
      font-weight: 700;
      text-decoration: underline;
      text-underline-offset: 3px;
      cursor: pointer;
    }

    .phone-offline {
      margin: 0;
      padding: 0.4rem 0.7rem;
      background: #c0392b;
      color: #fff;
      font-size: 0.9rem;
      font-weight: 700;
    }

    .phone-jumps {
      display: flex;
      border-top: 1px solid rgba(255, 255, 255, 0.14);
    }

    .phone-jumps a {
      flex: 1;
      display: flex;
      align-items: center;
      justify-content: center;
      min-height: 44px;
      color: #ecf0f1;
      text-decoration: none;
      font-size: 0.72rem;
      font-weight: 700;
      letter-spacing: 0.6px;
      text-transform: uppercase;
    }

    .phone-jumps a + a {
      border-left: 1px solid rgba(255, 255, 255, 0.14);
    }

    .phone-jumps a:active {
      background: rgba(255, 255, 255, 0.16);
    }
  }

  /* The bar adds no motion of its own; keep it that way when the user asks
     for reduced motion. */
  @media (prefers-reduced-motion: reduce) {
    .phone-bar,
    .phone-jumps a {
      transition: none;
      animation: none;
    }
  }
</style>
