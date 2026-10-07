// Package learn is the learning engine. A QA system that only runs what it was
// given never improves, so the engine watches finished runs for five signals,
// drafts the improvement with evidence, and hands the draft to a person:
//
//   - gap: a case no skill fits, so enable a skill or pin one for the kind;
//   - repeated_verifier: three runs wrote near-identical custom verifiers, so
//     draft a skill folder from them;
//   - pattern: the same template change shows up in five runs, so patch the
//     skill's template;
//   - failure_pattern: the same classified failure keeps recurring, so record
//     it in MEMORY;
//   - human: a person describes a strategy or a skill and the planner drafts it.
//
// Every proposal is a qa_strategy_proposals row and a com.forgeqa.strategy.proposed
// event. [Engine.Decide] applies a person's decision. [Engine.PromoteSkills]
// promotes or demotes experimental skills on their results.
//
// The engine reaches the world through ports (Models, Memory, Skills, Config,
// ObjectStore, Scm, Notifier) and four small interfaces it owns: [Store],
// [Source], [SkillRegistry] and [StrategyWriter]. Nothing here edits
// pkg/lib/strategies; *Engine satisfies strategies.Learner.
package learn
