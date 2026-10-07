// Package skills is the skill registry and runtime. A skill is a folder
// (skills/<key>/skill.yaml, SKILL.md, templates/, examples/, selftest/); the
// code never names one. The package loads and validates every folder, syncs
// the catalog to qa_skills, answers which skills a project may use, renders
// authoring material, executes a skill in a sandbox session, runs its
// self-test, installs imported and learned skills, and refuses any skill the
// run must not use (the Q8 guarantee).
//
// The pieces:
//
//   - [Registry] parses and validates skill folders ([Registry.Load]), syncs
//     them to the catalog ([Registry.Sync]), computes the per-project enabled
//     set ([Registry.ForProject], cached for 30 s and invalidated by the
//     skill.changed event), clones the base pack ([Registry.CloneBasePack]),
//     installs imported and experimental skills and deprecates skills.
//   - [Runtime] renders [AuthoringMaterial] ([Runtime.Author]), runs a skill
//     ([Runtime.Run] and [Runtime.Execute]) and its self-test
//     ([Runtime.SelfTest]).
//   - [Store] is persistence. [MemStore] serves tests and single-process use;
//     [DBStore] is qa_skills and qa_project_skills behind row level security.
//   - [Port] adapts a Runtime and Registry to ports.Skills.
//
// A skill whose folder digest differs from its catalog row is never executed.
package skills
