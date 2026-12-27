<script lang="ts">
  import { gameState } from '../stores';
  import { buildFeatureBadges, buildOptionBadges, buildRuleFacts } from '../rulesProfile';

  /** Bottom of the players zone: the options and rules of this game. */

  // Absent profile (tracker-mode / old payloads) renders nothing at all.
  let rulesProfile = $derived($gameState?.rulesProfile ?? null);

  // 1849 options and removed 1846 corporations sit with the optional rules.
  let options = $derived(buildOptionBadges($gameState));
  let rulesFeatures = $derived([...options, ...buildFeatureBadges(rulesProfile?.features)]);
  let ruleFacts = $derived(buildRuleFacts(rulesProfile));

  // A tracker-mode profile (marketType 'none', no features, no cert/presidency
  // rules) has nothing to say — keep those games exactly as they look today.
  let showRulesBand = $derived.by(() => {
    if (!rulesProfile) return false;
    if (rulesFeatures.length > 0) return true;
    // More than the bare market fact means the variant has a real ruleset.
    return ruleFacts.length > 1;
  });
</script>

{#if showRulesBand}
  <section class="rules-foot" class:has-options={options.length > 0} aria-label="Rules in this game">
    <span class="rules-kicker">Rules</span>
    <div class="rules-features">
      {#if rulesFeatures.length > 0}
        {#each rulesFeatures as feature (feature.key)}
          <span class="feature-pill" data-feature={feature.key} title={feature.title}>{feature.label}</span>
        {/each}
      {:else}
        <span class="rules-plain">Standard rules</span>
      {/if}
    </div>
    {#if ruleFacts.length > 0}
      <div class="rule-facts">
        {#each ruleFacts as fact (fact.key)}
          <span class="rule-fact" data-fact={fact.key} title={fact.title}>{fact.label}</span>
        {/each}
      </div>
    {/if}
  </section>
{/if}

<style>
  .rules-foot {
    margin-top: auto;
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 0 8px;
    padding-top: 5px;
    border-top: 1px solid var(--line);
    font-size: var(--t-label);
    color: var(--muted);
    flex-shrink: 0;
  }

  /* The turn order above already sits at the bottom of the column. */
  :global(.turn-foot) + .rules-foot {
    margin-top: 0;
  }

  .rules-kicker {
    font-size: var(--t-body);
    font-weight: 700;
    color: var(--ink);
  }

  .rules-features,
  .rule-facts {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 0 10px;
  }

  .rule-facts {
    width: 100%;
  }

  .feature-pill,
  .rule-fact {
    white-space: nowrap;
  }

  /* Short viewports: the rules footer is the first thing to go, so the
     scoreboard and portfolio keep their full row height. */
  @media (max-height: 840px) {
    .rules-foot:not(.has-options) {
      display: none;
    }

    .has-options .rule-facts {
      display: none;
    }
  }

  @media (max-width: 900px) {
    .rules-foot:not(.has-options) {
      display: flex;
    }

    .has-options .rule-facts {
      display: flex;
    }
  }
</style>
