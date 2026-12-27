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
    align-items: center;
    flex-wrap: wrap;
    gap: 0.25rem 0.4rem;
    padding-top: 0.4rem;
    border-top: 1px solid #edf0f2;
    flex-shrink: 0;
  }

  .rules-kicker {
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 1.4px;
    text-transform: uppercase;
    color: #65747c;
  }

  .rules-features {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem;
  }

  .feature-pill {
    font-size: max(0.64rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #1d5c8a;
    background: rgba(52, 152, 219, 0.12);
    border: 1px solid rgba(52, 152, 219, 0.28);
    padding: 0.02rem 0.35rem;
    border-radius: 999px;
    white-space: nowrap;
  }

  .feature-pill[data-feature='ma'] {
    color: #8a5a12;
    background: rgba(243, 156, 18, 0.14);
    border-color: rgba(243, 156, 18, 0.32);
  }

  .rules-plain {
    font-size: max(0.64rem, var(--type-floor, 0px));
    font-weight: 600;
    color: #65747c;
  }

  .rule-facts {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem;
    width: 100%;
  }

  .rule-fact {
    font-size: max(0.6rem, var(--type-floor, 0px));
    font-weight: 600;
    color: #5f6b70;
    background: #f6f8f9;
    border: 1px solid #e6ebee;
    padding: 0.02rem 0.32rem;
    border-radius: 4px;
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
    .rules-foot {
      display: flex;
    }

    .has-options .rule-facts {
      display: flex;
    }
  }
</style>
