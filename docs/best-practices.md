# Best practices

What we have learned running coding agents with Tandemesh. This page grows as we learn more; if
your experience differs, [open an issue](https://github.com/OpenSlash/tandemesh/issues) and tell
us.

## Start with one agent

Most tasks go best with one agent: a bug with a clear report, a small feature, an investigation,
documentation. One agent carries what it learned while reading the code all the way to the fix.
Every handover between agents loses some of it, and costs time and tokens.

Give that agent what it needs rather than a persona. "You are a senior engineer" adds little to a
capable model. Steps, conventions and a way to check the work do, so write those down where
agents read them.

## Put each kind of guidance in its place

| What | Where | Example |
|---|---|---|
| Rules every agent follows | **Agents → Instructions** | Reply in English; open draft pull requests only; `!` never touch production data |
| How one kind of job is done | A **skill** | How we write release notes; how to add a migration |
| How a repository builds and tests | `AGENTS.md` in the repository | `make test` before committing |
| What a group checks and when a person decides | The group's **charter** | Every change to billing needs a test; ask a person before changing the schema |

Skills cost nothing until they are used: an agent sees only their names and descriptions, and
opens the ones that fit the task. Prefer many small, specific skills to one long instruction.

## Use a group for checks, not for professions

A group is slower and costs more than one agent. It earns that in three places:

- **An independent review.** An agent that reviews its own work tends to agree with itself. A
  reviewer that did not write the change reads only the result against the task. This is worth
  it where a mistake is expensive: payments, permissions, data migrations, security.
- **A person approves the plan.** For a feature, the lead's plan waits for you before anyone
  changes code. Correcting a plan is cheaper than correcting a pull request.
- **Work in parallel.** A large task that splits cleanly, across repositories or machines.

Avoid splitting a group by profession: a frontend agent, a backend agent, a designer. The model
behind them is often the same, and the handovers between them cost more than the split gives.

## One agent with a reviewer

For an independent review without a plan or handovers, make a group of two: the agent that does
the work as implementer and another as reviewer. On the group's page, give it a **Flow** of two
steps: a work step done by the implementer, then a review step done by the reviewer. The reviewer
reads the change in a fresh session and either approves it or sends it back with what must
change, up to the rounds you set; then Tandemesh opens the draft pull request. Pick the reviewer
on another runtime from the implementer.

## When to skip the review

A review doubles the cost of a task, so keep it for work where a mistake is expensive or hard to
see. Skip it when:

- the task changes no code: an investigation, a question, a report;
- the change is small and well covered by tests and CI, such as a typo or a dependency bump;
- the work is a throwaway prototype;
- you are in a conversation with the agent and read every change yourself.

You still review every pull request before you merge it. The agent's review only makes sure that
what reaches you is worth your time.

## Keep groups small

- Start with a lead, one implementer and one reviewer. Add members only for work that can run at
  the same time.
- Give the reviewer a different runtime from the implementer, for example Codex reviewing Claude
  Code, so the two do not share blind spots.
- Write the charter as checks and decisions, not job titles.
- Keep review rounds low. A review that still asks for changes after three rounds usually needs a
  person, not a fourth round.

## Keep a person where it matters

- Leave tool approvals on for anything that writes outside the worktree or reaches the network.
- Tandemesh opens draft pull requests and never merges. Before you merge, **Ask the agent to
  check** has an agent that did not write the change read it against its description and run the
  tests.
- **Needs you** lists everything waiting on a decision. Clearing it once or twice a day keeps
  agents moving without watching them.

## Start fresh for unrelated work

A long conversation carries everything said in it. After reading fifty files of logs, an agent
writes user documentation that reads like logs. Start a new conversation or task for unrelated
work; the skills and instructions come along, the clutter does not. Runs each get their own
worktree, so several can run at once without touching each other's files.
