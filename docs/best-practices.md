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

One agent has no flow to set up: it takes the task in one session and follows what it reads.
That is also its limit. A prompt that says "have it reviewed" or "ask me before building a
feature" is followed only as well as the agent follows it. When an order must hold every time,
such as an independent review, a person deciding before work starts, a cap on rounds, or changes
that stay on your machine, use a [group](getting-started.md): Tandemesh runs its flow step by
step, whatever the agents would rather do. A group can be as small as one agent and a reviewer.

## Put each kind of guidance in its place

Before a task, an agent reads the workspace's instructions, its own instructions, a group's
charter when it works in one, and the task; it sees the workspace's skills by name and the
repository's `AGENTS.md`. Write each thing once, in the narrowest place that covers every task it
applies to.

| What | Where | Example |
|---|---|---|
| Rules every agent in the workspace follows | **Agents → Instructions** | Reply in English; `!` never touch production data |
| What one agent is for and its limits | The agent's **System instructions** | Change only files under `services/api` |
| How one kind of job is done | A **skill** | How we triage a bug report; how to add a migration |
| How a repository builds and tests | `AGENTS.md` in the repository | `make test` before committing |
| A group's order of work, its checks, and when a person decides | The group's **charter** | Bugs are fixed right away; a feature waits for a person |
| What one automation does each time it runs | The automation's **prompt** | Sum up yesterday's merged pull requests |
| What one task needs beyond its description | The task, or the note you add when you start it | Reproduce it with the staging data |

Where they disagree, a workspace rule marked `!` always wins. After it come the task, the
charter, the agent's own instructions, and last the rest of the workspace instructions.

### Workspace instructions

Keep them to a few lines that hold for every task: language, commit and pull request rules,
safety limits. Start a line with `!` only when it must never bend; every other line is a default
that a charter, an agent or a task may change. Leave out how to do a job, which belongs in a
skill, and who does what, which belongs in a charter.

### An agent's instructions

Say what the agent is for and where it stops: what it may change, what it must not touch, how it
reports. Leave a fixed procedure out. An agent whose instructions spell out one way of working
cannot do anything else, in another group or another workspace. Put the procedure in a skill any
agent can use, or in a group's charter.

### Skills

A skill is a procedure: the steps, the commands and how to tell it worked. Give each skill one
job and a description that says when it applies, because the agent decides from the description
whether to open it. Skills cost nothing until they are used, so prefer many small ones to one
long instruction. For example, a triage skill: find where the report points, reproduce it, compare
what happens with what the design says should happen, and conclude whether it is a bug or a
request for something new.

### A group's charter

Write how the group takes a task: which kinds of task go which way, who checks what, where a
person decides, and what happens to the changes at the end. Every member reads the charter, and
**Draft from charter** turns it into the group's flow, which Tandemesh then enforces. Write checks
and decisions, not job titles. For example:

> Every task starts with the lead triaging it with the triage skill.
> A bug is fixed right away, with a test that fails before the fix; the reviewer checks it.
> A request for something new gets a proposal first, and a person decides before anyone changes code.
> A question is answered without changing files.
> Changes stay on the machine: a person checks them, deploys and pushes. When a fix can only be
> confirmed after a deploy, the summary says so.

### An automation's prompt

An automation runs with nobody reading along, so its prompt must stand on its own: where the
input comes from, what done looks like, where the result goes, and what to do when there is
nothing to do ("if nothing changed, say so in one line and stop"). Name the skill to use rather
than repeating its steps. Given to a group, the prompt becomes the group's task, or a note on the
task the event came from, and the group's flow decides the steps.

### The task

A task's description says what to do. When you start it, add only what this one task needs:
a data set to reproduce with, a link, a constraint. A rule you find yourself adding to every task
belongs in one of the places above.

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
the work as implementer and another as reviewer. On the group's page, give it a **Flow** of a
work step done by the implementer and a review step done by the reviewer. The reviewer reads the
change in a fresh session and either passes it or sends it back with what must change, up to the
rounds you set. The last step decides what happens to the changes: a draft pull request, or left
on the machine for you to check and push. Pick the reviewer on another runtime from the
implementer.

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
