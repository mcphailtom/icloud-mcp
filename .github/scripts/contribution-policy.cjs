const approval = 'approved-for-pr';

// Reassignment or reapproval supersedes the old grant, even on a reopened PR.
function predatesPull(events, kind, owner, opened) {
  const time = event => Date.parse(event.created_at);
  if (!events.length || events.some(e => !Number.isFinite(time(e)))) throw new Error('Incomplete history');
  const [latest, previous] = events.sort((a, b) => time(b) - time(a));
  const actor = latest.assigner?.id ?? latest.actor?.id;
  if (!actor || latest.event !== kind || time(latest) === opened || (previous && time(latest) === time(previous))) {
    throw new Error('Ambiguous history');
  }
  return actor === owner && time(latest) < opened;
}

async function violation(github, context) {
  const { repository, pull_request: pr } = context.payload;
  const firstLine = (pr.body ?? '').trim().split(/\r?\n/, 1)[0].trimEnd();
  const number = Number(/^Issue:[ \t]*#([1-9]\d*)$/i.exec(firstLine)?.[1]);
  if (!Number.isSafeInteger(number)) {
    return 'the first line of the description must link the approved issue as `Issue: #123`';
  }

  const params = { ...context.repo, issue_number: number };
  const { data: issue } = await github.rest.issues.get(params);
  if (!issue.number || !issue.repository_url || !['open', 'closed'].includes(issue.state)) {
    throw new Error('Incomplete issue');
  }
  if (issue.pull_request || issue.number !== number || issue.repository_url !== repository.url || issue.state === 'closed') {
    return 'the reference must point to an open issue in this repository';
  }
  const assignees = issue.assignees.map(user => user.id);
  const labels = issue.labels.map(label => label.name);
  if (assignees.includes(undefined) || labels.includes(undefined)) throw new Error('Incomplete approval data');
  if (!assignees.includes(pr.user.id) || !labels.includes(approval)) {
    return `the issue must be assigned to the PR author and marked \`${approval}\``;
  }

  const events = await github.paginate(github.rest.issues.listEvents, { ...params, per_page: 100 });
  const assignments = events.filter(e => e.assignee?.id === pr.user.id && ['assigned', 'unassigned'].includes(e.event));
  const approvals = events.filter(e => e.label?.name === approval && ['labeled', 'unlabeled'].includes(e.event));
  const opened = Date.parse(pr.created_at);
  if (!Number.isFinite(opened)) throw new Error('Missing PR creation time');
  const assigned = predatesPull(assignments, 'assigned', repository.owner.id, opened);
  const approved = predatesPull(approvals, 'labeled', repository.owner.id, opened);
  if (!assigned || !approved) {
    return 'the repository owner must assign and approve the issue before the PR is opened';
  }
}

module.exports = async function check({ github, context, core }) {
  const { repository, pull_request: pr } = context.payload;
  const repo = context.repo;
  try {
    if (!repository.owner.id || !repository.url || !pr.user?.id || pr.body === undefined) {
      throw new Error('Incomplete PR metadata');
    }
    if (pr.state !== 'open' || pr.user.id === repository.owner.id) return;
    const reason = await violation(github, context);
    if (!reason) return;

    // An edit may have fixed the link while this event was queued.
    const pull = { ...repo, pull_number: pr.number };
    const { data: current } = await github.rest.pulls.get(pull);
    if (current.state !== 'open' || current.body !== pr.body) return;

    await github.rest.issues.createComment({
      ...repo,
      issue_number: pr.number,
      body: `Closing this pull request because ${reason}.\n\n` +
        `See the [contribution guide](${repository.html_url}/blob/HEAD/CONTRIBUTING.md) for how to proceed.`,
    });
    await github.rest.pulls.update({ ...pull, state: 'closed' });
  } catch {
    core.setFailed(`Manual review required for PR #${pr.number}: could not verify or apply the contribution policy.`);
  }
};
